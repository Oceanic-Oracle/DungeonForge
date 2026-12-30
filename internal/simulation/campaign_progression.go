package simulation

import (
	"math/rand"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// EnableCampaignProgression opts the generated maze campaign into its opening
// draft and earned rewards before the party joins. Training and fixed scenarios
// retain their explicit starting equipment and reward rules.
func (w *World) EnableCampaignProgression() {
	if w.Dungeon.IsMaze() && w.practice == nil && w.seed != p.TrainingSeed && len(w.Players) == 0 {
		w.campaignProgression = true
	}
}

// Use a separate deterministic stream: personal choices never consume encounter RNG.
// A signature card is always an option; the other two vary between expeditions.
func (w *World) startingOffer(hero *Player) p.Offer {
	offer := w.personalOffer(hero, p.StartingLoadout)
	rng := rand.New(rand.NewSource(int64(offer.Token)))
	signature := map[p.ClassID]p.SkillID{p.Guardian: p.ShieldBash, p.Ranger: p.HareTurn, p.Cleric: p.Heal}[hero.Class]
	var others []p.SkillID
	for _, id := range config.UpgradeableSkills[hero.Class] {
		if id != signature && config.Classes[hero.Class].Abilities[id].Rarity == "Common" {
			others = append(others, id)
		}
	}
	rng.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
	cards := [3]p.SkillID{signature, others[0], others[1]}
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	for i, id := range cards {
		offer.Choices[i] = p.Reward{Skill: id}
	}
	return offer
}

func (w *World) springReady(hero *Player) bool {
	return !w.campaignProgression || !hero.springExhausted
}

// Called once by the encounter's active-to-cleared transition. Only actual
// participants earn a new fountain choice. It does not stack: collecting
// six idle springs in a row is no substitute for six fights. Discovery and
// checkpoint revives are separate. A disconnected participant retains credit.
func (w *World) campaignClear(room *d.Room) {
	if !room.Combat() || len(room.Spawns) == 0 && len(room.Waves) == 0 {
		return
	}
	size := max(1, min(p.MaxParty, w.roomParty[room.ID]))
	danger, err := room.PartyDanger(size)
	// A full horde earns one recovery even when the solo waves are spread
	// thinly enough to score below High. This does not change loot or previews.
	hard := room.Role == d.RoleMiniboss || room.Role == d.RoleCombat && err == nil && (danger.Horde || danger.Band == d.High)
	fraction, ceiling := [...]float32{.19, .10, .07}[size-1], float32(.70)
	if room.Role == d.RoleMiniboss {
		fraction = [...]float32{.30, .15, .10}[size-1]
		if size == 1 {
			ceiling = .85
		}
	}
	for hero := range w.participants {
		hero.springExhausted = false
		if !hard || hero.Dead || hero.Class == p.Cleric {
			continue
		}
		r := &hero.Resources
		// Catch your breath, not a free reset. Only badly wounded heroes
		// recover and even a succession of hard wins cannot top them off.
		portion := fraction
		if size == 1 && hero.Class == p.Guardian && room.Role == d.RoleCombat {
			// Countercuts already sustain the front line during long waves.
			portion = .15
		}
		next := min(r.MaxHP*ceiling, r.HP+r.MaxHP*portion)
		if next > r.HP {
			r.HP = next
			w.emit(p.Event{Kind: p.EventInfo, PlayerID: hero.ID, TargetID: hero.ID, RoomID: room.ID, Text: hero.Name + " recovered after a difficult battle"})
		}
	}
}
