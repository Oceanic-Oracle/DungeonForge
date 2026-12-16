package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestArcherRetreatsAlongWallInsteadOfIntoIt(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{X: 7, Y: 67}
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{X: 9, Y: 67}, Radius: .5}
	w.archerRetreat(enemy, p)
	if enemy.Position.X > 9.46 || !w.Dungeon.CanOccupy(enemy.Position, enemy.Radius) {
		t.Fatalf("retreat ended in wall: %+v", enemy.Position)
	}
	if enemy.Position.Y < 69 && enemy.Position.Y > 65 {
		t.Fatalf("retreat did not use tangent: %+v", enemy.Position)
	}
	if enemy.Position.Distance(protocol.Vec2{X: 9, Y: 67}) < 2 {
		t.Fatal("retreat was too short")
	}
}
