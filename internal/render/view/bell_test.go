package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestBellFollowsRenderedTarget(t *testing.T) {
	areas := []p.Area{{Skill: p.QuarryBell, TargetID: 2}, {Skill: p.QuarryBell, TargetID: 2, StrongFinal: true}}
	s := p.Snapshot{Areas: areas, Enemies: []p.EnemyState{{ID: 1}, {ID: 2, Position: p.Vec2{X: 3}}}}
	anchorBells(&s)
	if s.Areas[0].Center.X != 3 || s.Areas[1].Center.X != 0 || areas[0].Center.X != 0 {
		t.Fatal("bell must follow its target without moving the blast or modifying the snapshot")
	}
}
