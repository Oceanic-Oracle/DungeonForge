package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestWarriorPairApproachesFromOppositeFlanks(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{X: 0, Y: 5}
	first := &Enemy{ID: 1, Kind: protocol.SkeletonWarrior, RoomID: "hall", TargetID: p.ID, Position: protocol.Vec2{X: -2}, Radius: .55}
	second := &Enemy{ID: 2, Kind: protocol.SkeletonWarrior, RoomID: "hall", TargetID: p.ID, Position: protocol.Vec2{X: 2}, Radius: .55}
	w.Enemies[1] = first
	w.Enemies[2] = second
	left := w.warriorPackDirection(first, p)
	right := w.warriorPackDirection(second, p)
	if left.X >= 0 || right.X <= 0 {
		t.Fatalf("warriors did not split flanks: %+v %+v", left, right)
	}
}
func TestWarriorTelegraphedAttackStuns(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{Y: 1}
	enemy := &Enemy{ID: 10, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{}, Radius: .55, Damage: 20, Threat: make(map[protocol.EntityID]float32)}
	w.updateWarrior(enemy, p, config.FixedDelta)
	if enemy.State != "stun_attack" || !enemy.AttackStuns {
		t.Fatal("stun attack is not telegraphed")
	}
	for i := 0; i < 27; i++ {
		w.updateWarrior(enemy, p, config.FixedDelta)
	}
	if p.StunnedUntil <= w.Time {
		t.Fatal("player was not stunned")
	}
	if err := w.ApplyAction(p.ID, protocol.Action{Sequence: 1, Kind: protocol.ActionAttack}); err == nil {
		t.Fatal("stunned player acted")
	}
}
