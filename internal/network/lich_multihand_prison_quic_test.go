package network

import (
	"context"
	"math"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// Reuse the manually clocked real transport fixture, but install the actual
// generated Lich arena and persistent multiplayer identities.
func lichCueQA(t *testing.T, classes ...p.ClassID) (*spearQAClock, *simulation.Enemy) {
	t.Helper()
	q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", 15)}
	q.s.UseMaze(false)
	if err := q.s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.s.Close)
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go q.s.acceptLoop(q.ctx)
	for _, class := range classes {
		q.clients = append(q.clients, q.connect(class))
	}
	q.room = q.s.membership[q.clients[0].PlayerID()]
	if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	q.pump(func() bool { return q.room.started })
	q.w = q.room.world
	finishOpeningOnStoppedClock(t, q.w)
	for _, r := range q.w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			q.arena = r
			break
		}
	}
	if q.arena == nil {
		t.Fatal("missing Lich final")
	}
	for _, h := range q.w.Players {
		h.InvulnerableUntil = q.w.Time + 600
	}
	prepareBossTestArena(t, q.w, q.arena)
	q.w.Players[q.clients[0].PlayerID()].Position = q.arena.Bounds.Center().Add(p.Vec2{Y: 6})
	q.w.Step(config.FixedDelta)
	revealLichFixture(t, q.w)
	if l := q.w.Snapshot().Lich; l == nil || l.Phase != 1 {
		t.Fatal("Lich not installed")
	}
	return q, q.w.Enemies[q.w.Snapshot().Lich.ID]
}
func lichCueAdvance(t *testing.T, q *spearQAClock, pred func(p.Snapshot) bool) p.Snapshot {
	t.Helper()
	for range 2900 {
		v := q.room.snapshot()
		if v.Lich == nil || v.Victory || v.Defeat {
			t.Fatal("fight ended before cue")
		}
		if pred(v) {
			return v
		}
		q.w.Step(config.FixedDelta)
	}
	t.Fatal("requested Lich cue never appeared")
	return p.Snapshot{}
}
func lichCueWire(t *testing.T, q *spearQAClock, v p.Snapshot) {
	t.Helper()
	checkLichPackets(t, v)
	q.broadcast(v, func(n p.Snapshot) {
		if !sameLichWire(n.Lich, v.Lich) {
			t.Fatal("Lich lock/lane changed across QUIC", n.Lich, v.Lich)
		}
	})
}
func lichCueRejoin(t *testing.T, q *spearQAClock, i int, v p.Snapshot) *simulation.Player {
	t.Helper()
	old := q.clients[i].PlayerID()
	hero := q.player(i)
	hp := hero.Resources.HP
	after := q.rejoin(i, v)
	expected := *v.Lich
	if expected.TargetID == old {
		expected.TargetID = hero.ID
	}
	if !sameLichWire(after.Lich, &expected) || q.player(i) != hero || hero.Resources.HP != hp {
		t.Fatal("Lich cue/identity reset across reconnect", after.Lich, v.Lich)
	}
	return hero
}
func handSegmentGap(pos p.Vec2, h p.LichHandState) float32 {
	d := h.Target.Sub(h.Origin)
	u := max(float32(0), min(1, pos.Sub(h.Origin).Dot(d)/max(.001, d.Dot(d))))
	return pos.Distance(h.Origin.Add(d.Mul(u)))
}
func verifyHandLanes(t *testing.T, q *spearQAClock, v p.Snapshot) {
	t.Helper()
	k := v.Lich
	if len(k.Hands) != config.LichGraspCount(k.Phase) || k.Hand == nil || *k.Hand != k.Hands[0] {
		t.Fatal("wrong number of advertised hand lanes", k.Phase, k.Hands, k.Hand)
	}
	mainDir := k.Hand.Target.Sub(k.Hand.Origin).Normalize()
	for i, h := range k.Hands {
		if h.Release-h.Start != config.LichGraspWindupTicks(k.Phase) || h.Finish-h.Release != config.LichGraspTravel || h.End-h.Finish != config.LichGraspFade || h.Release != k.Hand.Release || h.Finish != k.Hand.Finish || h.End != k.Hand.End {
			t.Fatal("faster simultaneously timed Hand not authoritative", h, k.Hand)
		}
		d := h.Target.Sub(h.Origin)
		if mainDir.Dot(d.Normalize()) < .999 || q.w.Dungeon.GroundReach(q.arena.ID, h.Origin, d, d.Length())+.002 < d.Length() {
			t.Fatal("parallel lane crosses solid geometry", h)
		}
		for n := range 31 {
			pos := h.Origin.Add(d.Mul(float32(n) / 30))
			if !q.w.Dungeon.CanOccupy(pos, config.LichGraspRadius) || q.w.Dungeon.FindRoom(pos) != q.arena.ID {
				t.Fatal("actual hand body crosses boundary", pos, h)
			}
		}
		for _, prior := range k.Hands[:i] {
			if math.Abs(float64(h.Origin.Sub(prior.Origin).Dot(mainDir.Perp()))) < config.LichGraspLaneSpacing-.02 {
				t.Fatal("physical lanes remove safe gap", prior, h)
			}
		}
	}
	lichCueWire(t, q, v)
}

// Both I-phase hands have independent real moving contact, but share a
// single damage ledger. One player sidesteps into the actual gap between
// the two lanes; another receives one hit, reconnects and intersects the
// *other* lane. Neither damage stacking nor a false full-width wall.
func TestLichFastMultiHandQUIC(t *testing.T) {
	q, boss := lichCueQA(t, p.Ranger, p.Guardian, p.Cleric)
	w := q.w
	center := q.arena.Bounds.Center()
	for _, h := range w.Players {
		q.move(h, center)
	}
	cue := lichCueAdvance(t, q, func(v p.Snapshot) bool {
		return v.Lich.Phase == 1 && v.Lich.Hand != nil && v.Tick < v.Lich.Hand.Release
	})
	verifyHandLanes(t, q, cue)
	a, b := cue.Lich.Hands[0], cue.Lich.Hands[1]
	da, db := a.Target.Sub(a.Origin), b.Target.Sub(b.Origin)
	// First hand hits a near participant early; second reaches a distant one
	// later. All three are prepared in physically legal, separate positions.
	near, far, runner := q.player(1), q.player(0), q.player(2)
	q.move(near, a.Origin.Add(da.Normalize().Mul(2.4)))
	q.move(far, b.Origin.Add(db.Mul(.78)))
	// Pick a central point common to the overlapping longitudinal portions,
	// then project onto the second parallel lane to locate its *real* gap.
	x := a.Origin.Add(da.Mul(.48))
	u := max(0, min(1, x.Sub(b.Origin).Dot(db)/max(.001, db.Dot(db))))
	y := b.Origin.Add(db.Mul(u))
	gap := x.Add(y.Sub(x).Mul(.5))
	q.move(runner, x)
	dir := gap.Sub(x).Normalize()
	for w.Tick+2 < a.Release && runner.Position.Distance(gap) > .08 {
		dist := runner.Position.Distance(gap)
		// Actual movement input: at most one normal tick's final correction.
		q.input(2, dir.Mul(min(1, dist/(config.PlayerSpeed*config.FixedDelta))), dir)
		w.Step(config.FixedDelta)
	}
	q.input(2, p.Vec2{}, dir)
	if runner.Position.Distance(gap) > .15 || handSegmentGap(runner.Position, a) <= config.LichGraspRadius+config.PlayerRadius || handSegmentGap(runner.Position, b) <= config.LichGraspRadius+config.PlayerRadius {
		t.Fatal("actual steering could not enter advertised safe gap", runner.Position, gap, a, b)
	}
	clear(w.Projectiles)
	for w.Tick+1 < a.Release {
		w.Step(config.FixedDelta)
	}
	for _, h := range []*simulation.Player{near, far, runner} {
		h.InvulnerableUntil = 0
	}
	nearHP, farHP, runnerHP := near.Resources.HP, far.Resources.HP, runner.Resources.HP
	for w.Tick < a.Finish && near.Resources.HP == nearHP {
		w.Step(config.FixedDelta)
		if runner.Resources.HP != runnerHP || far.Resources.HP != farHP {
			t.Fatal("phantom across safe gap or remote hand hit early", runner.Resources.HP, far.Resources.HP)
		}
	}
	first := w.Tick
	if math.Abs(float64(nearHP-near.Resources.HP-config.LichGraspDamage)) > .03 || first < a.Release || first >= a.Finish {
		t.Fatal("true primary Hand failed", first, near.Resources.HP, nearHP, a)
	}
	active := q.room.snapshot()
	lichCueWire(t, q, active)
	near = lichCueRejoin(t, q, 1, active)
	hitHP := near.Resources.HP
	// Cross a separate lane after reconnect. The placement guarantees another
	// physical collision interval with that same cast; it is not fake damage.
	q.move(near, b.Origin.Add(db.Mul(.95)))
	cross2 := false
	var otherTick uint64
	for w.Tick < a.Finish {
		w.Step(config.FixedDelta)
		actual := config.LichHandPosition(&b, float64(w.Tick))
		if near.Position.Distance(actual) <= config.LichGraspRadius+config.PlayerRadius {
			cross2 = true
		}
		if near.Resources.HP != hitHP || runner.Resources.HP != runnerHP {
			t.Fatal("stacked second-lane hit or false gap damage", w.Tick, near.Resources.HP, runner.Resources.HP)
		}
		if far.Resources.HP < farHP && otherTick == 0 {
			otherTick = w.Tick
		}
	}
	if !cross2 || otherTick <= first || math.Abs(float64(farHP-far.Resources.HP-config.LichGraspDamage)) > .03 {
		t.Fatal("secondary-lane physical contact missing", cross2, first, otherTick, far.Resources.HP)
	}
	for w.Tick < a.End {
		w.Step(config.FixedDelta)
	}
	if l := q.room.snapshot().Lich; l.Hand != nil || len(l.Hands) != 0 {
		t.Fatal("fast hand echo/lane list never expires", l)
	}
	// Trigger III, let the real scheduler cast again in the open, and validate
	// all three independently wall-clipped lanes on the actual wire.
	for _, h := range w.Players {
		h.InvulnerableUntil = w.Time + 600
		q.move(h, center)
	}
	boss.HP = boss.MaxHP * (config.LichThird - .001)
	w.Step(config.FixedDelta)
	triple := lichCueAdvance(t, q, func(v p.Snapshot) bool {
		return v.Lich.Phase == 3 && v.Lich.Hand != nil && v.Tick < v.Lich.Hand.Release
	})
	verifyHandLanes(t, q, triple)
	t.Logf("phase I primary/secondary contact ticks %d/%d, real gap sidestep safe and cross-lane reconnect no stack; phase III has %d simultaneous %d-tick lanes", first, otherTick, len(triple.Lich.Hands), triple.Lich.Hand.Finish-triple.Lich.Hand.Release)
}

func prisonZone(t *testing.T, k *p.LichState) p.LichZone {
	t.Helper()
	for _, z := range k.Zones {
		if z.Kind == p.LichPrisonCast && z.Start == k.Start {
			return z
		}
	}
	t.Fatal("missing actual tracked prison cue", k)
	return p.LichZone{}
}

// A straight-running hero really gets caught by the modest lead, while
// changing direction or dashing only after the publicly stamped lock
// evades. Use actual normal input packets, not interpolated test motion.
// The successful solo capture can be broken by normal basic attacks.
func TestLichTrackedPrisonQUIC(t *testing.T) {
	for _, style := range []string{"straight", "sidestep", "dash"} {
		t.Run(style, func(t *testing.T) {
			q, boss := lichCueQA(t, p.Guardian, p.Ranger)
			w := q.w
			hero := q.player(0)
			center := q.arena.Bounds.Center()
			boss.HP = boss.MaxHP * (config.LichSecond + config.LichThird) / 2
			w.Step(config.FixedDelta)
			_ = lichCueAdvance(t, q, func(v p.Snapshot) bool { return v.Lich.Phase == 2 && v.Lich.Immune })
			for _, e := range w.Enemies {
				if e.ID != boss.ID {
					e.Dead = true
					e.HP = 0
				}
			}
			w.Step(config.FixedDelta)
			// Keep the intended target protected during unrelated casts; make only
			// that hero eligible during the genuine Teleport/Drain→Prison boundary.
			cue := lichCueAdvance(t, q, func(v p.Snapshot) bool {
				k := v.Lich
				if k.Action == p.LichPrisonCast {
					return true
				}
				if k.Action == p.LichRecover && (k.LastAction == p.LichTeleport || k.LastAction == p.LichDrain) && v.Tick+1 >= k.End {
					hero.InvulnerableUntil = 0
				} else {
					hero.InvulnerableUntil = w.Time + 600
				}
				return false
			})
			k := *cue.Lich
			if k.TargetID != hero.ID || k.PrisonLock != k.End-config.LichPrisonLockAhead || k.PrisonLock <= k.Start {
				t.Fatal("prison has no authoritative commit tick", k)
			}
			clear(w.Projectiles)
			// Choose the open central lane. No blessing, dash enchant or collision
			// manipulation: the normal walking speed is used.
			dir := p.Vec2{X: 1}
			q.move(hero, center.Add(p.Vec2{X: -4}))
			hero.InvulnerableUntil = 0
			q.input(0, dir, dir)
			firstTarget := k.Target
			var earlyChanges int
			for w.Tick < k.PrisonLock {
				if (w.Tick-k.Start)%5 == 0 {
					q.input(0, dir, dir)
				}
				old := w.Snapshot().Lich.Target
				w.Step(config.FixedDelta)
				n := roomLich(t, q)
				z := prisonZone(t, n)
				if n.PrisonLock != k.PrisonLock || n.Start != k.Start || n.End != k.End || z.Position != n.Target {
					t.Fatal("tracked prison changed timing or wire cue", n, z, k)
				}
				if w.Tick < k.PrisonLock && n.Target.Distance(hero.Position) > .015 {
					t.Fatal("early cue not following actual moving hero", n.Target, hero.Position)
				}
				if n.Target != old {
					earlyChanges++
				}
			}
			locked := q.room.snapshot()
			at := locked.Lich.Target
			if earlyChanges < 2 || at.Distance(firstTarget) < .1 || at.Distance(hero.Position) > config.LichPrisonLeadMax+.03 || at.Sub(hero.Position).Dot(dir) < .2 {
				t.Fatal("lock was static or impossible prediction", earlyChanges, firstTarget, at, hero.Position)
			}
			lichCueWire(t, q, locked)
			hero = lichCueRejoin(t, q, 0, locked)
			if style == "sidestep" {
				dir = dir.Perp()
			} else if style == "dash" {
				dir = dir.Perp()
				q.input(0, dir, dir)
				q.action(0, p.Action{Kind: p.ActionDash})
				if hero.DashCooldown <= 0 {
					t.Fatal("real late dash rejected")
				}
				dir = p.Vec2{}
			}
			q.input(0, dir, p.Vec2{X: 1})
			for w.Tick+1 < k.End {
				if (w.Tick-k.PrisonLock)%5 == 0 {
					q.input(0, dir, p.Vec2{X: 1})
				}
				w.Step(config.FixedDelta)
				n := roomLich(t, q)
				if n.Target != at || prisonZone(t, n).Position != at || n.PrisonLock != k.PrisonLock {
					t.Fatal("prison homed after advertised commit/reconnect", n, at)
				}
			}
			q.input(0, dir, p.Vec2{X: 1})
			w.Step(config.FixedDelta)
			if hero.InvulnerableUntil > w.Time {
				t.Fatal("late dodge protected only by i-frames instead of leaving fixed area")
			}
			var gate *simulation.Enemy
			for _, e := range w.Enemies {
				if e.Kind == p.LichPrison && !e.Dead {
					gate = e
					break
				}
			}
			if style != "straight" {
				if gate != nil || hero.RootedUntil > w.Time || hero.Position.Distance(at) <= config.LichPrisonRadius {
					t.Fatal("fixed cue caught deliberate post-lock dodge", style, hero.Position, at, gate)
				}
				return
			}
			if gate == nil || hero.RootedUntil <= w.Time || hero.Position.Distance(at) > config.LichPrisonRadius {
				t.Fatal("straight legal movement never caught", hero.Position, at, gate)
			}
			expiry := hero.RootedUntil
			if math.Abs(float64(expiry-w.Time)-float64(config.LichPrisonHold)/30) > .05 {
				t.Fatal("root duration changed", expiry, w.Time)
			}
			// No special anti-control build: a real basic sword attack can break
			// the solo gate and clear only its own root before the hard timeout.
			for n := 0; n < 80 && !gate.Dead && w.Time < expiry; n++ {
				if hero.AttackCooldown <= .001 {
					aim := gate.Position.Sub(hero.Position).Normalize()
					q.input(0, p.Vec2{}, aim)
					q.action(0, p.Action{Kind: p.ActionAttack})
				}
				w.Step(config.FixedDelta)
			}
			if !gate.Dead || hero.RootedUntil > w.Time || w.Time >= expiry {
				t.Fatal("solo real attack couldn't escape tracked prison", gate, hero.RootedUntil, expiry, w.Time)
			}
		})
	}
}
func roomLich(t *testing.T, q *spearQAClock) *p.LichState {
	t.Helper()
	l := q.room.snapshot().Lich
	if l == nil || l.Action != p.LichPrisonCast {
		t.Fatal("prison vanished during windup", l)
	}
	return l
}
