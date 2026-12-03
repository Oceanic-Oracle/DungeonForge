package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func newTestWorld(t *testing.T, class protocol.ClassID) (*World, *Player) {
	t.Helper()
	w := NewWorld(1)
	if err := w.AddPlayer(1, "Tester", class); err != nil {
		t.Fatal(err)
	}
	return w, w.Players[1]
}

func TestAbilityRequiresManaAndCells(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Resources.Ordinary = 0
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("ability used without cell")
	}
	p.Resources.Ordinary = 1
	p.Resources.Mana = 0
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("ability used without mana")
	}
	p.Resources.Mana = p.Resources.MaxMana
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	if p.Resources.Ordinary != 0 {
		t.Fatal("cell not consumed")
	}
}

func TestAbilityCooldownAndRLock(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	if err := w.useAbility(p, protocol.SlotR); err == nil {
		t.Fatal("used locked R")
	}
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	p.Resources.Mana = p.Resources.MaxMana
	p.Resources.Heavy = p.Resources.MaxHeavy
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("ignored cooldown")
	}
}

func TestRoomClearRestoresOnlyOrdinaryAndDashes(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = room.Bounds.Center()
	p.RoomID = room.ID
	p.Resources.HP = 30
	p.Resources.Ordinary = 0
	p.Resources.Heavy = 0
	p.Resources.Dashes = 0
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomActive {
		t.Fatalf("room state %s", room.State)
	}
	for _, e := range w.Enemies {
		w.damageEnemy(e, 1000, p.ID)
	}
	w.Step(config.FixedDelta)
	if room.State != dungeon.RoomCleared {
		t.Fatalf("room state %s", room.State)
	}
	if p.Resources.Ordinary != p.Resources.MaxOrdinary || p.Resources.Dashes != p.Resources.MaxDashes {
		t.Fatal("ordinary/dashes not restored")
	}
	if p.Resources.HP != 30 {
		t.Fatal("health restored after combat")
	}
	if p.Resources.Heavy != 0 {
		t.Fatal("heavy cells restored after combat")
	}
}

func TestFountainOnlyOnceAndUpgrade(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = w.Dungeon.Fountains[0].Position
	p.Resources.HP = 1
	p.Resources.Heavy = 0
	p.Resources.Dashes = 0
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	if p.Level != 2 || p.Resources.HP != p.Resources.MaxHP || p.Resources.Heavy != p.Resources.MaxHeavy || p.Resources.Dashes != p.Resources.MaxDashes {
		t.Fatal("fountain did not restore resources/level")
	}
	if err := w.ChooseUpgrade(p.ID, 3); err != nil {
		t.Fatal(err)
	}
	if !p.RUnlocked {
		t.Fatal("R not unlocked")
	}
	level := p.Level
	p.Resources.HP = 1
	if err := w.ActivateFountain(p.ID); err == nil {
		t.Fatal("second activation accepted")
	}
	if p.Level != level || p.Resources.HP != 1 {
		t.Fatal("second activation granted rewards")
	}
}

func TestDashBlockedByWall(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = protocol.Vec2{X: 7, Y: 0}
	p.Aim = protocol.Vec2{X: 1}
	p.Input.Move = protocol.Vec2{}
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if p.Position.X > 7.46 {
		t.Fatalf("dash crossed wall: %+v", p.Position)
	}
	if p.Resources.Dashes != p.Resources.MaxDashes-1 {
		t.Fatal("dash charge not consumed")
	}
}

func TestInputRejectsStaleAndInvalidValues(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	if err := w.ApplyInput(p.ID, protocol.Input{Sequence: 2, Move: protocol.Vec2{X: 10}}); err != nil {
		t.Fatal(err)
	}
	if p.Input.Move.Length() > 1.001 {
		t.Fatal("input not clamped")
	}
	if err := w.ApplyInput(p.ID, protocol.Input{Sequence: 2}); err == nil {
		t.Fatal("accepted stale input")
	}
}

func TestGroupWipeResetsRoomAndRespawns(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = room.Bounds.Center()
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	p.Resources.HP = 1
	w.damagePlayer(p, 10)
	w.Step(config.FixedDelta)
	if p.Dead || p.Position != w.Checkpoint {
		t.Fatal("player not respawned")
	}
	if room.State != dungeon.RoomIdle || len(w.Enemies) != 0 {
		t.Fatal("combat not reset")
	}
	if p.Resources.HP != p.Resources.MaxHP || p.Resources.Heavy != p.Resources.MaxHeavy {
		t.Fatal("respawn resources not defined as full")
	}
}
