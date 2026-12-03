package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestProjectileHitsAndWallStops(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	e := &Enemy{ID: 50, RoomID: "start", Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{X: 3}, HP: 50, MaxHP: 50, Radius: .55, Threat: make(map[protocol.EntityID]float32)}
	w.Enemies[e.ID] = e
	p.Position = protocol.Vec2{}
	w.spawnProjectile(protocol.Arrow, p.ID, false, p.Position, protocol.Vec2{X: 1}, 10, 20, .2, 2)
	for i := 0; i < 10; i++ {
		w.updateProjectiles(config.FixedDelta)
	}
	if e.HP != 30 {
		t.Fatalf("projectile damage not applied: %v", e.HP)
	}
	if len(w.Projectiles) != 0 {
		t.Fatal("projectile did not disappear after hit")
	}
	e.HP = 50
	e.Position = protocol.Vec2{X: 12}
	w.spawnProjectile(protocol.Arrow, p.ID, false, p.Position, protocol.Vec2{X: 1}, 20, 20, .2, 2)
	for i := 0; i < 30; i++ {
		w.updateProjectiles(config.FixedDelta)
	}
	if e.HP != 50 {
		t.Fatal("projectile crossed wall")
	}
}

func TestCombatWaitsForWholeLivingGroup(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Second", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	p1, p2 := w.Players[1], w.Players[2]
	room := w.Dungeon.Room("hall")
	p1.Position = room.Bounds.Center()
	p1.RoomID = room.ID
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomIdle {
		t.Fatal("combat started with party split")
	}
	p2.Position = room.Bounds.Center()
	p2.RoomID = room.ID
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomActive {
		t.Fatal("combat did not start with whole party")
	}
}

func TestClericHealConsumesLimitedCell(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Resources.HP = 20
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	if p.Resources.HP != 65 {
		t.Fatalf("got hp %v", p.Resources.HP)
	}
	if p.Resources.Ordinary != p.Resources.MaxOrdinary-1 {
		t.Fatal("heal did not consume ordinary cell")
	}
}

func TestNetRespectsControlImmunity(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	w.applySlowToPlayer(p, 1, true)
	if p.RootedUntil == 0 {
		t.Fatal("net did not root")
	}
	p.ControlImmuneUntil = w.Time + 10
	old := p.RootedUntil
	w.applySlowToPlayer(p, 1, true)
	if p.RootedUntil != old {
		t.Fatal("control immunity ignored")
	}
}

func TestArcherUsesRealSpecialActions(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = protocol.Vec2{X: 0, Y: 19}
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	var archer *Enemy
	for _, e := range w.Enemies {
		if e.Kind == protocol.SkeletonArcher {
			archer = e
		}
	}
	if archer == nil {
		t.Fatal("no archer")
	}
	archer.Position = protocol.Vec2{X: 0, Y: 24}
	sawShot := false
	for i := 0; i < 600; i++ {
		w.Step(config.FixedDelta)
		for _, projectile := range w.Projectiles {
			if projectile.Hostile {
				sawShot = true
			}
		}
		if sawShot {
			break
		}
	}
	if !sawShot {
		t.Fatal("archer never fired a server projectile")
	}
}
