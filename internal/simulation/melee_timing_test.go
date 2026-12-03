package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestGuardianDamageMatchesBladeContact(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	enemy := &Enemy{ID: 50, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 1.5}, HP: 120, MaxHP: 120, Radius: .55, Threat: make(map[protocol.EntityID]float32)}
	w.Enemies[enemy.ID] = enemy
	if err := w.attack(p); err != nil {
		t.Fatal(err)
	}
	if enemy.HP != enemy.MaxHP {
		t.Fatal("damage happened on button press")
	}
	for i := 0; i < 12; i++ {
		w.updatePlayers(config.FixedDelta)
	}
	if enemy.HP >= enemy.MaxHP {
		t.Fatal("damage did not happen during blade contact")
	}
	if !p.AttackPending {
		t.Fatal("recovery phase was skipped")
	}
}
func TestWarriorDamageHappensBeforeRecoveryEnds(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{Y: 1}
	enemy := &Enemy{ID: 10, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{}, Radius: .55, Damage: 20, Threat: make(map[protocol.EntityID]float32)}
	w.updateWarrior(enemy, p, config.FixedDelta)
	for i := 0; i < 10; i++ {
		w.updateWarrior(enemy, p, config.FixedDelta)
	}
	if p.Resources.HP != p.Resources.MaxHP {
		t.Fatal("warrior damaged during anticipation")
	}
	for i := 0; i < 8; i++ {
		w.updateWarrior(enemy, p, config.FixedDelta)
	}
	if p.Resources.HP >= p.Resources.MaxHP {
		t.Fatal("warrior did not hit at strike phase")
	}
	if !enemy.AttackPending {
		t.Fatal("warrior skipped recovery")
	}
}
