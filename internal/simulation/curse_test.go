package simulation

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func curseWorld(t *testing.T) (*World, *Player, *Player) {
	t.Helper()
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	w.EnableCurse(true)
	room := w.Dungeon.Route()[3]
	if w.curse.Room != room.ID {
		t.Fatal("wrong fight")
	}
	for i, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger} {
		id := protocol.EntityID(i + 1)
		if err = w.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		p := w.Players[id]
		p.RoomID, p.Position = room.ID, w.curse.Position
	}
	room.State = dungeon.RoomActive
	return w, w.Players[1], w.Players[2]
}

func TestPersonalRune(t *testing.T) {
	for _, mode := range []string{"hit", "shield", "dash", "move", "clear", "death"} {
		w, p, b := curseWorld(t)
		w.damagePlayer(p, 1)
		w.damagePlayer(p, 1)
		before, ally := p.Resources.HP, b.Resources.HP
		w.Tick = 44
		w.resolveRunes()
		if p.Resources.HP != before || p.rune.Due != 45 {
			t.Fatal("early")
		}
		want := before
		switch mode {
		case "hit":
			want -= 6
		case "shield":
			p.ShieldUntil = 4
			want -= 2.4
		case "dash":
			p.InvulnerableUntil = 3
		case "move":
			p.Position.X += 1.51
		case "clear":
			w.checkCombatEnd()
		case "death":
			w.damagePlayer(p, 999)
			want = 0
		}
		if (mode == "death" || mode == "clear") && p.rune.Due != 0 {
			t.Fatal(mode)
		}
		w.Tick++
		w.resolveRunes()
		if p.Resources.HP != want || b.Resources.HP != ally || p.rune.Due != 0 {
			t.Fatal(mode, p.Resources.HP, want)
		}
		w.damagePlayer(p, 1)
		if p.rune.Due != 0 {
			t.Fatal("repeat")
		}
	}
}

func TestDealPersistence(t *testing.T) {
	for _, hp := range []float32{1, 130, 160, 175, 180} {
		w, p, b := curseWorld(t)
		w.damagePlayer(b, 999)
		w.checkCombatEnd()
		if !b.Dead || !w.curse.Open || w.waitingForReward() {
			t.Fatal("cursed revive or lock")
		}
		p.Resources.HP = hp
		normal := w.rollOffer(p, "next")
		d := w.dealFor(p)
		if d.Token == 0 || d.Upgrade.Rarity != "Epic" || normal != w.rollOffer(p, "next") {
			t.Fatal(d)
		}
		reconnect := func(id protocol.EntityID) {
			w.RemovePlayer(p.ID)
			if err := w.AddPlayer(id, p.Name, p.Class); err != nil {
				t.Fatal(err)
			}
			p = w.Players[id]
		}
		reconnect(3)
		if w.dealFor(p) != d {
			t.Fatal("reroll")
		}
		a := protocol.Action{Kind: protocol.ActionDeal, Sequence: 1, Choice: 1, OfferToken: d.Token}
		before := p.Resources
		if err := w.ApplyAction(p.ID, a); err != nil {
			t.Fatal(err)
		}
		before.HP, before.MaxHP = min(hp, 160), 160
		if p.Resources != before || !p.Upgrades[d.Upgrade] || p.Level != 1 || !b.Dead {
			t.Fatal(p.Resources)
		}
		reconnect(4)
		a.Sequence++
		if w.ApplyAction(p.ID, a) == nil || !p.deal.Accepted || p.Resources != before {
			t.Fatal("repeat charge")
		}
		w.damagePlayer(p, 999)
		w.discoverFountain(w.Dungeon.Route()[4])
		if p.Dead || p.Resources.MaxHP != 160 || p.Resources.HP != 48 || !p.Upgrades[d.Upgrade] {
			t.Fatal("revive", p.Resources)
		}
	}
}

func TestDealIndependentChoices(t *testing.T) {
	w, hero, ally := curseWorld(t)
	w.checkCombatEnd()
	first, second := w.dealFor(hero), w.dealFor(ally)
	before, other := hero.Resources, ally.Resources
	// Esc only closes the client panel. No action reaches the server.
	for range 3 {
		w.Snapshot()
		if hero.Resources != before || w.dealFor(hero) != first {
			t.Fatal("unconfirmed deal changed on reopen")
		}
	}
	if err := w.ApplyAction(ally.ID, protocol.Action{Kind: protocol.ActionDeal, Sequence: 1, Choice: 3, OfferToken: second.Token}); err != nil {
		t.Fatal(err)
	}
	if !ally.deal.Chains || ally.Resources != other || hero.Resources != before || w.dealFor(hero) != first {
		t.Fatal("chains affected another offer or cost HP")
	}
	if err := w.ApplyAction(hero.ID, protocol.Action{Kind: protocol.ActionDeal, Sequence: 1, Choice: 1, OfferToken: first.Token}); err != nil {
		t.Fatal(err)
	}
	if !hero.deal.Accepted || hero.Resources.MaxHP != before.MaxHP-20 || !hero.Upgrades[first.Upgrade] || ally.Resources != other || !ally.deal.Chains {
		t.Fatal("personal upgrade or payment")
	}
}

func TestDealValidation(t *testing.T) {
	w, p, b := curseWorld(t)
	w.checkCombatEnd()
	d := w.dealFor(p)
	a := protocol.Action{Kind: protocol.ActionDeal, Choice: 1, OfferToken: d.Token}
	reject := func() {
		t.Helper()
		if w.chooseDeal(p, a) == nil || p.deal.Resolved() {
			t.Fatal("accepted invalid deal")
		}
	}
	p.Resources.MaxHP = 20
	reject()
	p.Resources.MaxHP = 21
	if w.dealFor(p).Token == 0 {
		t.Fatal("positive max")
	}
	p.Position.X += 5
	reject()
	p.Position = w.curse.Position
	p.RoomID = b.RoomID + "other"
	reject()
	p.RoomID = b.RoomID
	a.OfferToken++
	reject()
	a.OfferToken = d.Token
	for i := 0; i < 6; i++ {
		offer := w.dealFor(p)
		if offer.Upgrade.Ability == "" {
			break
		}
		p.Upgrades[offer.Upgrade] = true
		reject()
	}
	if d := w.dealFor(p); d.Upgrade.Ability != "" || w.chooseDeal(p, protocol.Action{Choice: 3, OfferToken: d.Token}) != nil || !p.deal.Chains {
		t.Fatal("chains unavailable after exhausting upgrades")
	}
	bOffer := w.dealFor(b)
	w.startRoom(w.Dungeon.Route()[5])
	if w.dealFor(b).Token != 0 || w.chooseDeal(b, protocol.Action{Choice: 1, OfferToken: bOffer.Token}) == nil {
		t.Fatal("expired")
	}
}
