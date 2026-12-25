package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestLich46eMultiHandLanesAndDedupe(t *testing.T) {
	for phase := 1; phase <= 3; phase++ {
		w := lichFixture(t, phase, p.Guardian, p.Ranger, p.Cleric)
		l := w.lich
		a, b, c := w.Players[1], w.Players[2], w.Players[3]
		if !w.lichBeginUnique(p.LichGrasp, a) {
			t.Fatal("missing multi-hand cast")
		}
		if len(l.Hands) != config.LichGraspCount(phase) || l.Hand == nil || *l.Hand != l.Hands[0] {
			t.Fatal("incorrect number or primary", phase, l.Hands)
		}
		floor := w.lichUniqueFloor(config.LichGraspRadius + .015)
		primary := l.Hands[0]
		axis := primary.Target.Sub(primary.Origin).Normalize()
		side := axis.Perp()
		for i, hand := range l.Hands {
			if hand.Release-hand.Start != config.LichGraspWindupTicks(phase) || hand.Finish-hand.Release != 18 || hand.End-hand.Finish != config.LichGraspFade || hand.Release != primary.Release || hand.Finish != primary.Finish || !uniqueClearLine(&floor, hand.Origin, hand.Target) || hand.Target.Sub(hand.Origin).Normalize().Dot(axis) < .999 {
				t.Fatal("invalid simultaneous locked lane", phase, i, hand)
			}
			for j := 0; j < i; j++ {
				if absDistance(hand.Origin.Sub(l.Hands[j].Origin).Dot(side), 0) < config.LichGraspLaneSpacing-.002 {
					t.Fatal("overlapping hand contact lanes", i, j)
				}
			}
		}
		// Immutable reconnect/snapshot data contains all physical lanes.
		snapshot := w.Snapshot().Lich
		if len(snapshot.Hands) != len(l.Hands) || *snapshot.Hand != snapshot.Hands[0] {
			t.Fatal("lanes not published")
		}
		snapshot.Hands[0].Target = p.Vec2{}
		if l.Hands[0].Target == (p.Vec2{}) {
			t.Fatal("snapshot mutates authoritative lane")
		}
		// Two different hands can threaten two heroes at the same time,
		// while a real .4m safe centre gap leaves the third unhit.
		a.Position = lichLerp(l.Hands[0].Origin, l.Hands[0].Target, .5)
		b.Position = lichLerp(l.Hands[1].Origin, l.Hands[1].Target, .5)
		sign := float32(1)
		offset := l.Hands[1].Origin.Sub(primary.Origin).Dot(side)
		if offset < 0 {
			sign = -1
		}
		c.Position = a.Position.Add(side.Mul(sign * config.LichGraspLaneSpacing * .5))
		hpA, hpB, hpC := a.Resources.HP, b.Resources.HP, c.Resources.HP
		kingSteps(w, int(primary.Release-w.Tick)-1)
		if a.Resources.HP != hpA || b.Resources.HP != hpB || c.Resources.HP != hpC {
			t.Fatal("early multi-hand damage")
		}
		kingSteps(w, int(primary.Finish-w.Tick))
		checkValue(t, hpA-a.Resources.HP, config.LichGraspDamage)
		checkValue(t, hpB-b.Resources.HP, config.LichGraspDamage)
		if c.Resources.HP != hpC || len(l.unique.handHit) != 2 || l.Action != p.LichRecover {
			t.Fatal("lost safe corridor or repeated hand damage", phase, c.Resources.HP, l.unique.handHit)
		}
		kingSteps(w, config.LichGraspFade)
		if l.Hand != nil || len(l.Hands) != 0 {
			t.Fatal("expired hand persisted")
		}
	}
}

func TestLich46eEarliestHandContactAndPhaseCleanup(t *testing.T) {
	w := lichFixture(t, 3, p.Guardian)
	l, h := w.lich, w.Players[1]
	if !w.lichBeginUnique(p.LichGrasp, h) || len(l.Hands) != 3 {
		t.Fatal("missing lanes")
	}
	p0, p1 := l.Hands[0], l.Hands[1]
	w.Tick = p0.Release + 8
	w.Time = float32(w.Tick) / p.TickRate
	a0, b0 := config.LichHandPosition(&p0, float64(w.Tick)-1), config.LichHandPosition(&p0, float64(w.Tick))
	a1, b1 := config.LichHandPosition(&p1, float64(w.Tick)-1), config.LichHandPosition(&p1, float64(w.Tick))
	mid0, mid1 := lichLerp(a0, b0, .5), lichLerp(a1, b1, .5)
	dir := mid1.Sub(mid0).Normalize()
	// Cross the flank first, then the primary in one synthetic fast segment.
	// Array order is deliberately primary-first, physical time is the opposite.
	from, to := mid1.Add(dir.Mul(2)), mid0.Sub(dir.Mul(2))
	h.Position = to
	r := float32(config.LichHandRadius) + config.PlayerRadius
	first, ok := movingCircleEntry(from, to, a1, b1, r)
	later, ok2 := movingCircleEntry(from, to, a0, b0, r)
	if !ok || !ok2 || first >= later || first <= 0 {
		t.Fatal("bad sequential crossing setup", first, later)
	}
	hp := h.Resources.HP
	w.lichTickUnique(map[*Player]p.Vec2{h: from})
	checkValue(t, hp-h.Resources.HP, config.LichGraspDamage)
	if len(w.HitEffects) != 1 || !l.unique.handHit[h] {
		t.Fatal("cast stacked hits")
	}
	hit := w.HitEffects[0]
	if !hit.Boss || math.Abs(float64(hit.BossLead-(1-first))) > .025 || hit.Position.Distance(lichLerp(from, to, first)) > .08 {
		t.Fatal("contact did not choose earliest actual lane", hit, first, later)
	}
	hp = h.Resources.HP
	h.Position = config.LichHandPosition(&l.Hands[2], float64(w.Tick+1))
	kingSteps(w, 1)
	if h.Resources.HP != hp {
		t.Fatal("second hand damaged same victim")
	}
	w.damageEnemy(l.boss, 99999, h.ID)
	kingSteps(w, 1)
	if w.lich != nil || !w.Victory {
		t.Fatal("dead Lich retained hands")
	}
}

func TestLich46ePrisonTracksThenLocks(t *testing.T) {
	for _, mode := range []string{"moving straight", "sidestep after lock", "dash after lock"} {
		t.Run(mode, func(t *testing.T) {
			w := lichFixture(t, 2, p.Ranger)
			l, h := w.lich, w.Players[1]
			h.InvulnerableUntil = 0
			requireLichCast(t, w, p.LichPrisonCast)
			initial := l.Target
			end, lock := l.End, l.PrisonLock
			if lock != end-config.LichPrisonLockAhead || lock <= l.Start {
				t.Fatal("missing lock phase")
			}
			move := p.Vec2{Y: 1}
			seq := uint32(0)
			step := func() {
				seq++
				if err := w.ApplyInput(h.ID, p.Input{Sequence: seq, Move: move, Aim: p.Vec2{X: 1}}); err != nil {
					t.Fatal(err)
				}
				w.Step(config.FixedDelta)
			}
			for w.Tick < lock {
				step()
				if len(l.prisons) != 0 || h.conditions.Active(p.Root, w.Tick) {
					t.Fatal("early prison")
				}
				if w.Tick < lock && l.Target.Distance(h.Position) > .015 {
					t.Fatal("pre-lock cue not tracking actual hero", l.Target, h.Position)
				}
			}
			point := l.Target
			if point.Distance(initial) < 1.9 || point.Sub(h.Position).Dot(move) < 1.1 || point.Distance(h.Position) > config.LichPrisonLeadMax+.01 || !w.Dungeon.CanOccupy(point, config.PlayerRadius) {
				t.Fatal("did not legally lead moving hero", initial, point, h.Position)
			}
			if state := w.Snapshot().Lich; state.PrisonLock != lock || state.Target != point {
				t.Fatal("lock not published", state)
			}
			if mode == "sidestep after lock" || mode == "dash after lock" {
				move = p.Vec2{X: -1}
			}
			if mode == "dash after lock" {
				seq++
				if err := w.ApplyInput(h.ID, p.Input{Sequence: seq, Move: move, Aim: move}); err != nil {
					t.Fatal(err)
				}
				if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionDash, Sequence: h.LastActionSequence + 1}); err != nil {
					t.Fatal(err)
				}
			}
			for w.Tick < end {
				step()
				if l.Target != point {
					t.Fatal("homing after final lock", l.Target, point)
				}
				for _, z := range l.zones {
					if z.Kind == p.LichPrisonCast && z.Position != point {
						t.Fatal("cue moved after lock", z)
					}
				}
			}
			if mode == "moving straight" {
				if len(l.prisons) != 1 || h.conditions[p.Root].End-w.Tick != config.LichPrisonHold || l.Contact != end {
					t.Fatal("moving hero was never caught", h.Position, point, h.conditions, l.Action)
				}
				for _, gate := range l.prisons {
					if gate.entity.SwarmPoint != h.Position || !w.Dungeon.CanOccupy(gate.entity.Position, gate.entity.Radius) || !w.lichRayClear(h.Position, gate.entity.Position) {
						t.Fatal("invalid actual cage")
					}
					w.damageEnemy(gate.entity, 999, h.ID)
				}
				if h.conditions.Active(p.Root, w.Tick) || len(l.prisons) != 0 {
					t.Fatal("gate break failed escape")
				}
			} else if len(l.prisons) != 0 || h.conditions.Active(p.Root, w.Tick) || l.Contact != 0 {
				t.Fatal("post-lock evasive movement still caught", mode, h.Position, point)
			}
		})
	}
}
