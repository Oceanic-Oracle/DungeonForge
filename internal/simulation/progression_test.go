package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestFullDungeonVictory(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	completed := 0
	for _, room := range w.Dungeon.Rooms {
		if len(room.Spawns) == 0 {
			continue
		}
		p.Position = room.Bounds.Center()
		p.RoomID = room.ID
		w.Step(config.FixedDelta)
		if room.State != dungeon.RoomActive {
			t.Fatalf("%s did not start", room.ID)
		}
		for _, enemy := range w.Enemies {
			w.damageEnemy(enemy, 10000, p.ID)
		}
		w.Step(config.FixedDelta)
		if room.State != dungeon.RoomCleared {
			t.Fatalf("%s not cleared", room.ID)
		}
		completed++
	}
	if completed != 4 || !w.Victory {
		t.Fatalf("completed=%d victory=%v", completed, w.Victory)
	}
}

func TestTargetSelectionUsesThreat(t *testing.T) {
	w, near := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Damager", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	far := w.Players[2]
	near.Position = protocol.Vec2{X: 1}
	far.Position = protocol.Vec2{X: 8}
	enemy := &Enemy{Position: protocol.Vec2{}, Threat: make(map[protocol.EntityID]float32)}
	enemy.Threat[far.ID] = 500
	if target := w.selectTarget(enemy); target != far {
		t.Fatal("target selection ignored threat")
	}
}

func TestGuardianProtectsAlliesAndClericCleanses(t *testing.T) {
	w, guardian := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Cleric", protocol.Cleric); err != nil {
		t.Fatal(err)
	}
	cleric := w.Players[2]
	cleric.Position = guardian.Position
	if err := w.useAbility(guardian, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	before := cleric.Resources.HP
	w.damagePlayer(cleric, 100)
	if before-cleric.Resources.HP >= 60 {
		t.Fatal("group shield did not reduce damage")
	}
	cleric.SlowUntil = w.Time + 5
	cleric.RootedUntil = w.Time + 5
	if err := w.useAbility(cleric, protocol.SlotE); err != nil {
		t.Fatal(err)
	}
	if cleric.SlowUntil != 0 || cleric.RootedUntil != 0 || cleric.DamageBuffUntil <= w.Time {
		t.Fatal("cleanse/buff failed")
	}
}
