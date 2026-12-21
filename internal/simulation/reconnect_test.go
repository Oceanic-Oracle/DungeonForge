package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func chooseFirstReward(t *testing.T, w *World, p *Player) {
	t.Helper()
	a := protocol.Action{Choice: 1, OfferToken: p.Offer.Token}
	if p.Offer.Choices[0].Skill != "" {
		a.Slot = protocol.SlotQ
	}
	if err := w.ChooseUpgrade(p.ID, a); err != nil {
		t.Fatal(err)
	}
}
func chooseSkill(t *testing.T, w *World, p *Player, slot protocol.AbilitySlot) {
	t.Helper()
	for i, r := range p.Offer.Choices {
		if r.Skill != "" {
			a := protocol.Action{Kind: protocol.ActionUpgrade, Choice: i + 1, Slot: slot, OfferToken: p.Offer.Token, Sequence: p.LastActionSequence + 1}
			if err := w.ApplyAction(p.ID, a); err != nil {
				t.Fatal(err)
			}
			if p.Skills[slot] != r.Skill || w.ApplyAction(p.ID, a) == nil || w.ChooseUpgrade(p.ID, a) == nil {
				t.Fatal("assignment or replay")
			}
			return
		}
	}
	t.Fatal("missing skill")
}
func TestReconnectPreservesFountainAndPendingUpgrade(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = w.Dungeon.Fountains[0].Position
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	p.Offer.Choices[0] = protocol.Reward{Skill: protocol.Heal}
	offer := p.Offer
	reconnect := func(id protocol.EntityID) {
		w.RemovePlayer(p.ID)
		if err := w.AddPlayer(id, p.Name, p.Class); err != nil {
			t.Fatal(err)
		}
		p = w.Players[id]
	}
	reconnect(2)
	if p.Offer != offer || p.Level != 1 || p.Used[offer.Fountain] {
		t.Fatal("pending progress lost")
	}
	chooseSkill(t, w, p, protocol.SlotR)
	skill := p.Skills[protocol.SlotR]
	reconnect(3)
	if len(p.RewardHistory) != 1 || p.RewardHistory[0].Skill != skill {
		t.Fatal("reward history lost or duplicated")
	}
	if p.Level != 2 || p.Offer.Token != 0 || p.Skills[protocol.SlotR] != skill || !p.Used[offer.Fountain] || w.ActivateFountain(p.ID) == nil {
		t.Fatal("lost reward or duplicate use")
	}
}
func TestTwoFountains(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	if err := w.AddPlayer(2, "Ally", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	other := w.Players[2]
	w.damagePlayer(other, 999)
	f := w.Dungeon.Fountains[0]
	p.Position = f.Position.Add(protocol.Vec2{Y: 2})
	w.Step(config.FixedDelta)
	if other.Dead || other.Resources.HP != 33 || other.Position.Distance(p.Position) < 2*config.PlayerRadius || !w.Dungeon.CanOccupy(other.Position, config.PlayerRadius) || w.ActivateFountain(other.ID) != nil {
		t.Fatalf("revival %+v", other)
	}
	p.Resources.HP = 60
	if err := w.ActivateFountain(p.ID); err != nil {
		t.Fatal(err)
	}
	offer := p.Offer
	if offer != w.rollOffer(p, f.ID) || offer.Token == other.Offer.Token || p.Resources.HP != 60 {
		t.Fatal("unstable or shared")
	}
	for i, r := range offer.Choices {
		for _, prev := range offer.Choices[:i] {
			if prev == r {
				t.Fatal("duplicate")
			}
		}
	}
	if w.ChooseUpgrade(p.ID, protocol.Action{OfferToken: other.Offer.Token, Choice: 1}) == nil {
		t.Fatal("foreign offer")
	}
	w.damagePlayer(other, 999)
	p.Position = w.Dungeon.Start
	w.Step(config.FixedDelta)
	p.Position = f.Position.Add(protocol.Vec2{Y: 2})
	w.Step(config.FixedDelta)
	if !other.Dead {
		t.Fatal("repeat resurrection")
	}
	p.Position = w.Dungeon.Fountains[1].Position
	w.Step(config.FixedDelta)
	if other.Dead || other.Resources.HP != 33 || other.Offer.Token == 0 {
		t.Fatal("second visit did not revive or erased previous offer")
	}
	if w.ActivateFountain(p.ID) != nil || p.Offer != offer {
		t.Fatal("overwritten")
	}
	p.Offer.Choices[0] = protocol.Reward{Stat: "health"}
	a := protocol.Action{Choice: 1, OfferToken: offer.Token}
	if w.ChooseUpgrade(p.ID, a) != nil || p.Resources.HP != 175 || p.Resources.MaxHP != 205 {
		t.Fatal(p.Resources)
	}
	if w.ActivateFountain(p.ID) != nil || p.Offer.Fountain != w.Dungeon.Fountains[1].ID || w.ChooseUpgrade(p.ID, a) == nil {
		t.Fatal("stale choice accepted")
	}
	p.Offer.Choices[0] = protocol.Reward{Skill: protocol.Aegis}
	chooseSkill(t, w, p, protocol.SlotE)
	if len(p.Used) != 2 || p.Resources.HP != 205 || p.Level != 3 {
		t.Fatal("cap or second reward")
	}
}
func TestReplacementKeepsCooldown(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Skills[protocol.SlotR] = protocol.Cleave
	if w.useAbility(p, protocol.SlotR) != nil {
		t.Fatal("cast")
	}
	p.Offer = w.rollOffer(p, "one")
	for _, r := range p.Offer.Choices {
		if r.Skill == protocol.Cleave {
			t.Fatal("already equipped")
		}
	}
	p.Offer.Choices[0] = protocol.Reward{Skill: protocol.Shout}
	chooseSkill(t, w, p, protocol.SlotR)
	p.Offer = w.rollOffer(p, "two")
	p.Offer.Choices[0] = protocol.Reward{Skill: protocol.Cleave}
	a := protocol.Action{Choice: 1, OfferToken: p.Offer.Token, Slot: "F"}
	if w.ChooseUpgrade(p.ID, a) == nil {
		t.Fatal("invalid slot")
	}
	a.Slot = protocol.SlotQ
	if w.ChooseUpgrade(p.ID, a) != nil || w.useAbility(p, a.Slot) == nil || w.Snapshot().Players[0].Cooldowns[a.Slot] != 5 {
		t.Fatal("cooldown lost")
	}
}
func TestClericOfflineAtClear(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	if err := w.AddPlayer(2, "Other", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	room := w.Dungeon.Room("hall")
	w.Players[2].Position = room.Bounds.Center()
	w.Step(config.FixedDelta)
	p.Resources.Ordinary, p.Resources.MaxOrdinary, p.Resources.Heavy = 1, 5, 0
	w.RemovePlayer(p.ID)
	for _, e := range w.Enemies {
		w.damageEnemy(e, 1000, 2)
	}
	w.Step(config.FixedDelta)
	w.Step(config.FixedDelta)
	for _, id := range []protocol.EntityID{3, 4} {
		if err := w.AddPlayer(id, p.Name, p.Class); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
		r := w.Players[id].Resources
		if r.Ordinary != 3 || r.MaxOrdinary != 5 || r.Heavy != 0 {
			t.Fatal(id, r)
		}
		w.RemovePlayer(id)
	}
}

func TestIndependentRollsAndClericResource(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	if err := w.AddPlayer(2, "Other", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	f := w.Dungeon.Fountains[0]
	first := w.rollOffer(p, f.ID)
	p.Position = f.Position
	w.Players[2].Position = f.Position
	if w.ActivateFountain(2) != nil || w.ActivateFountain(p.ID) != nil || w.ActivateFountain(p.ID) != nil || p.Offer != first {
		t.Fatal("order changed personal choices")
	}
	p.Resources.Ordinary, p.Resources.Heavy = 0, 0
	p.Offer.Choices[0] = protocol.Reward{Stat: "resource"}
	if w.ChooseUpgrade(p.ID, protocol.Action{OfferToken: p.Offer.Token, Choice: 1}) != nil || p.Resources.MaxOrdinary != 3 || p.Resources.Ordinary != 3 || p.Resources.Heavy != 1 || p.Resources.MaxHeavy != 1 {
		t.Fatal(p.Resources)
	}
	fresh, hero := newTestWorld(t, protocol.Cleric)
	if hero.Level != 1 || len(hero.Used) != 0 || hero.Resources.MaxOrdinary != 2 || hero.Resources.Ordinary != 2 || fresh.rollOffer(hero, f.ID) != first {
		t.Fatal("new run")
	}
}
