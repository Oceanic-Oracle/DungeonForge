package simulation

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestChestOfferTokenFields(t *testing.T) {
	// Actual network IDs have a common high-word tag. Verify the whole
	// supported bit-field boundary, not just small simulation player IDs.
	ids := []p.EntityID{1<<32 + 1, 1<<32 + 2, 1<<32 + 3, 1<<32 + 0xffffffff}
	epochs := []uint64{0, 1, 2, 3, 1 << 16, 1<<24 - 1}
	indices := []int{0, 1, 2, 127, 254}
	seen := map[uint64]bool{}
	for _, id := range ids {
		for _, epoch := range epochs {
			for _, i := range indices {
				token := chestOfferToken(id, epoch, i)
				if token == 0 || seen[token] || token>>40 != epoch || uint32(token>>8) != uint32(id) || token&255 != uint64(i+1) {
					t.Fatalf("overlapping fields: id=%x epoch=%d chest=%d token=%x", id, epoch, i, token)
				}
				seen[token] = true
			}
		}
	}
	for _, i := range []int{-1, 255, 256} {
		if chestOfferToken(ids[0], 0, i) != 0 {
			t.Fatal("out-of-range chest indexed")
		}
	}
	if chestOfferToken(ids[0], 1<<24, 0) != 0 {
		t.Fatal("exhausted epoch reused token")
	}
}

func TestChestOfferExpiresOnReturnWithNetworkPlayerIDs(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	idA, idB, idC := p.EntityID(1<<32+1), p.EntityID(1<<32+2), p.EntityID(1<<32+3)
	if err = w.AddPlayer(idA, "Mira", p.Ranger); err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(idB, "Ally", p.Guardian); err != nil {
		t.Fatal(err)
	}
	a, b := w.Players[idA], w.Players[idB]
	r := w.Dungeon.Room("m01")
	z, err := r.InitialDanger()
	if err != nil || z.Band != d.High {
		t.Fatal("fixture not a genuine heavy room", z, err)
	}
	// The normal heavy-room reward transition, before either owner claims it.
	a.Position, a.RoomID = r.Bounds.Center(), r.ID
	r.Visited = true
	r.State = d.RoomCleared
	w.participants = map[*Player]bool{a: true, b: true}
	w.rewardCombat(r)
	if len(w.chests) != 1 || len(a.pending) != 1 || len(b.pending) != 1 {
		t.Fatal("missing separate entitlements")
	}
	chest := w.chests[0]
	a.Position, a.RoomID = chest.Position, r.ID
	b.Position, b.RoomID = chest.Position, r.ID
	w.Step(c.FixedDelta)
	snapshot := func(id p.EntityID) *p.Relics {
		t.Helper()
		for _, s := range w.Snapshot().Players {
			if s.ID == id {
				return s.Relics
			}
		}
		t.Fatal("missing player snapshot", id)
		return nil
	}
	firstA, firstB := snapshot(idA), snapshot(idB)
	if firstA == nil || firstB == nil || firstA.OfferToken == 0 || firstB.OfferToken == 0 || firstA.OfferToken == firstB.OfferToken {
		t.Fatal("missing distinct personal offers")
	}
	// Walk outside the interaction ring and back repeatedly with real inputs.
	var dir p.Vec2
	for _, v := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		end := chest.Position.Add(v.Mul(c.InteractionRange + 1.6))
		if w.Dungeon.FindRoom(end) == r.ID && w.Dungeon.CanOccupy(end, c.PlayerRadius) && w.Dungeon.LineClear(chest.Position, end) {
			dir = v
			break
		}
	}
	if dir == (p.Vec2{}) {
		t.Fatal("no clear walk out")
	}
	send := func(h *Player, offer *p.Relics, choice int, valid bool) {
		t.Helper()
		x := p.Action{Kind: p.ActionClaim, Chest: offer.Nearby.Room, OfferToken: offer.OfferToken, RelicRevision: offer.Revision, Choice: choice, Sequence: h.LastActionSequence + 1}
		if err := w.ApplyAction(h.ID, x); (err == nil) != valid {
			t.Fatalf("claim validity %v: token=%x, owner=%x, error=%v", valid, offer.OfferToken, h.ID, err)
		}
	}
	noChange := func(h *Player) {
		t.Helper()
		if len(h.pending) != 1 || h.Relics.Shards != 0 || h.Relics.Revision != 0 || len(h.Relics.History) != 0 {
			t.Fatal("rejected preview changed inventory", h.Name, h.Relics, h.pending)
		}
	}
	offers := []*p.Relics{firstA}
	for epoch := uint64(1); epoch <= 3; epoch++ {
		for i := 0; i < 60 && a.Position.Distance(chest.Position) <= c.InteractionRange+.65; i++ {
			footInput(t, w, a, dir, dir)
			w.Step(c.FixedDelta)
		}
		if snapshot(idA).OfferToken != 0 || a.chestEpoch != epoch {
			t.Fatal("did not truly leave", a.Position, a.chestEpoch)
		}
		for i := 0; i < 60 && a.Position.Distance(chest.Position) > c.InteractionRange-.25; i++ {
			footInput(t, w, a, dir.Mul(-1), dir)
			w.Step(c.FixedDelta)
		}
		fresh := snapshot(idA)
		if fresh == nil || fresh.OfferToken == 0 {
			t.Fatal("did not return")
		}
		t.Logf("network id=%x epoch=%d stale=%x fresh=%x revision=%d", idA, epoch, offers[len(offers)-1].OfferToken, fresh.OfferToken, fresh.Revision)
		for _, old := range offers {
			if old.OfferToken == fresh.OfferToken {
				t.Errorf("epoch reused previous token")
			}
			// Fresh monotonically increasing Sequence with obsolete preview.
			send(a, old, p.DismantleChestChoice, false)
			noChange(a)
		}
		if w.chests[0].Opened {
			t.Fatal("rejected preview opened chest")
		}
		offers = append(offers, fresh)
	}
	freshA := offers[len(offers)-1]
	// The other authenticated owner cannot spend A's token (or vice versa).
	send(b, freshA, p.DismantleChestChoice, false)
	noChange(b)
	send(a, firstB, p.DismantleChestChoice, false)
	noChange(a)
	// Same world / personal inventory but a fresh server connection identity.
	w.RemovePlayer(idB)
	if err = w.AddPlayer(idC, "Ally", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if w.Players[idC] != b {
		t.Fatal("reconnect replaced inventory")
	}
	w.Step(c.FixedDelta)
	freshB := snapshot(idC)
	if freshB == nil || freshB.OfferToken == 0 || freshB.OfferToken == firstB.OfferToken || freshB.OfferToken == freshA.OfferToken {
		t.Fatal("reconnect retained obsolete or another owner's token")
	}
	send(b, firstB, p.DismantleChestChoice, false)
	noChange(b)
	send(b, freshA, p.DismantleChestChoice, false)
	noChange(b)
	if w.chests[0].Opened {
		t.Fatal("rejected claims changed physical chest")
	}
	// A new valid confirmation can salvage A's find. B's separate copy still
	// exists and may be equipped. Shared opened property is unrelated to ownership.
	send(a, freshA, p.DismantleChestChoice, true)
	if len(a.pending) != 0 || a.Relics.Shards != 1 || a.Relics.Revision != 1 || !w.chests[0].Opened {
		t.Fatal("fresh salvage failed", a.Relics)
	}
	noChange(b)
	send(b, freshB, 0, true)
	if len(b.pending) != 0 || b.Relics.Shards != 0 || b.Relics.Revision != 1 || b.Relics.Best[freshB.Nearby.Kind] != freshB.Nearby.Rank || b.Relics.Slots[0] != freshB.Nearby.Kind {
		t.Fatal("fresh partner claim failed", b.Relics)
	}
	send(a, freshA, p.DismantleChestChoice, false)
	send(b, freshB, 0, false)
	if a.Relics.Shards != 1 || a.Relics.Revision != 1 || b.Relics.Revision != 1 {
		t.Fatal("duplicate apply mutated inventory")
	}
}
