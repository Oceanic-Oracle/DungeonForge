package simulation

import (
	"dungeonforge/internal/ai"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEnemyDashDodgesProjectileOnlyAtLowHealth(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{}, Radius: .55, HP: 20, MaxHP: 100}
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
	before := enemy.Position
	w.evadeDirection(enemy, config.FixedDelta)
	if enemy.Position != before || len(w.DashEffects) != 1 {
		t.Fatal("cooldown allowed another dash")
	}
}

func TestEnemyMovesAlongWallWhileDashCoolsDown(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{X: 9.4, Y: 67}, Radius: .5, HP: 20, MaxHP: 100, DodgeCooldown: 1}
	w.Projectiles[5] = &Projectile{ID: 5, Position: protocol.Vec2{X: 6.4, Y: 67}, Velocity: protocol.Vec2{X: 10}, Radius: .18}
	before := enemy.Position
	direction := w.evadeDirection(enemy, config.FixedDelta)
	if direction.Y == 0 {
		t.Fatalf("no along-wall movement: %+v", direction)
	}
	if enemy.Position != before || len(w.DashEffects) != 0 {
		t.Fatal("cooldown movement teleported enemy")
	}
	next := w.Dungeon.Move(enemy.Position, direction.Mul(.2), enemy.Radius)
	if next.Y == before.Y || !w.Dungeon.CanOccupy(next, enemy.Radius) {
		t.Fatalf("enemy did not slide along wall: %+v", next)
	}
}

func TestCornerDashChoosesOpenDirection(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	enemy := &Enemy{ID: 1, Position: protocol.Vec2{X: 7.4, Y: 5.4}, Radius: .5, HP: 20, MaxHP: 100}
	w.Projectiles[5] = &Projectile{ID: 5, Position: protocol.Vec2{X: 4.4, Y: 5.4}, Velocity: protocol.Vec2{X: 10}, Radius: .18}
	w.evadeDirection(enemy, config.FixedDelta)
	if enemy.Position.Y >= 5.4 || !w.Dungeon.CanOccupy(enemy.Position, enemy.Radius) {
		t.Fatalf("corner dash did not choose open space: %+v", enemy.Position)
	}
}

func TestEnemyDoesNotDashAtFullOrThresholdHealth(t *testing.T) {
	for _, hp := range []float32{100, 30} {
		w, _ := newTestWorld(t, protocol.Guardian)
		enemy := &Enemy{ID: 1, Position: protocol.Vec2{}, Radius: .55, HP: hp, MaxHP: 100}
		w.Projectiles[5] = &Projectile{ID: 5, Position: protocol.Vec2{X: -3}, Velocity: protocol.Vec2{X: 10}, Radius: .18}
		if direction := w.evadeDirection(enemy, config.FixedDelta); direction != (protocol.Vec2{}) {
			t.Fatalf("enemy with %v HP dodged: %+v", hp, direction)
		}
		if len(w.DashEffects) != 0 || enemy.Position != (protocol.Vec2{}) {
			t.Fatalf("enemy with %v HP dashed", hp)
		}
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
func TestArcherThrowsSnareAtCommittedPath(t *testing.T) {
	w, h := newTestWorld(t, protocol.Guardian)
	r := w.Dungeon.Room("warrior")
	r.State = dungeon.RoomActive
	h.RoomID = r.ID
	h.Position = r.Bounds.Center().Add(protocol.Vec2{Y: -2})
	h.Velocity = protocol.Vec2{X: 3}
	enemy := &Enemy{ID: 50, RoomID: r.ID, Kind: protocol.SkeletonArcher, Position: h.Position.Add(protocol.Vec2{Y: 6}), HP: 60, MaxHP: 60, Radius: .5, Brain: ai.NewArcherBrain(50)}
	w.Enemies[enemy.ID] = enemy
	var started bool
	var point protocol.Vec2
	for i := 0; i < 200; i++ {
		w.Tick++
		w.Time += config.FixedDelta
		w.updateArcher(enemy, h, config.FixedDelta)
		if enemy.State == "place_trap" {
			if !started {
				point = enemy.Aim
				started = true
				if point.X <= h.Position.X+1.4 {
					t.Fatalf("snare not on future path: hero %v announced %v", h.Position, point)
				}
				// Reversal after the throw cannot move the snare.
				h.Velocity.X = -h.Velocity.X
			} else if point != enemy.Aim {
				t.Fatal("aim tracked player after commitment")
			}
		}
		for _, trap := range w.Traps {
			if !started || !trap.Hostile || trap.Position != point || trap.ArmTime < .75 || trap.Position.Distance(enemy.Position) < 1.5 {
				t.Fatalf("unexpected snare %v target %v", trap, point)
			}
			for _, door := range w.Dungeon.RoomDoors(r) {
				if w.safeHostileTrap(enemy, door.Position) {
					t.Fatal("door mouth accepted")
				}
			}
			return
		}
	}
	t.Fatal("archer never placed a route snare")
}
