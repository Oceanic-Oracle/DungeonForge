package simulation

import (
	"dungeonforge/internal/ai"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEnemyDashDodgesProjectile(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{}, Radius: .55, HP: 100, MaxHP: 100}
	w.Projectiles[5] = &Projectile{ID: 5, Position: protocol.Vec2{X: -3}, Velocity: protocol.Vec2{X: 10}, Radius: .18}
	direction := w.evadeDirection(enemy, config.FixedDelta)
	if direction.Y == 0 || direction.X != 0 {
		t.Fatalf("dodge is not perpendicular: %+v", direction)
	}
	if enemy.Position.Length() < 2 {
		t.Fatalf("dodge was too slow: %+v", enemy.Position)
	}
	if enemy.DodgeCooldown <= 0 || len(w.DashEffects) != 1 {
		t.Fatal("dash dodge is not limited or visible")
	}
	if got := w.evadeDirection(enemy, config.FixedDelta); got != (protocol.Vec2{}) {
		t.Fatal("dodge ignored cooldown")
	}
}
func TestLowHealthEnemyDodgesFarther(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{}, Radius: .55, HP: 20, MaxHP: 100}
	w.Projectiles[5] = &Projectile{ID: 5, Position: protocol.Vec2{X: -3}, Velocity: protocol.Vec2{X: 10}, Radius: .18}
	w.evadeDirection(enemy, config.FixedDelta)
	if enemy.Position.Length() < 3 {
		t.Fatalf("low health dash too short: %+v", enemy.Position)
	}
}
func TestEnemyIgnoresProjectileFromAnotherEnemy(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 2, Position: protocol.Vec2{}, Radius: .55}
	w.Projectiles[6] = &Projectile{ID: 6, Position: protocol.Vec2{X: -3}, Velocity: protocol.Vec2{X: 10}, Radius: .18, Hostile: true}
	if direction := w.evadeDirection(enemy, config.FixedDelta); direction != (protocol.Vec2{}) {
		t.Fatalf("enemy dodged friendly projectile: %+v", direction)
	}
}
func TestArcherPlacesTrapUnderSelf(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	room.State = dungeon.RoomActive
	p.Position = protocol.Vec2{X: 0, Y: 19}
	p.RoomID = room.ID
	p.Resources.HP = 10000
	p.Resources.MaxHP = 10000
	w.Enemies = make(map[protocol.EntityID]*Enemy)
	enemy := &Enemy{ID: 50, RoomID: room.ID, Kind: protocol.SkeletonArcher, Position: protocol.Vec2{X: 0, Y: 26}, HP: 60, MaxHP: 60, Damage: 12, Radius: .5, Brain: ai.NewArcherBrain(50), Threat: make(map[protocol.EntityID]float32)}
	w.Enemies[enemy.ID] = enemy
	for i := 0; i < 180; i++ {
		w.Step(config.FixedDelta)
		for _, trap := range w.Traps {
			if trap.Hostile {
				if trap.Position.Distance(enemy.Position) > .01 {
					t.Fatalf("trap placed too far: %+v archer %+v", trap.Position, enemy.Position)
				}
				return
			}
		}
	}
	t.Fatal("archer never placed trap")
}
