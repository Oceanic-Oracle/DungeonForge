package simulation

import (
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Drive the same reliable actions used by the campaign client. Reject stale or
// invalid destructive operations atomically and allow the same type to be found again.
func TestDismantle47eInventoryAndChest(t *testing.T) {
	w := newPracticeTest(t, p.Guardian)
	h := w.Players[1]
	r := &h.Relics
	r.Best[p.Feather], r.Best[p.Cloak], r.Best[p.HunterTip] = 1, 2, 1
	r.Slots = [3]p.Relic{p.Feather, p.Cloak}
	actions := func(k p.Relic) p.Action {
		return p.Action{Kind: p.ActionDismantleRelic, Relic: k, RelicRevision: r.Revision}
	}
	reject := func(a p.Action) {
		t.Helper()
		old := *r
		old.History = slices.Clone(r.History)
		w.send(a, false)
		if !reflect.DeepEqual(old, *r) {
			t.Fatalf("rejected action mutated inventory: %v", a)
		}
	}
	for _, k := range []p.Relic{0, p.RelicCount, p.RelicCount + 1, 255, p.WindSpurs} {
		reject(actions(k))
	}
	valid := actions(p.Cloak)
	h.Dead = true
	reject(valid)
	h.Dead = false
	h.StunnedUntil = w.Time + 2
	reject(valid)
	h.StunnedUntil = 0
	h.Offer.Token = 12
	reject(valid)
	h.Offer.Token = 0
	w.enter("warrior")
	reject(valid)
	w.send(p.Action{Command: "center"}, true)
	h = w.Players[1]
	r = &h.Relics
	if h.bonus(p.Cloak) == 0 {
		t.Fatal("missing initial bonus")
	}
	w.send(actions(p.Cloak), true)
	if r.Slots != ([3]p.Relic{p.Feather}) || r.Best[p.Cloak] != 0 || r.Shards != 1 || h.bonus(p.Cloak) != 0 || !r.History[0].Dismantled || r.History[0].Rank != 2 {
		t.Fatal("equipped dismantle", *r)
	}
	reject(valid)
	reject(actions(p.Cloak))
	w.send(actions(p.HunterTip), true)
	if r.Slots != ([3]p.Relic{p.Feather}) || r.Best[p.HunterTip] != 0 || r.Shards != 2 {
		t.Fatal("reserve dismantle", *r)
	}
	// Genuine training encounter produces an authenticated chest entitlement.
	spawn := func(k p.Relic, rank uint8) p.Action {
		t.Helper()
		w.send(p.Action{Command: "drop", Relic: k, Choice: int(rank)}, true)
		gate := w.Dungeon.Opening(w.Dungeon.Neighbors("chest")[0])
		h.Position = gate.Position.Add(gate.Inward.Mul(2))
		w.Step(config.FixedDelta)
		for i := 0; i < 400 && len(w.Snapshot().Chests) == 0; i++ {
			for _, e := range w.Enemies {
				e.Dead = true
			}
			w.Step(config.FixedDelta)
		}
		s := w.Snapshot()
		if len(s.Chests) != 1 || s.Chests[0].Opened {
			t.Fatal("fresh chest", s.Chests)
		}
		h.Position = s.Chests[0].Position
		v := w.Snapshot().Players[0].Relics
		if v == nil || v.Nearby.Kind != k || v.Nearby.Rank != rank || v.OfferToken == 0 {
			t.Fatal("missing find", v)
		}
		return p.Action{Kind: p.ActionClaim, Choice: p.DismantleChestChoice, Chest: v.Nearby.Room, OfferToken: v.OfferToken, RelicRevision: v.Revision}
	}
	claim := spawn(p.Feather, 3)
	bad := claim
	bad.OfferToken++
	reject(bad)
	w.send(claim, true)
	reject(claim)
	if r.Shards != 3 || r.Best[p.Feather] != 1 || r.Slots[0] != p.Feather || !w.Snapshot().Chests[0].Opened || r.History[2].Room != "chest" || !r.History[2].Dismantled {
		t.Fatal("lost owned lower-rank copy or minted twice", *r)
	}
	w.send(p.Action{Kind: p.ActionImproveRelic, Relic: p.Feather, RelicRevision: r.Revision}, true)
	if r.Shards != 0 || r.Best[p.Feather] != 2 {
		t.Fatal("upgrade from salvaged shards", *r)
	}
	w.send(p.Action{Command: "center"}, true)
	h = w.Players[1]
	r = &h.Relics
	take := spawn(p.Cloak, 1)
	take.Choice = 1
	w.send(take, true)
	if r.Best[p.Cloak] != 1 || r.Slots[1] != p.Cloak || r.Shards != 0 {
		t.Fatal("reacquisition", *r)
	}
	// With all owned ranks at III, an old drop awards no shard. Neither
	// changing the choice nor replaying it can bypass the completion rule.
	w.send(p.Action{Command: "center"}, true)
	h = w.Players[1]
	r = &h.Relics
	for k := p.Feather; k < p.RelicCount; k++ {
		r.Best[k] = 3
	}
	done := spawn(p.Cloak, 1)
	reject(done)
	done.Choice = -1
	w.send(done, true)
	if !r.Complete() || r.Shards != 0 || !w.Snapshot().Chests[0].Opened {
		t.Fatal("complete collection duplicate changed balance", *r)
	}

}
