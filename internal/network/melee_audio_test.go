package network

import (
	"testing"

	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func TestMeleeEventsQUIC(t *testing.T) {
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
		h.Aim = p.Vec2{X: 1}
		w.Enemies[9001] = &simulation.Enemy{
			ID: 9001, RoomID: h.RoomID, Kind: p.SkeletonArcher, HP: 1, MaxHP: 1,
			Position: h.Position.Add(h.Aim), Radius: .4, StunCooldown: 10,
			Threat: make(map[p.EntityID]float32),
		}
	})
	if err := host.SendAction(p.Action{Kind: p.ActionAttack, Sequence: 2}); err != nil {
		t.Fatal(err)
	}
	var id p.EntityID
	for _, client := range []*Client{host, peer} {
		s := waitSnapshot(t, client, func(s p.Snapshot) bool {
			return len(s.Hits) > 0 && s.Hits[0].Sword != nil
		})
		hit := s.Hits[0]
		if hit.ID == 0 || hit.TargetID != 9001 || hit.Sword.Owner != host.PlayerID() ||
			hit.Sword.Step != 1 || !hit.Sword.Kill || id != 0 && hit.ID != id {
			t.Fatalf("client %d: hit %+v contact %+v", client.PlayerID(), hit, hit.Sword)
		}
		id = hit.ID
		next := waitSnapshot(t, client, func(next p.Snapshot) bool { return next.Tick > s.Tick })
		if len(next.Hits) == 0 || next.Hits[0].ID != id {
			t.Fatalf("client %d: retained hit %d missing", client.PlayerID(), id)
		}
	}
}
