package network

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

// A single authored roster is installed only in this test's local standard
// arena. Session membership, commands, room entry and snapshots are real QUIC.
func TestGargoyleSnapshotAndRejoinQUIC(t *testing.T) {
	srv := NewServer("127.0.0.1:0", 15)
	_, ctx, _, pause := partyTestClock(t, srv, false)
	join := func(n string, k p.ClassID) *Client {
		c, err := Connect(ctx, srv.Addr(), n, k)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	host := join("Scribe", p.Ranger)
	peer := join("Mason", p.Guardian)
	third := join("Keeper", p.Cleric)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return s.WaitingHost == 0 && len(s.Players) == 3 })
	var seat p.Vec2
	pause(host, func(room *party) {
		w := room.world
		r := w.Dungeon.Room("crypt")
		if r == nil {
			t.Fatal("missing crypt")
		}
		seat = r.Bounds.Center().Add(p.Vec2{X: 4})
		r.Spawns = []d.Spawn{{Kind: p.Gargoyle, Position: seat}}
		for _, h := range w.Players {
			h.Position = r.Bounds.Center().Add(p.Vec2{X: -2})
			h.Aim = p.Vec2{X: 1}
		}
	})
	state := func(s p.Snapshot, want string) (p.EnemyState, bool) {
		for _, e := range s.Enemies {
			if e.Kind == p.Gargoyle && (want == "" || e.State == want) {
				return e, true
			}
		}
		return p.EnemyState{}, false
	}
	var id p.EntityID
	for _, c := range []*Client{host, peer, third} {
		s := waitSnapshot(t, c, func(s p.Snapshot) bool { _, ok := state(s, p.GargoyleStone); return ok })
		e, _ := state(s, p.GargoyleStone)
		if e.TargetID != 0 || id != 0 && e.ID != id {
			t.Fatal("statue mismatch")
		}
		id = e.ID
	}
	if err := host.SendAction(p.Action{Kind: p.ActionAttack, Sequence: 2}); err != nil {
		t.Fatal(err)
	}
	s := waitSnapshot(t, host, func(s p.Snapshot) bool { e, ok := state(s, p.GargoyleWake); return ok && e.HP < e.MaxHP })
	struck, _ := state(s, p.GargoyleWake)
	if struck.ID != id || struck.ImpactTick-struck.PhaseTick != 48 {
		t.Fatal(struck)
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 })
	back := join("Mason", p.Guardian)
	if back.Run.RunID != host.Run.RunID || back.PlayerID() == peer.PlayerID() {
		t.Fatal("new run or same transport")
	}
	for i := 0; i < 2; i++ {
		s = waitSnapshot(t, back, func(s p.Snapshot) bool {
			e, ok := state(s, "")
			return ok && len(s.Players) == 3 && e.ID == id && e.HP == struck.HP && e.State != p.GargoyleStone
		})
		if len(s.Enemies) != 1 {
			t.Fatal("duplicate statue on arrival")
		}
	}
	t.Logf("real 3-client QUIC: statue %d, actual Ranger arrow %.1f damage; 48-tick grace; rejoin %d -> %d, run %d; two consistent snapshots", id, struck.MaxHP-struck.HP, peer.PlayerID(), back.PlayerID(), s.RunID)
}
