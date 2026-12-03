package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEnemiesDoNotOverlap(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = protocol.Vec2{X: 0, Y: 27}
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	room.State = dungeon.RoomActive
	w.Enemies = make(map[protocol.EntityID]*Enemy)
	for id := protocol.EntityID(1); id <= 2; id++ {
		w.Enemies[id] = &Enemy{ID: id, RoomID: room.ID, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 0, Y: 22}, Radius: .55, HP: 50, MaxHP: 50, Threat: make(map[protocol.EntityID]float32)}
	}
	w.resolveEnemyCollisions()
	distance := w.Enemies[1].Position.Distance(w.Enemies[2].Position)
	if distance < 1.09 {
		t.Fatalf("enemies still overlap: distance %f", distance)
	}
}
