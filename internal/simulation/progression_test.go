package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestFullDungeonVictory(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	runToVictory(t, w, p)
}

func runToVictory(t *testing.T, w *World, p *Player) {
	t.Helper()
	if err := w.AddPlayer(2, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	solo := []protocol.EnemyKind{protocol.SkeletonWarrior, protocol.SkeletonArcher, protocol.SkeletonCleric}
	completed := 0
	for _, room := range w.Dungeon.Route()[1:] {
		if len(room.Spawns) == 0 {
			f := &w.Dungeon.Fountains[completed-1]
			p.Position = f.Position.Add(protocol.Vec2{Y: -2})
			w.Step(config.FixedDelta)
			if p.RoomID != room.ID || !f.Active || w.ActivateFountain(p.ID) != nil {
				t.Fatalf("unavailable fountain after fight %d", completed)
			}
			chooseFirstReward(t, w, p)
			continue
		}
		if completed < len(solo) && (len(room.Spawns) != 1 || room.Spawns[0].Kind != solo[completed] || room.Spawns[0].Elite) {
			t.Fatalf("unexpected encounter in %s", room.ID)
		}
		p.Position = room.Bounds.Center()
		p.RoomID = room.ID
		w.Step(config.FixedDelta)
		if room.State != dungeon.RoomActive {
			t.Fatalf("%s did not start", room.ID)
		}
		if room.Role == dungeon.RoleFinal {
			if w.Dungeon.Fountains[completed].Active {
				t.Fatal("final fountain activated before victory")
			}
			w.damagePlayer(w.Players[2], 999)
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
	if completed != 7 || !w.Victory || len(p.Used) != 6 || !w.Dungeon.Fountains[6].Active || w.Players[2].Dead {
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
	guardian.Skills[protocol.SlotQ] = protocol.Aegis
	cleric.Skills[protocol.SlotE] = protocol.Wave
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
	if cleric.SlowUntil != 0 || cleric.RootedUntil != 0 {
		t.Fatal("cleanse failed")
	}
}
