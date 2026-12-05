package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestDoorDoesNotCloseOnPlayer(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = protocol.Vec2{X: 0, Y: room.Bounds.Min.Y + .1}
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomIdle {
		t.Fatal("door closed while player overlapped its plane")
	}
	p.Position = protocol.Vec2{X: 0, Y: room.Bounds.Min.Y + 1.2}
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomActive {
		t.Fatal("room did not activate after player cleared doorway")
	}
	for _, id := range room.DoorIDs {
		if !w.Dungeon.Doors[id].Closed {
			t.Fatalf("door %s did not close behind the party", id)
		}
	}
	if !w.Dungeon.CanOccupy(p.Position, config.PlayerRadius) {
		t.Fatal("player was trapped by the activated door")
	}
	moved := w.Dungeon.Move(p.Position, protocol.Vec2{Y: 1}, config.PlayerRadius)
	if moved.Y <= p.Position.Y {
		t.Fatal("player cannot move away from closed door")
	}
}
