package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestActionSequenceRejectsReplay(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	action := protocol.Action{Sequence: 1, Kind: protocol.ActionAbility, Slot: protocol.SlotQ}
	if err := w.ApplyAction(p.ID, action); err != nil {
		t.Fatal(err)
	}
	p.Resources.Mana = p.Resources.MaxMana
	p.Resources.Heavy = p.Resources.MaxHeavy
	p.Cooldowns[protocol.SlotQ] = 0
	if err := w.ApplyAction(p.ID, action); err == nil {
		t.Fatal("replayed accepted action")
	}
}
func TestUpgradeValidation(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	if err := w.ChooseUpgrade(p.ID, 1); err == nil {
		t.Fatal("upgrade without fountain")
	}
	p.PendingUpgrade = true
	if err := w.ChooseUpgrade(p.ID, 9); err == nil {
		t.Fatal("invalid upgrade accepted")
	}
	if !p.PendingUpgrade {
		t.Fatal("invalid choice consumed upgrade")
	}
}
