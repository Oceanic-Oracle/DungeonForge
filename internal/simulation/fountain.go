package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"
)

func (w *World) discoverFountain(room *dungeon.Room) {
	for i, f := range w.Dungeon.Fountains {
		if w.Dungeon.FindRoom(f.Position) != room.ID {
			continue
		}
		w.Dungeon.Fountains[i].Active = true
		// Reserve distinct, walkable points in interaction range.
		points := []protocol.Vec2{}
		for _, offset := range []protocol.Vec2{{Y: 2}, {X: 2}, {X: -2}, {Y: -2}, {X: 1.5, Y: 1.5}, {X: -1.5, Y: 1.5}, {X: 1.5, Y: -1.5}, {X: -1.5, Y: -1.5}} {
			pos := f.Position.Add(offset)
			if w.Dungeon.FindRoom(pos) == room.ID && w.Dungeon.CanOccupy(pos, config.PlayerRadius) {
				points = append(points, pos)
			}
		}
		if len(points) == 0 {
			continue
		}
		w.Checkpoint = points[0]
		revive := func(p *Player) {
			if !p.Dead {
				return
			}
			p.Dead = false
			p.Resources.HP = p.Resources.MaxHP * .3
			p.Position = points[0]
			for _, candidate := range points {
				free := true
				for _, ally := range w.Players {
					if ally != p && !ally.Dead && ally.Position.Distance(candidate) < 2*config.PlayerRadius {
						free = false
						break
					}
				}
				if free {
					p.Position = candidate
					break
				}
			}
			points = append(points[1:], points[0])
			p.RoomID = room.ID
			p.Input.Move = protocol.Vec2{}
			p.Velocity = protocol.Vec2{}
			p.SlowUntil, p.RootedUntil, p.StunnedUntil = 0, 0, 0
			w.emit(protocol.Event{Kind: protocol.EventRespawn, PlayerID: p.ID, Text: p.Name + " revived at the fountain"})
		}
		for _, p := range w.sortedPlayers() {
			revive(p)
		}
		for _, p := range w.saved {
			revive(p)
		}
		return
	}
}

func (p *Player) equipped(skill protocol.SkillID) bool {
	for _, id := range p.Skills {
		if id == skill {
			return true
		}
	}
	return false
}

func (w *World) rollOffer(p *Player, fountain string) protocol.Offer {
	hash := fnv.New64a()
	fmt.Fprintf(hash, "%d/%q/%q/%q", w.seed, p.Name, p.Class, fountain)
	offer := protocol.Offer{Token: hash.Sum64() | 1, Fountain: fountain}
	rng := rand.New(rand.NewSource(int64(offer.Token)))
	type option struct {
		reward protocol.Reward
		weight int
	}
	var pool []option
	for _, stat := range []string{"health", "resource"} {
		pool = append(pool, option{protocol.Reward{Stat: stat}, config.RewardWeights[stat]})
	}
	abilities := config.Classes[p.Class].Abilities
	var ids []protocol.SkillID
	for id := range abilities {
		if !p.equipped(id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		pool = append(pool, option{protocol.Reward{Skill: id}, config.RewardWeights[abilities[id].Rarity]})
	}
	// Keep upgrades together at the end so drawing one removes the category.
	regular := len(pool)
	for _, rarity := range config.DashRarities {
		u := protocol.Upgrade{Ability: protocol.Dash, Rarity: rarity}
		if !p.Upgrades[u] {
			pool = append(pool, option{protocol.Reward{Upgrade: u}, config.DashWeights[rarity]})
		}
	}
	for i := range offer.Choices {
		total := 0
		for _, o := range pool {
			total += o.weight
		}
		n := rng.Intn(total)
		for j, o := range pool {
			n -= o.weight
			if n < 0 {
				offer.Choices[i] = o.reward
				if j >= regular {
					pool = pool[:regular]
				} else {
					pool = append(pool[:j], pool[j+1:]...)
					regular--
				}
				break
			}
		}
	}
	return offer
}

func (w *World) inCombat() bool {
	for _, room := range w.Dungeon.Rooms {
		if room.State == dungeon.RoomActive {
			return true
		}
	}
	return false
}

func (w *World) waitingForReward() bool {
	if w.Victory || w.Defeat {
		return false
	}
	for _, p := range w.Players {
		if !p.Dead && p.Offer.Token != 0 {
			return !w.inCombat()
		}
	}
	return false
}

func (w *World) ActivateFountain(id protocol.EntityID) error {
	p := w.Players[id]
	if p == nil || p.Dead || w.Defeat || w.Victory || w.inCombat() || p.StunnedUntil > w.Time {
		return fmt.Errorf("cannot use fountain")
	}
	if p.Offer.Token != 0 {
		return nil
	}
	for _, f := range w.Dungeon.Fountains {
		if p.Position.Distance(f.Position) > config.InteractionRange {
			continue
		}
		if p.Used[f.ID] {
			return fmt.Errorf("this player has already used the fountain")
		}
		p.Offer = w.rollOffer(p, f.ID)
		return nil
	}
	return fmt.Errorf("move closer to the fountain")
}

func validSlot(s protocol.AbilitySlot) bool {
	return s == protocol.SlotQ || s == protocol.SlotE || s == protocol.SlotR
}

func (w *World) ChooseUpgrade(id protocol.EntityID, action protocol.Action) error {
	p := w.Players[id]
	if p == nil || p.Dead || p.StunnedUntil > w.Time || w.Defeat || w.Victory || w.inCombat() || action.OfferToken == 0 || action.OfferToken != p.Offer.Token || p.Used[p.Offer.Fountain] || action.Choice < 1 || action.Choice > 3 {
		return fmt.Errorf("invalid fountain choice")
	}
	reward := p.Offer.Choices[action.Choice-1]
	r := &p.Resources
	old := r.MaxHP
	if reward.Skill != "" {
		if _, ok := config.Classes[p.Class].Abilities[reward.Skill]; !ok || !validSlot(action.Slot) || p.equipped(reward.Skill) {
			return fmt.Errorf("invalid skill assignment")
		}
		p.Skills[action.Slot] = reward.Skill
	} else {
		if action.Slot != "" {
			return fmt.Errorf("invalid fountain choice")
		}
		switch reward.Stat {
		case "":
			u := reward.Upgrade
			if u.Ability != protocol.Dash || config.DashWeights[u.Rarity] == 0 || p.Upgrades[u] {
				return fmt.Errorf("invalid dash upgrade")
			}
			p.Upgrades[u] = true
		case "health":
			r.MaxHP += 25
		case "resource":
			if p.Class == protocol.Cleric {
				r.MaxOrdinary++
			} else {
				r.MaxMana += 20
			}
		default:
			return fmt.Errorf("invalid fountain choice")
		}
	}
	r.HP = min(r.MaxHP, r.HP+old*.5+(r.MaxHP-old))
	r.Mana, r.Ordinary, r.Heavy = r.MaxMana, r.MaxOrdinary, r.MaxHeavy
	p.Level++
	p.RewardHistory = append(p.RewardHistory, reward)
	p.Used[p.Offer.Fountain] = true
	p.Offer = protocol.Offer{}
	w.emit(protocol.Event{Kind: protocol.EventFountain, PlayerID: id, Text: p.Name + " gained a level"})
	return nil
}
