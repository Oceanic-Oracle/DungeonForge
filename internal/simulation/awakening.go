package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
)

func passiveResult(current p.Passive, id p.PassiveID) p.Passive {
	// Each accepted altar increases the slot's rank, not a particular
	// passive's rank. The first is I, every option at the next is II, etc.
	return p.Passive{ID: id, Level: min(3, max(1, current.Level+1))}
}

func (w *World) awakeningFor(h *Player) *p.Awakening {
	a := h.awakening
	var state *p.Awakening
	if a.Current.ID != "" {
		state = &a
		// Copy combat progress into the snapshot only. Rush is a timed
		// multiplier, not a consumable hit.
		switch a.Current.ID {
		case config.Rhythm:
			a.ChargeLimit = config.RhythmPeriod
			if w.passiveActive(h) {
				a.Charges = uint8(h.passive.hits)
			}
		case config.Counter, config.Blessing:
			a.ChargeLimit = 1
			if w.passiveActive(h) && h.passive.until > w.Time {
				a.Charges = 1
			}
		}
	}
	catalog := config.Passives[h.Class]
	if len(catalog) < 3 || h.Dead || h.Offer.Token != 0 || w.Defeat || w.Victory || w.incapacitated(h) {
		return state
	}
	room := w.Dungeon.Room(h.RoomID)
	if room == nil || room.Role != d.RoleAltar || !w.Dungeon.CampaignBossReady(room) || slices.Contains(a.Used[:], room.ID) ||
		h.Position.Distance(room.Bounds.Center()) > config.AltarRadius ||
		w.Dungeon.FindRoom(h.Position) != room.ID || w.inCombat() {
		return state
	}
	rev := slices.Index(a.Used[:], p.RoomID(""))
	if t := w.practice; t != nil {
		if t.altarUsed || t.allies[h.ID] {
			return state
		}
		rev = t.altarRevision
	}
	if rev < 0 {
		return state
	}
	pool := make([]p.PassiveID, 0, len(catalog))
	for _, id := range catalog {
		if id != "" && id != a.Current.ID && !slices.Contains(pool, id) {
			pool = append(pool, id)
		}
	}
	// Name survives reconnect, unlike the transport's player ID.
	hash := fnv.New64a()
	fmt.Fprintf(hash, "%q/%s/%s/%d", h.Name, h.Class, room.ID, rev)
	rng := rand.New(rand.NewPCG(uint64(w.seed), hash.Sum64()))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	if a.Current.ID != "" && (w.practice == nil || a.Current.Level < 3) {
		pool = append([]p.PassiveID{a.Current.ID}, pool...)
	}
	if len(pool) < 3 {
		return state
	}
	a.Offer = p.AwakeningChoice{Hero: h.ID, Class: h.Class, Room: room.ID, Revision: rev}
	for i := range a.Options {
		a.Options[i] = passiveResult(a.Current, pool[i])
	}
	return &a
}

// The network checks RunID before dispatch to this world's authenticated hero.
func (w *World) awaken(h *Player, c p.AwakeningChoice) error {
	a := w.awakeningFor(h)
	if a != nil && a.Offer.Room != "" {
		for _, option := range a.Options {
			expected := a.Offer
			expected.ID = option.ID
			if c == expected {
				h.passive = passiveCombat{}
				h.awakening.Current = option
				if t := w.practice; t != nil {
					t.altarUsed = true
				} else {
					h.awakening.Used[c.Revision] = c.Room
				}
				return nil
			}
		}
	}
	return fmt.Errorf("expired altar offer")
}
