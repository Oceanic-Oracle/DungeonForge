package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestTraining(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Hero", p.Cleric); err != nil {
		t.Fatal(err)
	}
	cmd := func(command string, a p.Action) {
		t.Helper()
		a.Kind = p.ActionTraining
		a.Command = command
		a.Sequence = w.Players[1].LastActionSequence + 1
		a.Epoch = w.practice.Epoch
		if err := w.ApplyAction(1, a); err != nil {
			t.Fatal(command, err)
		}
	}
	enter := func(id p.RoomID) {
		t.Helper()
		r := w.Dungeon.Room(id)
		g := w.Dungeon.Opening(w.Dungeon.Neighbors(id)[0])
		w.Players[1].Position = g.Position.Add(g.Inward.Mul(2))
		w.Step(config.FixedDelta)
		if !r.Visited {
			t.Fatal(id, w.Players[1].RoomID)
		}
	}
	reset := func() { cmd("center", p.Action{}) }
	repeat := func() { cmd("repeat", p.Action{}); w.Step(config.FixedDelta) }
	cmd("bind", p.Action{Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: p.Heal}})
	cmd("max", p.Action{})
	if got, want := len(w.Players[1].Upgrades), (2+len(config.UpgradeableSkills[p.Cleric]))*len(config.UpgradeRarities); got != want {
		t.Fatalf("max: got %d upgrades, want %d", got, want)
	}
	enter("yard")
	if len(w.Players) != 3 || len(w.Enemies) != 4 {
		t.Fatal("yard")
	}
	w.Players[1].Position = w.Dungeon.Room("yard").Bounds.Center()
	if err = w.useAbility(w.Players[1], p.SlotQ); err != nil {
		t.Fatal(err)
	}
	healed := false
	for id := range w.practice.allies {
		if w.Players[id].Resources.HP > 40 {
			healed = true
		}
	}
	if !healed {
		t.Fatal("healing")
	}
	cmd("wound", p.Action{})
	for id := range w.practice.allies {
		if w.Players[id].Resources.HP != 20 {
			t.Fatal("wound")
		}
	}
	reset()
	cmd("fallen", p.Action{})
	enter("spring1")
	for _, a := range w.Players {
		if a.Dead {
			t.Fatal("revive")
		}
	}
	w.Players[1].Position = w.Dungeon.Fountains[0].Position.Add(p.Vec2{X: 2})
	if err = w.ActivateFountain(1); err != nil {
		t.Fatal(err)
	}
	repeat()
	if w.Players[1].Offer.Token != 0 || w.waitingForReward() {
		t.Fatal("reward")
	}
	reset()
	cmd("base", p.Action{})
	clearRoom := func() {
		for _, e := range w.Enemies {
			w.damageEnemy(e, 99999, 1)
		}
		w.Step(config.FixedDelta)
	}
	for _, choice := range []int{0, 1, 2} {
		cmd("fallen", p.Action{})
		enter("curse")
		clearRoom()
		hero := w.Players[1]
		hero.Position = w.curse.Position
		for id := range w.practice.allies {
			if !w.Players[id].Dead {
				t.Fatal("cursed revival")
			}
		}
		deal := w.dealFor(hero)
		old := hero.Resources.MaxHP
		if deal.Token == 0 {
			t.Fatal("missing deal")
		}
		if choice != 0 {
			if err := w.chooseDeal(hero, p.Action{Choice: choice, OfferToken: deal.Token}); err != nil {
				t.Fatal(err)
			}
			if choice == 1 && hero.Resources.MaxHP != old-p.CurseCost || choice == 2 && hero.Resources.MaxHP != old {
				t.Fatal("price")
			}
		}
		enter("archer")
		if w.curse.Open || w.dealFor(hero).Token != 0 {
			t.Fatal("expired deal")
		}
		reset()
	}
	cmd("class", p.Action{Class: p.Ranger})
	if w.Players[1].Class != p.Ranger || len(w.Players[1].Upgrades) != 0 {
		t.Fatal("class")
	}
	for i, phase := range []int{1, 2, 2, 2} {
		cmd("boss", p.Action{Choice: i})
		w.Players[1].Resources.HP = 37
		enter("king")
		if w.king == nil || w.king.Phase != phase {
			t.Fatal("phase", i)
		}
		if i == 3 && w.king.Action != p.Roar {
			t.Fatal("legacy transition preset")
		}
		repeat()
		if w.king == nil || w.king.Phase != phase || w.Players[1].Resources.HP != 37 {
			t.Fatal("repeat")
		}
		w.damagePlayer(w.Players[1], 999)
		w.Step(config.FixedDelta)
		if !w.Defeat {
			t.Fatal("defeat")
		}
		repeat()
		w.damageEnemy(w.king.boss, 99999, 1)
		w.Step(config.FixedDelta)
		if !w.Victory {
			t.Fatal("win")
		}
		reset()
	}
	enter("horde")
	repeat()
	for i := 1; i <= len(w.Dungeon.Room("horde").Waves); i++ {
		for j := 0; j < 600 && w.wave.Phase != p.WaveActive; j++ {
			w.Step(config.FixedDelta)
		}
		if w.wave.Number != i || len(w.Enemies) == 0 {
			t.Fatal("wave", i)
		}
		swarmSteps(w, config.HordeRise)
		clearRoom()
	}
	if w.wave.Phase != p.WaveComplete {
		t.Fatal("horde")
	}
	repeat()
	if w.wave.Total != len(w.Dungeon.Room("horde").Waves) || w.wave.Number != 1 {
		t.Fatal(w.wave)
	}
	for _, kind := range []p.Relic{p.Feather, p.StoneSeal, p.AmberVessel, p.WindSpurs, p.HunterTip} {
		reset()
		cmd("drop", p.Action{Relic: kind, Choice: 1})
		enter("chest")
		for _, e := range w.Enemies {
			w.damageEnemy(e, 99999, 1)
		}
		w.Step(config.FixedDelta)
		if len(w.chests) != 1 || len(w.Players[1].pending) != 1 {
			t.Fatal("chest")
		}
		hero := w.Players[1]
		hero.Position = w.chests[0].Position
		drop, token := w.nearbyDrop(hero)
		if token == 0 {
			t.Fatal("open chest")
		}
		if err = w.claim(hero, p.Action{Chest: drop.Room, OfferToken: token, RelicRevision: hero.Relics.Revision}); err != nil {
			t.Fatal(err)
		}
		if hero.Relics.Best[kind] != 1 {
			t.Fatal("loot")
		}
		repeat()
		if w.Players[1].Relics.Best[kind] != 0 {
			t.Fatal("duplicate loot")
		}
		if len(w.chests) != 0 || len(w.Players[1].pending) != 0 {
			t.Fatal("repeat chest")
		}
	}
	reset()
	if w.ApplyAction(1, p.Action{Epoch: 1, Sequence: 100, Kind: p.ActionTraining, Command: "immortal"}) == nil {
		t.Fatal("stale")
	}
	if NewWorld(1).practice != nil {
		t.Fatal("leak")
	}
}
