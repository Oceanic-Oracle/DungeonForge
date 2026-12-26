package network

import (
	"context"
	"math"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Real QUIC clients with a deterministic test clock. Observe a live ward
// healing cast on both clients, reconnect one mid-cast, and verify that the
// authoritative finite ward budget is NOT reset. The only setup shortcuts are
// entering the arena, taking the boss to its HP threshold, and shielding the
// test drivers so we can exercise the entire ward lifetime without deaths.
func TestLichPhase2WardClericsQUIC(t *testing.T) {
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
	host, peer := connect(p.Ranger), connect(p.Guardian)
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
	if w.Snapshot().Lich == nil {
		t.Fatal("no Lich")
	}
	boss := w.Enemies[w.Snapshot().Lich.ID]
	boss.HP = boss.MaxHP * (config.LichSecond + config.LichThird) / 2
	startHP := boss.HP
	var active p.Snapshot
	var wardIDs []p.EntityID
	// At least one real spell should reach the healing cue while the two
	// independent support enemies are alive and in the snapshot.
	for range 1800 {
		w.Step(config.FixedDelta)
		snap := room.snapshot()
		if snap.Lich == nil || snap.Lich.Phase != 2 {
			t.Fatal("unexpected end of phase 2")
		}
		if !snap.Lich.Immune {
			continue
		}
		var wards []p.EntityID
		casting := false
		for _, e := range snap.Enemies {
			if e.Kind == p.SkeletonCleric && !e.Dead {
				wards = append(wards, e.ID)
				if e.State == "heal" && e.HealTargetID == boss.ID {
					casting = true
				}
			}
		}
		if casting && len(wards) == 2 {
			active, wardIDs = snap, wards
			break
		}
	}
	if active.Lich == nil {
		t.Fatal("ward phase never produced two real healing clerics")
	}
	checkLichPackets(t, active)
	wards := map[p.EntityID]p.EnemyState{}
	charges := map[p.EntityID]int{}
	for _, id := range wardIDs {
		for _, e := range active.Enemies {
			if e.ID == id {
				wards[id] = e
			}
		}
		charges[id] = w.Enemies[id].HealCharges
		if charges[id] < 1 || charges[id] > config.LichWardHealCount {
			t.Fatal("unexpected budget at ward cast", charges)
		}
		found := false
		for _, sid := range active.Lich.Summons {
			found = found || sid == id
		}
		if !found {
			t.Fatal("ward absent from encounter ownership", id, active.Lich.Summons)
		}
	}
	checkWire := func(n p.Snapshot) {
		t.Helper()
		if n.Tick != active.Tick || n.RunID != active.RunID || !sameLichWire(n.Lich, active.Lich) {
			t.Fatal("reconnect altered boss/cast state", n.Lich, active.Lich)
		}
		for _, id := range wardIDs {
			var got p.EnemyState
			for _, e := range n.Enemies {
				if e.ID == id {
					got = e
					break
				}
			}
			prev := wards[id]
			if got.ID != id || got.Dead || got.Kind != prev.Kind || got.Position != prev.Position || got.HP != prev.HP || got.MaxHP != prev.MaxHP || got.State != prev.State || got.HealTargetID != prev.HealTargetID || got.PhaseTick != prev.PhaseTick {
				t.Fatal("ward spell/state changed across transport", prev, got)
			}
		}
	}
	s.broadcastSnapshot(room)
	for _, c := range []*Client{host, peer} {
		checkWire(waitSnapshot(t, c, func(n p.Snapshot) bool { return n.Tick == active.Tick }))
	}
	old := peer.PlayerID()
	peer.Close()
	pump(func() bool { return w.Players[old] == nil })
	peer = connect(p.Guardian)
	if old == peer.PlayerID() {
		t.Fatal("reconnect did not acquire new transport ID")
	}
	checkWire(waitSnapshot(t, peer, func(n p.Snapshot) bool { return n.RunID == active.RunID }))
	w.Players[peer.PlayerID()].InvulnerableUntil = w.Time + 600
	for _, id := range wardIDs {
		if w.Enemies[id].HealCharges != charges[id] {
			t.Fatal("reconnect replenished/consumed heal budget")
		}
	}
	// Let all real AI healing attempts finish without dealing any new boss
	// damage. At least one must succeed; the total may NEVER exceed six
	// forty-HP heal charges and must finish in finite time.
	hpAtCast := boss.HP
	var prevCharges int
	for _, id := range wardIDs {
		prevCharges += charges[id]
	}
	for range 2400 {
		beforeHP := boss.HP
		w.Step(config.FixedDelta)
		nextCharges := 0
		for _, id := range wardIDs {
			e := w.Enemies[id]
			if e == nil || e.Dead {
				t.Fatal("ward vanished mid-shield", id)
			}
			nextCharges += e.HealCharges
		}
		spent := prevCharges - nextCharges
		expected := min(boss.MaxHP-beforeHP, float32(spent*config.LichWardHealAmount))
		if delta := boss.HP - beforeHP; spent < 0 || delta < expected-.02 || delta > expected+.02 {
			t.Fatalf("duplicate/missing heal on a single tick %d: spent=%d delta=%.2f want=%.2f", w.Tick, spent, delta, expected)
		}
		prevCharges = nextCharges
	}
	healed := boss.HP - startHP
	maxWardHeal := float32(config.LichWardClericCount * config.LichWardHealCount * config.LichWardHealAmount)
	if boss.HP <= hpAtCast || healed > maxWardHeal+.02 {
		t.Fatalf("invalid ward healing across reconnect: %.2f (+%.2f total)", boss.HP, healed)
	}
	if w.Snapshot().Lich == nil || w.Snapshot().Lich.Phase != 2 || !w.Snapshot().Lich.Immune {
		t.Fatal("healing skipped phase or reset shield")
	}
	for _, id := range wardIDs {
		e := w.Enemies[id]
		if e == nil || e.Dead || e.HealCharges > charges[id] || e.HealCharges < 0 {
			t.Fatal("ward invalid after heal", e)
		}
	}
	for _, e := range w.Enemies {
		if e.Kind == p.LichCrystal {
			e.HP = 0
			e.Dead = true
		}
	}
	boss.HP = boss.MaxHP * .19
	w.Step(config.FixedDelta)
	phase3HP := boss.HP
	for range 240 {
		w.Step(config.FixedDelta)
	}
	after := room.snapshot()
	if after.Lich == nil || after.Lich.Phase != 3 || after.Lich.Immune || boss.HP > phase3HP+.01 {
		t.Fatal("ward shield/healing leaked into phase 3", after.Lich, boss.HP, phase3HP)
	}
	for _, e := range after.Enemies {
		if e.Kind == p.SkeletonCleric && !e.Dead {
			found := false
			for _, id := range wardIDs {
				found = found || id == e.ID
			}
			if !found || e.HealTargetID == boss.ID {
				t.Fatal("replacement or ongoing heal in phase 3", e)
			}
		}
	}
	// This fixture verifies ward ownership/cleanup, not a homing arrow.
	// Wait for a committed stationary cast so the real two-metre basic
	// finisher has a fair contact window; a preceding teleport is a valid
	// miss and must never fail an unrelated ward lifecycle regression.
	clearWindow := false
	for range 600 {
		k := w.Snapshot().Lich
		if k != nil && k.Action == p.LichGrasp && k.End >= w.Tick+20 && !k.Immune {
			for _, dir := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
				pos := boss.Position.Sub(dir.Mul(2))
				if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.Dungeon.LineClear(pos, boss.Position) {
					continue
				}
				clearWindow = true
				for _, e := range w.Enemies {
					if e != boss && !e.Dead && e.Position.Distance(pos) < 3 && e.Position.Sub(pos).Dot(dir) >= 0 && e.Position.Sub(pos).Dot(dir) <= 2.0 && e.Position.Distance(boss.Position) > boss.Radius && math.Abs(float64(e.Position.Sub(pos).Dot(dir.Perp()))) < float64(e.Radius+.65) {
						clearWindow = false
					}
				}
				// Match the first legal line the shared finisher chooses.
				break
			}
			if clearWindow {
				break
			}
		}
		w.Step(config.FixedDelta)
	}
	if !clearWindow {
		t.Fatal("no stationary clear ward completion window")
	}
	finishMazeBossWithArrow(t, w, host.PlayerID(), boss.ID)
	for range 8 {
		w.Step(config.FixedDelta)
	}
	if !room.snapshot().Victory || room.snapshot().Defeat || room.snapshot().Lich != nil {
		t.Fatal("invalid boss clearance")
	}
	for _, e := range w.Enemies {
		if e.RoomID == final.ID && e.ID != boss.ID {
			t.Fatal("ward/minion/obstacle survived victory", e)
		}
	}
	t.Logf("phase 2 wards healed %.0f HP total; reconnect preserved active cast and budget", healed)
}
