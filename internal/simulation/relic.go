package simulation

import (
	"crypto/sha256"
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

func basicDamage(e *Enemy, base, feather, fang, tip float32) float32 {
	if e.HP == e.MaxHP {
		feather += tip
	}
	if e.HP*100 <= e.MaxHP*config.FangHealthPercent {
		feather += fang
	}
	return base * (1 + feather)
}

func rollRelic(seed int64, id p.RoomID, prior int) p.RelicDrop {
	return rollRelicTypes(seed, id, prior, p.RelicCount-1)
}

func rollRelicTypes(seed int64, id p.RoomID, prior int, count p.Relic) p.RelicDrop {
	h := sha256.Sum256([]byte(fmt.Sprintf("relic/%d/%s", seed, id)))
	kind := 1 + p.Relic(h[0])%count
	rank := uint8(1)
	if prior < config.RelicGoldLimit {
		rank = 3
	} else if prior < config.RelicSilverLimit {
		rank = 2
	}
	return p.RelicDrop{Room: id, Kind: kind, Rank: rank}
}

func receiveRelic(r *p.Relics, drop p.RelicDrop, slot int) {
	kind, rank := drop.Kind, drop.Rank
	drop.Previous = r.Best[kind]
	if rank <= drop.Previous && !r.Complete() {
		r.Shards++
		drop.ShardDelta = 1
	}
	if drop.Previous == 0 {
		if slot >= 0 {
			r.Slots[slot] = kind
			drop.Equipped = true
		}
	}
	r.Best[kind] = max(rank, drop.Previous)
	r.History = append(r.History, drop)
	r.Revision++
}

func improveRelic(r *p.Relics, k p.Relic, cost int) bool {
	if k < p.Feather || k >= p.RelicCount || r.Best[k] == 0 || r.Best[k] >= 3 || cost <= 0 || r.Shards < cost {
		return false
	}
	old := r.Best[k]
	r.Shards -= cost
	r.Best[k]++
	r.History = append(r.History, p.RelicDrop{Kind: k, Previous: old, Rank: old + 1, ShardDelta: -cost})
	r.Revision++
	return true
}

// Called once at the active-to-cleared transition, after all waves.
func (w *World) rewardCombat(room *d.Room) {
	if t := w.practice; t != nil && room.ID == "chest" {
		w.chests = append(w.chests, p.Chest{Room: room.ID, Position: w.chestPosition(room)})
		for hero := range w.participants {
			hero.pending = append(hero.pending, p.RelicDrop{Room: room.ID, Kind: t.Drop, Rank: t.Rank})
		}
	}
	if w.Dungeon.IsMaze() && room.Role == d.RoleCombat {
		if z, err := room.InitialDanger(); err == nil && z.Band == d.High {
			drop := rollRelic(w.seed, room.ID, w.combatClears)
			w.chests = append(w.chests, p.Chest{Room: room.ID, Position: w.chestPosition(room)})
			for hero := range w.participants {
				hero.pending = append(hero.pending, drop)
			}
		}
		w.combatClears++
	}
	for hero := range w.participants {
		hero.passive = passiveCombat{}
		hero.sealUsed = false
		hero.spursUntil = 0
	}
	w.participants = nil
}

func (w *World) equip(hero *Player, a p.Action) error {
	r := &hero.Relics
	if w.inCombat() || a.RelicRevision != r.Revision || a.Choice < 0 || a.Choice >= len(r.Slots) || a.Relic >= p.RelicCount || r.Best[a.Relic] == 0 || slices.Contains(r.Slots[:], a.Relic) {
		return fmt.Errorf("invalid relic swap")
	}
	r.Slots[a.Choice] = a.Relic
	r.Revision++
	return nil
}

func (hero *Player) bonus(kind p.Relic) float32 {
	return config.RelicBonus(&hero.Relics, kind)
}
