package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func clericTestWorld(t *testing.T) (*World, *Player, *Enemy, *Enemy) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("warrior")
	room.State = dungeon.RoomActive
	p.Position = protocol.Vec2{X: 0, Y: 19}
	p.RoomID = room.ID
	w.Enemies = make(map[protocol.EntityID]*Enemy)
	cleric := &Enemy{ID: 1, RoomID: room.ID, Kind: protocol.SkeletonCleric, Position: protocol.Vec2{X: 0, Y: 26}, HP: 95, MaxHP: 95, Radius: .5, HealCharges: 3, Threat: make(map[protocol.EntityID]float32)}
	ally := &Enemy{ID: 2, RoomID: room.ID, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 2, Y: 26}, HP: 40, MaxHP: 120, Radius: .55, Threat: make(map[protocol.EntityID]float32)}
	w.Enemies[1] = cleric
	w.Enemies[2] = ally
	return w, p, cleric, ally
}
func TestSkeletonClericHealsAllyAndConsumesCharge(t *testing.T) {
	w, p, cleric, ally := clericTestWorld(t)
	w.updateCleric(cleric, p, config.FixedDelta)
	if cleric.State != "heal" || cleric.HealTargetID != ally.ID {
		t.Fatal("cleric did not telegraph heal")
	}
	for i := 0; i < 25; i++ {
		w.updateCleric(cleric, p, config.FixedDelta)
	}
	if ally.HP != 72 {
		t.Fatalf("unexpected ally hp %v", ally.HP)
	}
	if cleric.HealCharges != 2 || cleric.HealCooldown <= 0 {
		t.Fatal("heal has no cost or cooldown")
	}
}
func TestSkeletonClericDoesNotHealThroughClosedDoor(t *testing.T) {
	w, p, cleric, ally := clericTestWorld(t)
	w.Dungeon.Doors["warrior_in"].Closed = true
	cleric.Position = protocol.Vec2{X: 0, Y: 12}
	ally.Position = protocol.Vec2{X: 0, Y: 16}
	ally.RoomID = cleric.RoomID
	w.updateCleric(cleric, p, config.FixedDelta)
	if cleric.State == "heal" {
		t.Fatal("cleric healed through wall")
	}
}

func TestSkeletonClericDoesNotDashAwayFromProjectiles(t *testing.T) {
	w, p, cleric, _ := clericTestWorld(t)
	cleric.HealCharges = 0
	w.Projectiles[5] = &Projectile{ID: 5, Position: cleric.Position.Add(protocol.Vec2{X: -3}), Velocity: protocol.Vec2{X: 10}, Radius: .18}
	w.updateCleric(cleric, p, config.FixedDelta)
	if len(w.DashEffects) != 0 || cleric.DodgeCooldown != 0 || cleric.State == "dodge" {
		t.Fatal("skeleton cleric used a dash")
	}
}
