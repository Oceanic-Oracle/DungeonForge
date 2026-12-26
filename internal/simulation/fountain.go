package simulation

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"slices"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func (w *World) discoverFountain(room *dungeon.Room) {
	defer w.syncRewardLocks()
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
			if !p.Dead || w.hasZombie(p) {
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
			p.resetConditions()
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
	return w.rollWithActive(p, fountain, config.BasicWeights)
}

func (w *World) personalOffer(p *Player, fountain string) protocol.Offer {
	hash := fnv.New64a()
	fmt.Fprintf(hash, "%d/%q/%q/%q", w.seed, p.Name, p.Class, fountain)
	return protocol.Offer{Token: hash.Sum64() | 1, Fountain: fountain}
}

func (w *World) rollWithActive(p *Player, fountain string, activeWeights map[string]int) protocol.Offer {
	offer := w.personalOffer(p, fountain)
	rng := rand.New(rand.NewSource(int64(offer.Token)))
	type option struct {
		reward    protocol.Reward
		weight    int
		targets   []protocol.SkillID // eligible active upgrades of one rarity
		newSkills []protocol.SkillID // eligible new bindings of one rarity
	}
	var pool []option
	occupied := 0
	for _, id := range p.Skills {
		if id != "" {
			occupied++
		}
	}
	weights := config.FountainWeights[occupied]
	// Keep the original RNG ranges at 0–1 slots. At 2–3 slots a common
	// denominator preserves both 65/85 and 75/50 without rounding.
	scale := 1
	if occupied >= 2 {
		scale = 34
	}
	for _, stat := range []string{"health", "resource"} {
		pool = append(pool, option{reward: protocol.Reward{Stat: stat}, weight: scale * config.RewardWeights[stat]})
	}
	abilities := config.Classes[p.Class].Abilities
	// One weighted entry per nonempty rarity, not per member of a rarity.
	// Use a stable class-catalog order for reproducible draws across peers.
	for _, rarity := range config.UpgradeRarities {
		var group []protocol.SkillID
		for _, id := range config.UpgradeableSkills[p.Class] {
			if abilities[id].Rarity == rarity && !p.equipped(id) {
				group = append(group, id)
			}
		}
		if len(group) != 0 && config.RewardWeights[rarity] > 0 {
			weight := scale * config.RewardWeights[rarity] * weights.NewSkills / 85
			pool = append(pool, option{weight: weight, newSkills: group})
		}
	}
	for _, ability := range []protocol.SkillID{protocol.Dash, protocol.BasicAttack} {
		for _, rarity := range config.UpgradeRarities {
			u := protocol.Upgrade{Ability: ability, Rarity: rarity}
			if weight := config.UpgradeWeights[ability][rarity]; weight > 0 && !p.Upgrades[u] {
				pool = append(pool, option{reward: protocol.Reward{Upgrade: u}, weight: scale * weight})
			}
		}
	}
	// Active skill upgrades also enter by rarity, but may be selected only once per offer.
	if skills := config.UpgradeableSkills[p.Class]; len(skills) > 0 {
		for _, rarity := range config.UpgradeRarities {
			var targets []protocol.SkillID
			for _, id := range skills {
				if p.equipped(id) && !p.Upgrades[protocol.Upgrade{Ability: id, Rarity: rarity}] {
					targets = append(targets, id)
				}
			}
			if len(targets) > 0 && activeWeights[rarity] > 0 {
				weight := scale * activeWeights[rarity] * weights.ActiveUpgrades / 50
				pool = append(pool, option{reward: protocol.Reward{Upgrade: protocol.Upgrade{Rarity: rarity}}, weight: weight, targets: targets})
			}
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
				if len(o.newSkills) > 0 {
					k := rng.Intn(len(o.newSkills))
					offer.Choices[i].Skill = o.newSkills[k]
					// Another card may roll the same rarity, but not the same skill.
					pool[j].newSkills = slices.Delete(o.newSkills, k, k+1)
					if len(pool[j].newSkills) == 0 {
						pool = slices.Delete(pool, j, j+1)
					}
				} else if len(o.targets) > 0 {
					offer.Choices[i].Upgrade.Ability = o.targets[rng.Intn(len(o.targets))]
					pool = slices.DeleteFunc(pool, func(other option) bool { return len(other.targets) > 0 })
				} else if ability := o.reward.Upgrade.Ability; ability != "" {
					pool = slices.DeleteFunc(pool, func(other option) bool { return other.reward.Upgrade.Ability == ability })
				} else {
					pool = slices.Delete(pool, j, j+1)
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

func (w *World) syncRewardLocks() {
	w.Dungeon.SetCampaignBossLocks()
	w.enforceCampaignBossThresholds()
	waiting := w.waitingForReward()
	w.Dungeon.SetRewardLocks(waiting)
	if waiting {
		for _, p := range w.Players {
			if !p.Dead && w.Dungeon.RewardThreshold(p.Position) != nil {
				p.Position = w.moveHero(p.Position, protocol.Vec2{})
				p.RoomID = w.Dungeon.FindRoom(p.Position)
			}
		}
	}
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
	if p == nil || p.Dead || w.Defeat || w.Victory || w.inCombat() || w.incapacitated(p) {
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
		if !w.springReady(p) {
			return fmt.Errorf("clear a new encounter to awaken another fountain")
		}
		p.Offer = w.rollOffer(p, f.ID)
		w.syncRewardLocks()
		return nil
	}
	return fmt.Errorf("move closer to the fountain")
}

func validSlot(s protocol.AbilitySlot) bool {
	return s == protocol.SlotQ || s == protocol.SlotE || s == protocol.SlotR
}

func (w *World) ChooseUpgrade(id protocol.EntityID, action protocol.Action) error {
	p := w.Players[id]
	if p == nil || p.Dead || w.incapacitated(p) || w.Defeat || w.Victory || w.inCombat() || action.OfferToken == 0 || action.OfferToken != p.Offer.Token || p.Used[p.Offer.Fountain] || action.Choice < 1 || action.Choice > 3 {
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
			weights := config.UpgradeWeights[u.Ability]
			if slices.Contains(config.UpgradeableSkills[p.Class], u.Ability) && p.equipped(u.Ability) {
				weights = config.BasicWeights
			}
			if weights[u.Rarity] <= 0 || p.Upgrades[u] {
				return fmt.Errorf("invalid upgrade")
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
	if p.Offer.Fountain == protocol.StartingLoadout {
		// The draft binds a skill only. Never count it as a visit, level or refill.
		p.Offer = protocol.Offer{}
		w.syncRewardLocks()
		w.emit(protocol.Event{Kind: protocol.EventInfo, PlayerID: id, Text: p.Name + " chose a starting skill"})
		return nil
	}
	p.springExhausted = w.campaignProgression
	r.HP = min(r.MaxHP, r.HP+old*.5+(r.MaxHP-old))
	r.Mana, r.Ordinary, r.Heavy = r.MaxMana, r.MaxOrdinary, r.MaxHeavy
	p.Level++
	p.RewardHistory = append(p.RewardHistory, reward)
	p.Used[p.Offer.Fountain] = true
	p.Offer = protocol.Offer{}
	w.syncRewardLocks()
	w.emit(protocol.Event{Kind: protocol.EventFountain, PlayerID: id, Text: p.Name + " gained a level"})
	return nil
}
