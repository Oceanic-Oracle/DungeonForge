package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

// Retain the old preferred / integer candidate order exactly. A fractional
// site is useful only when no previous candidate passes safeChest at all.
func priorChestSite(w *World, r *d.Room) (p.Vec2, bool) {
	c := r.Bounds.Center()
	for _, off := range []p.Vec2{{Y: -2.8}, {X: 2.8}, {X: -2.8}, {Y: 2.8}} {
		v := c.Add(off)
		if w.safeChest(r, v) {
			return v, true
		}
	}
	for radius := 0; radius <= int(r.Bounds.Max.Sub(c).Length()); radius++ {
		for x := -radius; x <= radius; x++ {
			for y := -radius; y <= radius; y++ {
				if x != -radius && x != radius && y != -radius && y != radius {
					continue
				}
				v := c.Add(p.Vec2{X: float32(x), Y: float32(y)})
				if w.safeChest(r, v) {
					return v, true
				}
			}
		}
	}
	return c, false
}

func TestChestFractionalSiteAfterAllPriorCandidatesBlocked(t *testing.T) {
	// Generated 16m horde rooms with only ten unoccupied safe integer sites,
	// all covered by three non-overlapping legal hero bodies. These are final
	// encounter placement fixtures, not a claim of winning combat.
	cases := []struct {
		seed   int64
		room   p.RoomID
		heroes [3]p.Vec2
		want   p.Vec2
	}{
		{303, "m06", [3]p.Vec2{{X: -190.04985, Y: -50.05019}, {X: -190.44987, Y: -48.950207}, {X: -179.64922, Y: -60.350033}}, p.Vec2{X: -190.5, Y: -58.5}},
		{790, "m09", [3]p.Vec2{{X: 153.95015, Y: 130.95004}, {X: 153.55013, Y: 132.05011}, {X: 164.35078, Y: 120.64997}}, p.Vec2{X: 153.5, Y: 122.5}},
	}
	for _, q := range cases {
		t.Run(fmt.Sprint(q.seed, "/", q.room), func(t *testing.T) {
			g, e := d.GenerateMaze(q.seed)
			if e != nil {
				t.Fatal(e)
			}
			w, e := NewWorldWithLayout(q.seed, g.Layout)
			if e != nil {
				t.Fatal(e)
			}
			w.EnableCurse(true)
			r := w.Dungeon.Room(q.room)
			w.Dungeon.SetRoomDoors(r, true)
			for i := 0; i <= len(q.heroes); i++ {
				if i < len(q.heroes) {
					v, ok := priorChestSite(w, r)
					if !ok || w.chestPosition(r) != v {
						t.Fatal("old valid selection changed", i, v, ok, w.chestPosition(r))
					}
					if e := w.AddPlayer(p.EntityID(i+1), fmt.Sprintf("Atlas%d", i), []p.ClassID{p.Guardian, p.Ranger, p.Cleric}[i]); e != nil {
						t.Fatal(e)
					}
					at := q.heroes[i]
					if !w.Dungeon.CanOccupy(at, config.PlayerRadius) || w.Dungeon.FindRoom(at) != r.ID || !w.clearOfDoors(at, r) {
						t.Fatal("illegal fixture player", at)
					}
					for _, other := range q.heroes[:i] {
						if at.Distance(other) < 2*config.PlayerRadius {
							t.Fatal("overlapping fixture players", at, other)
						}
					}
					h := w.Players[p.EntityID(i+1)]
					h.Position, h.RoomID = at, r.ID
				}
			}
			if v, ok := priorChestSite(w, r); ok || v != r.Bounds.Center() || w.safeChest(r, v) {
				t.Fatal("fixture did not exhaust old candidates", v, ok)
			}
			v := w.chestPosition(r)
			if v != q.want || !w.safeChest(r, v) || !w.Dungeon.CanOccupy(v.Add(p.Vec2{Y: 1.28}), config.PlayerRadius) {
				t.Fatal("missing accessible safe half-grid site", v, q.want)
			}
			if w.chestPosition(r) != v {
				t.Fatal("not deterministic")
			}
			// Exercise the real reward transition and the three ordinary
			// player claims against the actual snapshot, not just placement.
			r.Visited, r.State = true, d.RoomCleared
			w.participants = make(map[*Player]bool, len(w.Players))
			for _, h := range w.Players {
				w.participants[h] = true
			}
			w.rewardCombat(r)
			ss := w.Snapshot()
			if len(ss.Chests) != 1 || ss.Chests[0].Room != r.ID || ss.Chests[0].Position != q.want || ss.Chests[0].Opened {
				t.Fatal("wrong spawned chest", ss.Chests)
			}
			for i, off := range []p.Vec2{{Y: 1.28}, {X: 1.28}, {X: -1.28}} {
				h := w.Players[p.EntityID(i+1)]
				approach := q.want.Add(off)
				if !w.Dungeon.CanOccupy(approach, config.PlayerRadius) || w.Dungeon.FindRoom(approach) != r.ID {
					t.Fatal("invalid claimant approach", h.ID, approach)
				}
				h.Position = approach // pose fixture; input below is the normal live action
				var offer *p.Relics
				for _, player := range w.Snapshot().Players {
					if player.ID == h.ID {
						offer = player.Relics
					}
				}
				if offer == nil || offer.OfferToken == 0 || offer.Nearby.Room != r.ID {
					t.Fatal("player did not receive a live nearby offer", h.ID, offer)
				}
				if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionClaim, Sequence: h.LastActionSequence + 1, Chest: r.ID, OfferToken: offer.OfferToken, RelicRevision: offer.Revision, Choice: 0}); err != nil {
					t.Fatal("ordinary claim rejected", h.ID, err)
				}
				if len(h.Relics.History) != 1 || h.Relics.History[0].Room != r.ID || h.Relics.Revision != 1 || !w.Snapshot().Chests[0].Opened {
					t.Fatal("missing reward receipt or shared open lid", h.ID)
				}
			}
		})
	}
}

func TestChestRetainsCenterWhenNoSafeCandidateExists(t *testing.T) {
	// Deliberately too small to contain the 1.85m safe disk, so neither the
	// previous nor the intervening half-grid sites can pass even the bounds.
	r := &d.Room{ID: "tiny", Bounds: d.Rect{Min: p.Vec2{X: 1, Y: 1}, Max: p.Vec2{X: 3, Y: 3}}}
	w := &World{}
	if got := w.chestPosition(r); got != r.Bounds.Center() {
		t.Fatal(got)
	}
}
