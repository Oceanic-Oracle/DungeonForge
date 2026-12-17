package simulation

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestActionSequenceRejectsReplay(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Skills[protocol.SlotQ] = protocol.PowerShot
	action := protocol.Action{Sequence: 1, Kind: protocol.ActionAbility, Slot: protocol.SlotQ}
	if err := w.ApplyAction(p.ID, action); err != nil {
		t.Fatal(err)
	}
	p.Resources.Mana = p.Resources.MaxMana
	p.Cooldowns[protocol.PowerShot] = 0
	if err := w.ApplyAction(p.ID, action); err == nil {
		t.Fatal("replayed accepted action")
	}
}
func TestUpgradeValidation(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	if err := w.ChooseUpgrade(p.ID, protocol.Action{Choice: 1}); err == nil {
		t.Fatal("upgrade without fountain")
	}
	p.Offer = w.rollOffer(p, "one")
	if err := w.ChooseUpgrade(p.ID, protocol.Action{Choice: 9, OfferToken: p.Offer.Token}); err == nil {
		t.Fatal("invalid upgrade accepted")
	}
	if p.Offer.Token == 0 {
		t.Fatal("invalid choice consumed upgrade")
	}
}
