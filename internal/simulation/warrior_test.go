package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestWarriorGapDashAgainstKitingTarget(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{X: 0, Y: 5}
	enemy := &Enemy{ID: 10, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{}, Radius: .55, ChaseTime: .7, Threat: make(map[protocol.EntityID]float32)}
	w.updateWarrior(enemy, p, config.FixedDelta)
	if enemy.Position.Y < 3 {
		t.Fatalf("warrior failed to close distance: %+v", enemy.Position)
	}
	if enemy.GapDashCooldown <= 0 || len(w.DashEffects) != 1 {
		t.Fatal("gap dash has no cooldown or trail")
	}
}
