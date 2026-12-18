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

func TestAbilityRequiresMana(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Skills[protocol.SlotQ] = protocol.Aegis
	cost := config.Classes[p.Class].Abilities[protocol.Aegis].Mana
	p.Resources.Mana = cost - 1
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("ability used without mana")
	}
	p.Resources.Mana = cost
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	if p.Resources.Mana != 0 {
		t.Fatal("mana not consumed")
	}
}

func TestClericAbilityRequiresCell(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Skills[protocol.SlotQ] = protocol.Heal
	p.Resources.HP = 20
	p.Resources.Ordinary = 0
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("heal used without cell")
	}
	p.Resources.Ordinary = 1
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	if p.Resources.Ordinary != 0 {
		t.Fatal("cell not consumed")
	}
}

func TestAbilityCooldownAndEmptySlot(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Skills[protocol.SlotQ] = protocol.PowerShot
	if err := w.useAbility(p, protocol.SlotR); err == nil {
		t.Fatal("used empty R")
	}
	if err := w.useAbility(p, protocol.SlotQ); err != nil {
		t.Fatal(err)
	}
	p.Resources.Mana = p.Resources.MaxMana
	if err := w.useAbility(p, protocol.SlotQ); err == nil {
		t.Fatal("ignored cooldown")
	}
}

func TestRoomClearRestoresOnlyClericOrdinaryCells(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	room := w.Dungeon.Room("hall")
	p.Position = room.Bounds.Center()
	p.RoomID = room.ID
	p.Resources.HP = 30
	p.Resources.Mana = 20
	p.Resources.Ordinary = 0
	p.Resources.Heavy = 0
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
	if p.Resources.Ordinary != p.Resources.MaxOrdinary {
		t.Fatal("ordinary cells not restored")
	}
	if p.Resources.HP != 30 {
		t.Fatal("health restored after combat")
	}
	if p.Resources.Heavy != 0 {
		t.Fatal("heavy cells restored after combat")
	}
	if p.Resources.Mana >= p.Resources.MaxMana {
		t.Fatal("combat clear restored mana to full")
	}
}

func TestManaRegeneratesWithoutExceedingMaximum(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Resources.Mana = 10
	w.updatePlayers(config.FixedDelta)
	want := float32(10) + config.Classes[p.Class].ManaRegen*config.FixedDelta
	if p.Resources.Mana != want {
		t.Fatalf("mana=%v, want %v", p.Resources.Mana, want)
	}
	for i := 0; i < 300; i++ {
		w.updatePlayers(config.FixedDelta)
	}
	if p.Resources.Mana != p.Resources.MaxMana {
		t.Fatalf("mana exceeded or did not reach cap: %v/%v", p.Resources.Mana, p.Resources.MaxMana)
	}
}

func TestManaUpgradeReplacesCellUpgradeForManaClasses(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Offer = w.rollOffer(p, "one")
	p.Offer.Choices[1] = protocol.Reward{Stat: "resource"}
	maxMana := p.Resources.MaxMana
	if err := w.ChooseUpgrade(p.ID, protocol.Action{Choice: 2, OfferToken: p.Offer.Token}); err != nil {
		t.Fatal(err)
	}
	if p.Resources.MaxMana != maxMana+20 || p.Resources.MaxOrdinary != 0 {
		t.Fatalf("incorrect mana upgrade: %+v", p.Resources)
	}
}

func TestFountainRestoresMana(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = w.Dungeon.Fountains[0].Position
	// Select a real skill offer for the assignment and replay checks below.
	for seed := int64(1); seed <= 100; seed++ {
		w.seed = seed
		offer := w.rollOffer(p, w.Dungeon.Fountains[0].ID)
		if offer.Choices[0].Skill != "" {
			break
		}
	}
	p.Resources.Mana = 0
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	if p.Resources.Mana != 0 {
		t.Fatal("early restore")
	}
	chooseSkill(t, w, p, protocol.SlotE)
	if p.Resources.Mana != p.Resources.MaxMana {
		t.Fatalf("fountain mana=%v/%v", p.Resources.Mana, p.Resources.MaxMana)
	}
}

func TestFountainOnlyOnceAndUpgrade(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = w.Dungeon.Fountains[0].Position
	p.Resources.HP = 1
	p.Resources.Mana = 0
	p.Resources.Heavy = 0
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	chooseSkill(t, w, p, protocol.SlotR)
	if p.Level != 2 || p.Resources.HP != 1+.5*p.Resources.MaxHP || p.Resources.Mana != p.Resources.MaxMana || p.Resources.Heavy != p.Resources.MaxHeavy {
		t.Fatal("fountain did not restore resources/level")
	}
	if p.Skills[protocol.SlotR] == "" {
		t.Fatal("no skill")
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
	p.Position = protocol.Vec2{X: 9, Y: 67}
	p.Aim = protocol.Vec2{X: 1}
	p.Input.Move = protocol.Vec2{}
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if p.Position.X > 9.46 {
		t.Fatalf("dash crossed wall: %+v", p.Position)
	}
	if p.Resources.Mana != p.Resources.MaxMana-config.DashManaCost {
		t.Fatal("dash mana not consumed")
	}
}

func TestDashUsesManaWithoutChargeLimit(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		w, p := newTestWorld(t, class)
		p.Resources.Mana = config.DashManaCost - 1
		if err := w.dash(p); err == nil {
			t.Fatalf("%s dashed without mana", class)
		}
		for i := 0; i < 4; i++ {
			p.Resources.Mana = p.Resources.MaxMana
			p.DashCooldown = 0
			p.Aim = p.Aim.Mul(-1)
			if err := w.dash(p); err != nil {
				t.Fatalf("%s dash %d failed despite mana and cooldown: %v", class, i, err)
			}
		}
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

func TestGroupWipeEndsRun(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	room := w.Dungeon.Room("hall")
	p.Position = room.Bounds.Center()
	p.RoomID = room.ID
	w.Step(config.FixedDelta)
	p.Resources.HP = 1
	w.damagePlayer(p, 10)
	w.Step(config.FixedDelta)
	if !p.Dead || !w.Snapshot().Defeat {
		t.Fatal("wipe must end run")
	}
}
func TestFountainApproachAndCheckpoint(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	f := w.Dungeon.Fountains[0].Position
	p.Position = w.Dungeon.Move(f.Add(protocol.Vec2{Y: -3}), protocol.Vec2{Y: 3}, .55)
	if p.Position.Distance(f) < 1.82 {
		t.Fatal("entered fountain")
	}
	w.Step(config.FixedDelta)
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	if w.Checkpoint == w.Dungeon.Start || !w.Dungeon.CanOccupy(w.Checkpoint, .55) {
		t.Fatal("blocked respawn")
	}
}
