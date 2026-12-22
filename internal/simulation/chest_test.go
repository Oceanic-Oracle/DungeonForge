package simulation

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"os"
	"slices"
	"testing"
)

func TestChestSites(t *testing.T) {
	n := 50
	if os.Getenv("DF_CHESTS") == "1" {
		n = 10000
	}
	total, peak, frags := 0, 0, 0
	for seed := 1; seed <= n; seed++ {
		g, err := d.GenerateMaze(int64(seed))
		if err != nil {
			t.Fatal(err)
		}
		w := layoutWorld(t, int64(seed), g.Layout)
		w.EnableCurse(true)
		for _, room := range w.Dungeon.Rooms {
			room.Visited = true
			danger, _ := room.InitialDanger()
			if room.Role != d.RoleCombat || danger.Band != d.High {
				continue
			}
			v := w.chestPosition(room)
			if !w.safeChest(room, v) {
				t.Fatal(seed, room.ID, v)
			}
			w.chests = append(w.chests, p.Chest{Room: room.ID, Position: v})
			total++
		}
		if len(w.chests) > peak {
			peak = len(w.chests)
			packets, err := p.EncodeSnapshotPackets(w.Snapshot())
			if err != nil {
				t.Fatal(err)
			}
			frags = len(packets)
		}
	}
	t.Log(n, total, peak, frags)
}
func TestDelayedChest(t *testing.T) {
	m := studyMaze(15)
	w := layoutWorld(t, 15, m.layout)
	checkStudy(w.AddPlayer(1, "Mira", p.Ranger))
	h := w.Players[1]
	for _, id := range []p.RoomID{"m01", "m06"} {
		room := w.Dungeon.Room(id)
		room.State = d.RoomCleared
		room.Visited = true
		w.chests = append(w.chests, p.Chest{Room: id, Position: w.chestPosition(room)})
		h.pending = append(h.pending, p.RelicDrop{Room: id, Kind: p.Fang, Rank: 1})
	}
	var seq uint32
	apply := func(a p.Action, valid bool) {
		t.Helper()
		seq++
		a.Sequence = seq
		if err := w.ApplyAction(h.ID, a); (err == nil) != valid {
			t.Fatal(a, err)
		}
	}
	visit := func(i int, slot int) p.Action {
		h.Position = w.chests[i].Position
		w.Step(1.0 / 30)
		v := w.Snapshot().Players[0].Relics
		return p.Action{Kind: p.ActionClaim, Chest: v.Nearby.Room, OfferToken: v.OfferToken, Choice: slot, RelicRevision: v.Revision}
	}
	early := visit(0, 0)
	late := visit(1, 2)
	apply(early, false)
	invalid := late
	invalid.Choice = 3
	apply(invalid, false)
	invalid = late
	invalid.Chest = "m01"
	apply(invalid, false)
	invalid = late
	invalid.OfferToken++
	apply(invalid, false)
	apply(late, true)
	apply(late, false)
	if h.Relics.Best[p.Fang] != 1 || h.Relics.Slots[2] != p.Fang || len(h.pending) != 1 {
		t.Fatal(h.Relics)
	}
	upgrade := visit(0, -1)
	apply(early, false)
	h.Relics.Shards = 3
	apply(p.Action{Kind: p.ActionImproveRelic, Relic: p.Fang, RelicRevision: h.Relics.Revision}, true)
	apply(upgrade, false)
	upgrade = visit(0, -1)
	apply(upgrade, true)
	apply(upgrade, false)
	if len(h.pending) != 0 || h.Relics.Shards != 1 || h.Relics.Best[p.Fang] != 2 || h.Relics.Slots[2] != p.Fang {
		t.Fatal(h.Relics)
	}
}

func collectNow(t *testing.T, w *World, h *Player) {
	t.Helper()
	if len(h.pending) == 0 {
		return
	}
	old := h.Position
	defer func() { h.Position = old }()
	h.Position = w.chests[len(w.chests)-1].Position
	drop, token := w.nearbyDrop(h)
	slot := -1
	if h.Relics.Best[drop.Kind] == 0 {
		slot = slices.Index(h.Relics.Slots[:], 0)
		if slot < 0 {
			slot = 1
		}
	}
	if err := w.claim(h, p.Action{Choice: slot, Chest: drop.Room, OfferToken: token, RelicRevision: h.Relics.Revision}); err != nil {
		t.Fatal(err)
	}
}

func TestHeavyCurseBothRewards(t *testing.T) {
	for _, choice := range []int{1, 3} {
		checkHeavyDeal(t, choice)
	}
}
func checkHeavyDeal(t *testing.T, choice int) {
	t.Helper()
	for seed := int64(1); seed <= 50; seed++ {
		g, err := d.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		w := layoutWorld(t, seed, g.Layout)
		w.EnableCurse(true)
		room := w.Dungeon.Room(w.curse.Room)
		if room == nil {
			continue
		}
		danger, _ := room.InitialDanger()
		if danger.Band != d.High {
			continue
		}
		if err = w.AddPlayer(1, "Mira", p.Guardian); err != nil {
			t.Fatal(err)
		}
		hero := w.Players[1]
		hero.Position = room.Bounds.Center()
		w.Step(1.0 / 30)
		if room.State != d.RoomActive {
			t.Fatal("missing combat", seed)
		}
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(1.0 / 30)
		if !w.curse.Open || len(w.chests) != 1 || w.chests[0].Room != room.ID {
			t.Fatal(seed, "missing rewards")
		}
		hero.Position = w.chests[0].Position
		v := w.Snapshot().Players[0].Relics
		if v == nil || v.OfferToken == 0 {
			t.Fatal("missing chest offer")
		}
		token := w.dealFor(hero).Token
		if err = w.ApplyAction(1, p.Action{Kind: p.ActionClaim, Choice: 0, OfferToken: v.OfferToken, Chest: room.ID, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		hero.Position = w.curse.Position
		if w.dealFor(hero).Token != token || token == 0 {
			t.Fatal("claim changed deal")
		}
		hp := hero.Resources.MaxHP
		if err = w.ApplyAction(1, p.Action{Kind: p.ActionDeal, Choice: choice, OfferToken: token, Sequence: 2}); err != nil {
			t.Fatal(err)
		}
		if choice == 1 {
			hp -= p.CurseCost
		}
		if hero.deal.Chains != (choice == 3) || hero.Resources.MaxHP != hp || len(hero.Relics.History) != 1 {
			t.Fatal("wrong personal rewards")
		}
		t.Log(seed, room.ID)
		return
	}
	t.Fatal("no heavy curse")
}
