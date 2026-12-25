package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestChest47cTrainingFreshLid(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Hero", p.Guardian); err != nil {
		t.Fatal(err)
	}
	action := func(a p.Action, valid bool) {
		t.Helper()
		a.Sequence = w.Players[1].LastActionSequence + 1
		a.Epoch = w.practice.Epoch
		if err := w.ApplyAction(1, a); (err == nil) != valid {
			t.Fatal(a, err)
		}
	}
	spawn := func() p.Action {
		t.Helper()
		g := w.Dungeon.Opening(w.Dungeon.Neighbors("chest")[0])
		w.Players[1].Position = g.Position.Add(g.Inward.Mul(2))
		w.Step(config.FixedDelta)
		for i := 0; i < 400 && w.Dungeon.Room("chest").State == dungeon.RoomActive; i++ {
			for _, e := range w.Enemies {
				e.Dead = true
			}
			w.Step(config.FixedDelta)
		}
		ss := w.Snapshot()
		if len(ss.Chests) != 1 || ss.Chests[0].Opened {
			t.Fatal("fresh chest wasn't shut", ss.Chests)
		}
		w.Players[1].Position = ss.Chests[0].Position
		v := w.Snapshot().Players[0].Relics
		if v == nil || v.OfferToken == 0 {
			t.Fatal("missing offer")
		}
		slot := -1
		if v.Best[v.Nearby.Kind] == 0 {
			slot = 0
		}
		return p.Action{Kind: p.ActionClaim, Chest: v.Nearby.Room, Choice: slot, OfferToken: v.OfferToken, RelicRevision: v.Revision}
	}
	first := spawn()
	bad := first
	bad.OfferToken++
	action(bad, false)
	if w.Snapshot().Chests[0].Opened {
		t.Fatal("rejected claim opened chest")
	}
	action(first, true)
	if !w.Snapshot().Chests[0].Opened {
		t.Fatal("claimed chest didn't open")
	}
	// Returning to the hub preserves acquired inventory history; this is a
	// different physical chest even though the training room ID is reused.
	action(p.Action{Kind: p.ActionTraining, Command: "center"}, true)
	if len(w.Snapshot().Chests) != 0 || len(w.Players[1].Relics.History) != 1 {
		t.Fatal("center did not preserve inventory and reset chest")
	}
	second := spawn()
	if second.Choice != -1 {
		t.Fatal("expected duplicate shard")
	}
	action(second, true)
	if !w.Snapshot().Chests[0].Opened || w.Players[1].Relics.Shards != 1 {
		t.Fatal("duplicate didn't open chest")
	}
	action(p.Action{Kind: p.ActionTraining, Command: "repeat"}, true)
	w.Step(config.FixedDelta)
	for i := 0; i < 400 && w.Dungeon.Room("chest").State == dungeon.RoomActive; i++ {
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
	}
	if ch := w.Snapshot().Chests; len(ch) != 1 || ch[0].Opened {
		t.Fatal("repeat reused open flag", ch)
	}
}
