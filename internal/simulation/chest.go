package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

// Keep a clear disk around the whole chest, including both approaches.
func (w *World) safeChest(room *d.Room, pos p.Vec2) bool {
	const clearance = 1.85
	b := room.Bounds
	if pos.X < b.Min.X+clearance || pos.Y < b.Min.Y+clearance || pos.X > b.Max.X-clearance || pos.Y > b.Max.Y-clearance ||
		room.ID == w.curse.Room && pos.Distance(w.curse.Position) <= 2*config.InteractionRange ||
		!w.Dungeon.CanOccupy(pos, clearance) {
		return false
	}
	for _, h := range w.Players {
		if h.Position.Distance(pos) < 1.5 {
			return false
		}
	}
	for _, gate := range w.Dungeon.RoomDoors(room) {
		if pos.Distance(gate.Position) < 4 {
			return false
		}
	}
	for _, spawn := range room.Spawns {
		if pos.Distance(spawn.Position) < 1.75 {
			return false
		}
	}
	for _, wave := range room.Waves {
		for _, v := range wave.Points {
			if pos.Distance(v) < 1.5 {
				return false
			}
		}
	}
	return true
}
func (w *World) chestPosition(room *d.Room) p.Vec2 {
	c := room.Bounds.Center()
	// Prefer a spot clear of the party and the central floor medallion.
	for _, offset := range []p.Vec2{{Y: -2.8}, {X: 2.8}, {X: -2.8}, {Y: 2.8}} {
		v := c.Add(offset)
		if w.safeChest(room, v) {
			return v
		}
	}
	for radius := 0; radius <= int(room.Bounds.Max.Sub(c).Length()); radius++ {
		for x := -radius; x <= radius; x++ {
			for y := -radius; y <= radius; y++ {
				if x != -radius && x != radius && y != -radius && y != radius {
					continue
				}
				v := c.Add(p.Vec2{X: float32(x), Y: float32(y)})
				if w.safeChest(room, v) {
					return v
				}
			}
		}
	}
	// A tightly spaced wave grid and three heroes can rule out every
	// integer site. Only then try the intervening half-grid sites, using
	// the same clearance rules. Keep every previously valid choice and
	// the original last-resort center.
	for radius := 1; radius <= int(room.Bounds.Max.Sub(c).Length()*2); radius++ {
		for x := -radius; x <= radius; x++ {
			for y := -radius; y <= radius; y++ {
				if x != -radius && x != radius && y != -radius && y != radius || x%2 == 0 && y%2 == 0 {
					continue
				}
				v := c.Add(p.Vec2{X: float32(x) * .5, Y: float32(y) * .5})
				if w.safeChest(room, v) {
					return v
				}
			}
		}
	}
	return c
}

// chestOfferToken encodes index+1 in the low 8 bits, the authenticated
// connection sequence in the next 32 bits, and the per-hero offer epoch
// in the high 24 bits. Server player IDs are tagged with 1<<32, which must
// not spill into the epoch. Current expedition layouts have far fewer than
// 255 chests, and training starts a fresh chest list. Reject an exhausted
// index/epoch instead of silently reusing an old confirmation token.
func chestOfferToken(id p.EntityID, epoch uint64, index int) uint64 {
	if index < 0 || index >= 255 || epoch >= 1<<24 {
		return 0
	}
	return (epoch << 40) | (uint64(uint32(id)) << 8) | uint64(index+1)
}

func (w *World) nearbyDrop(hero *Player) (p.RelicDrop, uint64) {
	for i, c := range w.chests {
		if hero.Position.Distance(c.Position) > config.InteractionRange || w.Dungeon.FindRoom(hero.Position) != c.Room {
			continue
		}
		for _, drop := range hero.pending {
			if drop.Room == c.Room {
				if token := chestOfferToken(hero.ID, hero.chestEpoch, i); token != 0 {
					return drop, token
				}
			}
		}
	}
	return p.RelicDrop{}, 0
}

// Run and player identity come from the authenticated stream. Recompute the
// offer inside the simulation tick so a concurrent swap cannot be overwritten.
func (w *World) claim(hero *Player, a p.Action) error {
	r := &hero.Relics
	drop, token := w.nearbyDrop(hero)
	if hero.Offer.Token != 0 || token == 0 || token != a.OfferToken || drop.Room != a.Chest || r.Revision != a.RelicRevision || w.inCombat() {
		return fmt.Errorf("expired chest offer")
	}
	salvage := a.Choice == p.DismantleChestChoice
	if salvage {
		// Equal/weaker copies already have their own duplicate result; don't
		// allow a forged manual claim to mint shards for a maxed collection.
		if drop.Rank <= r.Best[drop.Kind] {
			return fmt.Errorf("expired chest offer")
		}
	} else if r.Best[drop.Kind] == 0 {
		if a.Choice < 0 || a.Choice >= len(r.Slots) || r.Slots[a.Choice] != 0 && slices.Contains(r.Slots[:], 0) {
			return fmt.Errorf("invalid relic slot")
		}
	} else if a.Choice != -1 {
		return fmt.Errorf("duplicate needs no slot")
	}
	i := slices.Index(hero.pending, drop)
	hero.pending = slices.Delete(hero.pending, i, i+1)
	if salvage {
		recordDismantle(r, drop)
	} else {
		receiveRelic(r, drop, a.Choice)
	}
	if !salvage {
		hero.stats.Relics++
	}
	r.LastTick = w.Tick
	// Only the successful, authenticated claim opens the shared prop.
	// A duplicate shard is also a claim; each other participant's pending
	// drop remains untouched. Snapshot() already copies this chest list.
	for i := range w.chests {
		if w.chests[i].Room == drop.Room {
			w.chests[i].Opened = true
			break
		}
	}
	return nil
}
