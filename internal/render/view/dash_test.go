package view

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestDashTrailNeverExtendsPastRenderedEntity(t *testing.T) {
	effect := protocol.DashEffect{From: protocol.Vec2{}, To: protocol.Vec2{X: 4}}
	current := protocol.Vec2{X: 1.5}
	for _, position := range DashTrail(effect, current) {
		if position.X > current.X {
			t.Fatalf("afterimage at %+v is ahead of entity at %+v", position, current)
		}
	}
}

func TestDashTrailIsBoundedByDashEndpoints(t *testing.T) {
	effect := protocol.DashEffect{From: protocol.Vec2{X: 2}, To: protocol.Vec2{X: 6}}
	if positions := DashTrail(effect, effect.From); len(positions) != 0 {
		t.Fatalf("dash has a trail before movement: %+v", positions)
	}
	for _, position := range DashTrail(effect, protocol.Vec2{X: 10}) {
		if position.X < 2 || position.X > 6 {
			t.Fatalf("afterimage outside dash: %+v", position)
		}
	}
}
