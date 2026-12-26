package network

import (
	"testing"

	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func TestIncomingProjectileQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Cleric)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		h := w.Players[host.PlayerID()]
		h.AvatarUntil, h.TemporaryHP = w.Time+3, 20
		w.Projectiles[9001] = &simulation.Projectile{
			ID: 9001, OwnerID: 9002, Hostile: true, Kind: p.Bolt, Life: 1, Damage: 14,
			Position: h.Position, Velocity: p.Vec2{Y: -6}, Radius: .1,
		}
	})
	var first p.HitEffect
	for _, c := range []*Client{host, peer} {
		s := waitSnapshot(t, c, func(s p.Snapshot) bool { return len(s.Hits) > 0 })
		h := s.Hits[0]
		if h.TargetID != host.PlayerID() || h.ID == 0 || h.Damage != 0 || h.Absorbed != 14 || h.Incoming != (p.Vec2{Y: -1}) || first.ID != 0 && h != first {
			t.Fatalf("client %d received %+v, previous %+v", c.PlayerID(), h, first)
		}
		first = h
		next := waitSnapshot(t, c, func(n p.Snapshot) bool { return n.Tick > s.Tick })
		if len(next.Hits) == 0 || next.Hits[0] != h {
			t.Fatal("changed on replay", next.Hits)
		}
	}
}
