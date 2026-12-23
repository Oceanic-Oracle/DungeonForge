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

func TestCombatGathersLivingGroup(t *testing.T) {
	w, _ := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Second", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	p1, p2 := w.Players[1], w.Players[2]
	room := w.Dungeon.Room("hall")
	p1.Position = room.Bounds.Center()
	p1.RoomID = room.ID
	w.Step(config.FixedDelta)
	if !room.Visited || p2.RoomID != room.ID || p2.Position.Distance(p1.Position) < 2*config.PlayerRadius || p2.Position.Distance(p1.Position) > 2 || !w.Dungeon.CanOccupy(p2.Position, config.PlayerRadius) {
		t.Fatal("ally was not placed safely beside entrant")
	}
	if room.State != dungeon.RoomActive {
		t.Fatal("combat did not start with whole party")
	}
}

func TestFountainDiscovery(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Second", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	f := w.Dungeon.Room("fountain")
	if w.Dungeon.Lit(f.Bounds.Center()) || !w.Dungeon.Lit(w.Dungeon.Start) {
		t.Fatal("incorrect initial lighting")
	}
	p.Position = protocol.Vec2{Y: f.Bounds.Min.Y + 1}
	w.Step(config.FixedDelta)
	if !w.Dungeon.Lit(f.Bounds.Center()) || w.Players[2].RoomID != f.ID {
		t.Fatal("fountain not discovered by party")
	}
	w.Players[2].Position = w.Dungeon.Start
	w.Step(config.FixedDelta)
	if w.Players[2].Position != w.Dungeon.Start {
		t.Fatal("party gathered again")
	}
	for _, state := range w.Snapshot().Rooms {
		if state.ID == f.ID && state.Visited {
			return
		}
	}
	t.Fatal("missing discovery in snapshot")
}

func TestClericHealConsumesLimitedCell(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Skills[protocol.SlotQ] = protocol.Heal
	p.Resources.HP = 20
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	if p.Resources.HP != 50 {
		t.Fatalf("got hp %v", p.Resources.HP)
	}
	if p.Resources.Ordinary != p.Resources.MaxOrdinary-1 {
		t.Fatal("heal did not consume ordinary cell")
	}
}

func TestNetRespectsControlImmunity(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	w.applyCondition(p, protocol.Root, 50, protocol.TickRate)
	if p.RootedUntil == 0 {
		t.Fatal("net did not root")
	}
	p.ControlImmuneUntil = w.Time + 10
	old := p.RootedUntil
	w.applyCondition(p, protocol.Root, 50, 2*protocol.TickRate)
	if p.RootedUntil != old {
		t.Fatal("control immunity ignored")
	}
}

func TestArcherUsesRealSpecialActions(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = protocol.Vec2{Y: room.Bounds.Min.Y + 5}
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
	archer.Position = protocol.Vec2{Y: room.Bounds.Min.Y + 10}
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
