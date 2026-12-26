package network

import (
	"context"
	"math"
	"sort"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// Same real lobby/transport/commands used by the game. Stop only the simulation
// clock while making the reconnect. At phase III's real Reap, a nearby target
// gets hit first, a distant one later, and a third hero uses a genuine dash
// through the blade ring. The first hero reconnects and dashes ahead of the
// front, so the exact SAME traveling wave crosses them again after i-frames
// expire. Their persistent player identity must not pay the same hit twice.
func TestLichTravelingReapQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(false)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go s.acceptLoop(ctx)
	pump := func(pred func() bool) {
		t.Helper()
		for !pred() {
			select {
			case <-ctx.Done():
				t.Fatal("server commands timed out")
			default:
			}
			s.processCommands(ctx)
			time.Sleep(time.Millisecond)
		}
	}
	connect := func(class p.ClassID) *Client {
		t.Helper()
		type reply struct {
			c   *Client
			err error
		}
		ready := make(chan reply, 1)
		go func() { c, e := Connect(ctx, s.Addr(), string(class), class); ready <- reply{c, e} }()
		var c *Client
		pump(func() bool {
			select {
			case r := <-ready:
				if r.err != nil {
					t.Fatal(r.err)
				}
				c = r.c
				return true
			default:
				return false
			}
		})
		t.Cleanup(c.Close)
		return c
	}
	host, peer, other := connect(p.Ranger), connect(p.Guardian), connect(p.Cleric)
	room := s.membership[host.PlayerID()]
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	pump(func() bool { return room.started })
	w := room.world
	finishOpeningOnStoppedClock(t, w)
	var final *dungeon.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			final = r
		}
	}
	if final == nil {
		t.Fatal("no final")
	}
	for _, h := range w.Players {
		h.InvulnerableUntil = w.Time + 600
	}
	prepareBossTestArena(t, w, final)
	w.Players[host.PlayerID()].Position = final.Bounds.Center().Add(p.Vec2{Y: 6})
	w.Step(config.FixedDelta)
	revealLichFixture(t, w)
	if l := w.Snapshot().Lich; l == nil || l.Phase != 1 {
		t.Fatal("Lich not installed")
	}
	boss := w.Enemies[w.Snapshot().Lich.ID]
	// Match the training preset's phase threshold, not a forged wave.
	boss.HP = boss.MaxHP * .19
	var z p.LichZone
	for range 1200 {
		w.Step(config.FixedDelta)
		snap := room.snapshot()
		if snap.Lich == nil || snap.Lich.Phase != 3 {
			t.Fatal("unexpected end before Reap")
		}
		if snap.Lich.Action != p.LichReap {
			continue
		}
		for _, q := range snap.Lich.Zones {
			if q.Kind == p.LichReap && q.Start == snap.Lich.Start && q.Impact > snap.Tick {
				z = q
				break
			}
		}
		if z.Impact != 0 {
			break
		}
	}
	if z.Impact == 0 || z.Radius < 8 || z.End <= z.Impact+config.LichReapWaveTicks {
		t.Fatal("traveling ring not scheduled", z)
	}
	checkLichPackets(t, room.snapshot())
	// Find legal, collapse-free cardinal spokes. Keep the near hero's outbound
	// dash route and other hero's inward route both physically unobstructed.
	var dirs []p.Vec2
	for i := range 32 {
		a := float64(i) * math.Pi / 16
		dirs = append(dirs, p.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))})
	}
	var occupied []p.Vec2
	near, far, dodge := w.Players[peer.PlayerID()], w.Players[host.PlayerID()], w.Players[other.PlayerID()]
	place := func(h *simulation.Player, r, extend float32) p.Vec2 {
		t.Helper()
		for i, dir := range dirs {
			pos := z.Position.Add(dir.Mul(r))
			endpoint := z.Position.Add(dir.Mul(extend))
			if !final.Bounds.Contains(pos) || !final.Bounds.Contains(endpoint) || !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.Dungeon.CanOccupy(endpoint, config.PlayerRadius) || !w.Dungeon.LineClear(z.Position, pos) || !w.Dungeon.LineClear(pos, endpoint) {
				continue
			}
			unsafe := false
			for _, p := range occupied {
				if p.Distance(pos) < 1.5 || p.Distance(endpoint) < 1.5 {
					unsafe = true
				}
			}
			for _, q := range room.snapshot().Lich.Zones {
				if q.Kind == p.LichCollapse && (q.Position.Distance(pos) < q.Radius+1 || q.Position.Distance(endpoint) < q.Radius+1) {
					unsafe = true
				}
			}
			if unsafe {
				continue
			}
			dirs = append(dirs[:i], dirs[i+1:]...)
			occupied = append(occupied, pos, endpoint)
			h.Position = pos
			h.Input.Move, h.Velocity = p.Vec2{}, p.Vec2{}
			h.Input.Aim, h.Aim = dir, dir
			return dir
		}
		t.Fatal("no clear Reap spoke", r, extend, z)
		return p.Vec2{}
	}
	place(far, z.Radius-1.1, z.Radius-1.1)
	nearDir := place(near, 2.8, 2.8+config.DashDistance)
	dodgeDir := place(dodge, 4.7, 4.7-config.DashDistance)
	for w.Tick+1 < z.Impact {
		w.Step(config.FixedDelta)
	}
	maxhpNear := near.Resources.HP
	maxhpFar := far.Resources.HP
	maxhpDodge := dodge.Resources.HP
	for _, h := range []*simulation.Player{near, far, dodge} {
		h.InvulnerableUntil = 0
	}
	w.Step(config.FixedDelta)
	if near.Resources.HP != maxhpNear || far.Resources.HP != maxhpFar || dodge.Resources.HP != maxhpDodge {
		t.Fatal("instant AoE damage instead of traveling front", w.Tick, z)
	}
	// Real authoritative first contact must be within the front ± player/body
	// thickness interval. Do not accept a distant pre-launch hit.
	for near.Resources.HP == maxhpNear && w.Tick < z.Impact+config.LichReapWaveTicks {
		w.Step(config.FixedDelta)
	}
	firstTick := w.Tick
	if delta := maxhpNear - near.Resources.HP; math.Abs(float64(delta-config.LichReapDamage)) > .02 {
		t.Fatalf("near contact wrong damage %.2f", delta)
	}
	front := config.LichReapFront(float64(firstTick - z.Impact))
	if front+config.LichReapWaveHalfWidth+config.PlayerRadius+.05 < near.Position.Distance(z.Position) || far.Resources.HP != maxhpFar || dodge.Resources.HP != maxhpDodge {
		t.Fatal("non-traveling/early Reap contact", firstTick, front, z, near.Position, far.Position)
	}
	active := room.snapshot()
	// The effect's fractional server time and position must coincide with the
	// same physical blade front. A packet sampled late must not create an
	// unrelated full-radius flash or imply an earlier hit.
	var contact p.HitEffect
	for _, h := range active.Hits {
		if h.TargetID == near.ID && h.Tick == firstTick && math.Abs(float64(h.Damage-config.LichReapDamage)) < .02 {
			contact = h
			break
		}
	}
	radiusAtContact := config.LichReapFront(float64(contact.Tick-z.Impact) - float64(contact.BossLead))
	if contact.ID == 0 || !contact.Boss || contact.BossLead < 0 || contact.BossLead > 1 || math.Abs(float64(contact.Position.Distance(z.Position)-radiusAtContact)) > float64(config.LichReapWaveHalfWidth+config.PlayerRadius+.025) {
		t.Fatal("timed wire contact not at blade front", contact, radiusAtContact, z)
	}
	checkLichPackets(t, active)
	s.broadcastSnapshot(room)
	for _, c := range []*Client{host, peer, other} {
		got := waitSnapshot(t, c, func(n p.Snapshot) bool { return n.Tick == active.Tick })
		if !sameLichWire(got.Lich, active.Lich) {
			t.Fatal("active ring changed across transport", got.Lich, active.Lich)
		}
		found := false
		for _, h := range got.Hits {
			if h.ID == contact.ID && h.TargetID == contact.TargetID && h.Damage == contact.Damage && h.Position == contact.Position && h.BossLead == contact.BossLead && h.Tick == contact.Tick && h.Boss {
				found = true
			}
		}
		if !found {
			t.Fatal("timed blade contact absent on client", contact)
		}
	}
	old := peer.PlayerID()
	peer.Close()
	pump(func() bool { return w.Players[old] == nil })
	peer = connect(p.Guardian)
	resumed := waitSnapshot(t, peer, func(n p.Snapshot) bool { return n.RunID == active.RunID })
	expected := *active.Lich
	if expected.TargetID == old {
		expected.TargetID = peer.PlayerID()
	}
	if resumed.Tick != active.Tick || !sameLichWire(resumed.Lich, &expected) || w.Players[peer.PlayerID()] != near || peer.PlayerID() == old {
		t.Fatal("reconnect changed owner, age, or zone", resumed.Lich, active.Lich)
	}
	if near.Resources.HP != maxhpNear-config.LichReapDamage {
		t.Fatal("reconnect changed damage history", near.Resources.HP)
	}
	// Use real network input + action for both dashes: no fake invulnerability
	// or direct post-hit positioning.
	dash := func(c *Client, h *simulation.Player, dir p.Vec2) {
		t.Helper()
		// Input is intentionally an unreliable datagram. Repeat the same
		// latest movement message until accepted, as the live client streams
		// movement repeatedly. Do not retry the reliable dash action.
		input := func(move p.Vec2) {
			seq := h.Input.Sequence + 1
			resend := time.Time{}
			pump(func() bool {
				if h.Input.Sequence == seq {
					return true
				}
				if time.Now().After(resend) {
					if err := c.SendInput(p.Input{Sequence: seq, Move: move, Aim: dir}); err != nil {
						t.Fatal(err)
					}
					resend = time.Now().Add(10 * time.Millisecond)
				}
				return false
			})
		}
		input(dir)
		before := h.Position
		actionSequence := h.LastActionSequence + 1
		if err := c.SendAction(p.Action{Kind: p.ActionDash, Sequence: actionSequence}); err != nil {
			t.Fatal(err)
		}
		pump(func() bool { return h.LastActionSequence == actionSequence })
		if h.DashCooldown <= 0 || h.Position.Distance(before) < config.DashDistance-.25 || h.InvulnerableUntil <= w.Time {
			t.Fatal("dash did not physically cross the ring", before, h.Position, h.DashCooldown, h.RootedUntil, h.StunnedUntil)
		}
		input(p.Vec2{})
	}
	dash(peer, near, nearDir)
	dash(other, dodge, dodgeDir.Mul(-1))
	if near.Position.Distance(z.Position) < front+config.LichReapWaveHalfWidth+1.5 || dodge.Position.Distance(z.Position) >= front {
		t.Fatal("test dashes did not straddle front", front, near.Position, dodge.Position)
	}
	var farTick uint64
	sawSecondCrossAfterIframes := false
	for w.Tick < z.Impact+config.LichReapWaveTicks {
		w.Step(config.FixedDelta)
		front = config.LichReapFront(float64(w.Tick - z.Impact))
		if w.Time >= near.InvulnerableUntil && front >= near.Position.Distance(z.Position)+.5 {
			sawSecondCrossAfterIframes = true
		}
		if near.Resources.HP != maxhpNear-config.LichReapDamage {
			t.Fatal("same hero hit twice by identical ring after reconnect", w.Tick, near.Resources.HP)
		}
		if dodge.Resources.HP != maxhpDodge {
			t.Fatal("inward dash through blade front hit", w.Tick, dodge.Resources.HP)
		}
		if far.Resources.HP != maxhpFar && farTick == 0 {
			farTick = w.Tick
			if front+config.LichReapWaveHalfWidth+config.PlayerRadius+.05 < far.Position.Distance(z.Position) {
				t.Fatal("far target hurt ahead of blade front", front, far.Position)
			}
		}
	}
	if farTick <= firstTick || !sawSecondCrossAfterIframes || math.Abs(float64(maxhpFar-far.Resources.HP-config.LichReapDamage)) > .02 {
		t.Fatal("incorrect traveling contacts or incomplete re-cross", firstTick, farTick, sawSecondCrossAfterIframes, far.Resources.HP)
	}
	// Fade is visual only. While it expires, the *next* independently
	// stamped three-wave volley begins. Inspect actual fresh projectiles and
	// locks over QUIC, not a local re-creation of the advertised pattern.
	for _, h := range w.Players {
		h.InvulnerableUntil = w.Time + 600
	}
	var locks []p.LichState
	releases := 0
	known := map[p.EntityID]bool{}
	expired := false
	for range 300 {
		v := room.snapshot()
		k := v.Lich
		if k == nil || k.Phase != 3 {
			t.Fatal("unexpected end before volley chain")
		}
		if v.Tick >= z.End {
			for _, q := range k.Zones {
				if q.Kind == p.LichReap && q.Start == z.Start && q.Position == z.Position {
					t.Fatal("expired Reap retained after stamped End", q)
				}
			}
			expired = true
		}
		if k.Action == p.LichVolley {
			if len(locks) == 0 || locks[len(locks)-1].Start != k.Start {
				if len(locks) > 0 {
					prev := locks[len(locks)-1]
					if k.Start != prev.End+config.LichVolleyBurstRecover(3) || k.End-k.Start != config.LichTempo(3, config.LichVolleyFollowTicks) ||
						(k.TargetID == prev.TargetID && k.Direction.Distance(prev.Direction) < .01) {
						t.Fatal("wrong follow-up timing or missing re-lock", prev, k)
					}
				}
				locks = append(locks, *k)
				if len(locks) > config.LichVolleyBursts(3) {
					t.Fatal("unbounded additional volley", locks)
				}
				checkLichPackets(t, v)
				s.broadcastSnapshot(room)
				for _, c := range []*Client{host, peer, other} {
					got := waitSnapshot(t, c, func(n p.Snapshot) bool { return n.Tick == v.Tick })
					if !sameLichWire(got.Lich, k) {
						t.Fatal("volley lock changed across QUIC", got.Lich, k)
					}
				}
			} else {
				prev := locks[len(locks)-1]
				if prev.Direction != k.Direction || prev.Target != k.Target || prev.TargetID != k.TargetID || prev.Origin != k.Origin || prev.End != k.End {
					t.Fatal("windup retargeted mid-lock", prev, k)
				}
			}
		}
		if len(locks) > 0 && k.Action == p.LichRecover && k.LastAction == p.LichVolley && k.Contact == v.Tick {
			lock := locks[len(locks)-1]
			if lock.End != v.Tick || k.Direction != lock.Direction || k.Origin != lock.Origin || k.Target != lock.Target {
				t.Fatal("volley release changed locked contact", lock, k)
			}
			var angles []float64
			for _, b := range v.Projectiles {
				if b.Kind != p.LichBolt || !b.Hostile || b.OwnerID != boss.ID || known[b.ID] {
					continue
				}
				d := b.Velocity.Normalize()
				angles = append(angles, math.Atan2(float64(lock.Direction.Perp().Dot(d)), float64(lock.Direction.Dot(d))))
			}
			sort.Float64s(angles)
			if len(angles) != config.LichVolleyCount {
				t.Fatal("wrong actual bolt count at release", len(angles), lock)
			}
			for i, a := range angles {
				want := float64(i-config.LichVolleyCount/2) * config.LichVolleySpread
				if math.Abs(a-want) > .015 {
					t.Fatal("actual fan direction diverged from locked cast", i, a, want)
				}
			}
			releases++
		}
		if releases == config.LichVolleyBursts(3) && k.Action != p.LichVolley && k.Action != p.LichRecover {
			break
		}
		for _, b := range v.Projectiles {
			known[b.ID] = true
		}
		w.Step(config.FixedDelta)
	}
	if !expired || len(locks) != config.LichVolleyBursts(3) || releases != len(locks) {
		t.Fatal("incomplete wave/volley lifetime", expired, len(locks), releases)
	}
	t.Logf("near contact tick %d, far %d; real inward dash escaped; reconnect+outward dash did not duplicate damage; %d re-locked volleys each launched %d real projectiles", firstTick, farTick, releases, config.LichVolleyCount)
}
