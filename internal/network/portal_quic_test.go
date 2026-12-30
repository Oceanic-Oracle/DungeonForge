package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestPortalPartyQUIC(t *testing.T) {
	q := newKeyMazeQA(t, p.Ranger, p.Cleric)
	var portals [4]*dungeon.Room
	for _, r := range q.w.Dungeon.Rooms {
		if r.Portal > 0 {
			portals[r.Portal] = r
		}
	}
	use := func(i, dest int) {
		q.action(i, p.Action{Kind: p.ActionPortal, Choice: dest})
		q.w.Step(config.FixedDelta)
	}
	for i, id := range []int{1, 3} {
		h, r := q.player(i), portals[id]
		h.Position, h.RoomID = r.Bounds.Center().Add(p.Vec2{Y: 3}), r.ID
		q.w.Step(config.FixedDelta)
	}
	h := q.player(0)
	h.Position, h.RoomID = q.w.Dungeon.PortalPosition(portals[1]), portals[1].ID
	q.broadcast(q.room.snapshot(), func(s p.Snapshot) {
		if s.ActivePortals != 0 {
			t.Fatal("early activation")
		}
		for _, room := range s.Rooms {
			if room.ID == portals[3].ID && room.PortalReadyTick != s.Tick+3*p.TickRate {
				t.Fatal("timer not replicated")
			}
		}
	})
	use(0, 0)
	use(0, 3)
	if h.RoomID != portals[1].ID {
		t.Fatal("skipped warmup")
	}
	for range config.PortalWarmupTicks {
		q.w.Step(config.FixedDelta)
	}
	q.player(1).Position = q.w.Dungeon.PortalPosition(portals[3])
	use(0, 2)
	if q.player(0).RoomID != portals[1].ID {
		t.Fatal("unattuned portal accepted")
	}
	use(0, 3)
	q.broadcast(q.room.snapshot(), func(s p.Snapshot) {
		if s.ActivePortals != 10 {
			t.Fatal("party activation not replicated", s.ActivePortals)
		}
		for _, h := range s.Players {
			if h.RoomID != portals[3].ID || h.Portal != 3 || (h.PortalTick > 0) != (h.ID == q.player(0).ID) {
				t.Fatal("wrong portal arrival", h.ID, h.PortalTick, h.Portal)
			}
		}
	})
	if after := q.rejoin(1, q.room.snapshot()); after.ActivePortals != 10 {
		t.Fatal("lost party portals on reconnect")
	}
}
