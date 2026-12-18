package simulation

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

var auditClasses = []p.ClassID{p.Guardian, p.Ranger, p.Cleric}
var auditKeys = []p.AbilitySlot{p.SlotQ, p.SlotE, p.SlotR}

func auditWorld(t *testing.T, seed int64, c p.ClassID) (*World, *Player) {
	w := NewWorld(seed)
	if err := w.AddPlayer(1, "Tester", c); err != nil {
		t.Fatal(err)
	}
	return w, w.Players[1]
}

func auditSource(id p.SkillID) int {
	switch id {
	case p.BasicAttack:
		return 0
	case p.Dash:
		return 1
	}
	return 2
}

// Lower rank wins. Keep the first card on ties.
func auditRank(r p.Reward, full bool, strategy int) int {
	if r.Skill != "" {
		if full {
			return 4
		}
		if strategy == 0 {
			return 0
		}
		return 1
	}
	if r.Stat != "" {
		return 3
	}
	if auditSource(r.Upgrade.Ability) == 2 {
		if strategy == 0 {
			return 1
		}
		return 2
	}
	if strategy == 0 {
		return 2
	}
	return 0
}

type auditStats struct {
	equipped    [2]int
	empty       [13]int
	slots       [4]int
	seen, taken [3]int
	upgrades    [3][4]int
}

func auditRun(t *testing.T, w *World, h *Player, strategy, n int, stats *[2]auditStats) {
	var seen, taken [3]bool
	var counts [3][4]int
	rng := rand.New(rand.NewSource(w.seed))
	for i := 0; i < n; i++ {
		if len(h.Skills) == 0 {
			stats[1].empty[i]++
		}
		id := fmt.Sprintf("synthetic_%d", i+1)
		if i < 6 {
			id = w.Dungeon.Fountains[i].ID
		}
		h.Offer = w.rollOffer(h, id)
		cards := h.Offer.Choices
		best := 0
		flags := func(r p.Reward) [3]bool {
			return [3]bool{r.Skill == p.Heal, config.Classes[h.Class].Abilities[r.Skill].Rarity == "Legendary", r.Upgrade.Ability != "" && auditSource(r.Upgrade.Ability) == 2}
		}
		for j, r := range cards {
			for k, b := range flags(r) {
				seen[k] = seen[k] || b
			}
			if auditRank(r, len(h.Skills) == 3, strategy) < auditRank(cards[best], len(h.Skills) == 3, strategy) {
				best = j
			}
		}
		if strategy == 2 {
			best = rng.Intn(len(cards))
		}
		a := p.Action{Choice: best + 1, OfferToken: h.Offer.Token}
		if cards[best].Skill != "" {
			a.Slot = auditKeys[len(h.Skills)%3]
		}
		if err := w.ChooseUpgrade(h.ID, a); err != nil {
			t.Fatal(err)
		}
		r := h.RewardHistory[i]
		for k, b := range flags(r) {
			taken[k] = taken[k] || b
		}
		if u := r.Upgrade; u.Ability != "" {
			counts[auditSource(u.Ability)][slices.Index(config.UpgradeRarities[:], u.Rarity)]++
		}
		if i == 5 || i == 11 {
			s := &stats[i/6]
			s.slots[len(h.Skills)]++
			for _, id := range h.Skills {
				if id == p.Heal {
					s.equipped[0]++
				}
				if config.Classes[h.Class].Abilities[id].Rarity == "Legendary" {
					s.equipped[1]++
				}
			}
			for k := range seen {
				if seen[k] {
					s.seen[k]++
				}
				if taken[k] {
					s.taken[k]++
				}
				for j, v := range counts[k] {
					s.upgrades[k][j] += v
				}
			}
		}
	}
	if len(h.Skills) == 0 {
		stats[1].empty[n]++
	}
}

func TestBalanceRewards(t *testing.T) {
	if os.Getenv("DF_BALANCE") != "1" {
		t.Skip("DF_BALANCE=1")
	}
	for _, c := range auditClasses {
		for strategy := 0; strategy < 3; strategy++ {
			var stats [2]auditStats
			for seed := int64(1); seed <= 10000; seed++ {
				w, h := auditWorld(t, seed, c)
				auditRun(t, w, h, strategy, 12, &stats)
			}
			t.Log(c, strategy, stats[1].empty)
			for j, s := range stats {
				t.Logf("|%s %d|%d|%v|%v|%v|%v|%v|%v|%v|", c, strategy, 6*(j+1), s.slots, s.seen, s.taken, s.upgrades[0], s.upgrades[1], s.upgrades[2], s.equipped)
			}
		}
	}
}
