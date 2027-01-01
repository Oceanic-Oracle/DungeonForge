package render

import (
	"strings"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestRewardComparisonUsesCurrentBuild(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, ru := range []bool{false, true} {
		russian = ru
		h := p.PlayerState{Class: p.Ranger, Resources: p.Resources{HP: 50, MaxHP: 110, Mana: 90, MaxMana: 100}, Upgrades: p.Upgrades{}, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.PowerShot}}
		assert := func(o p.Reward, part string) {
			t.Helper()
			if got := rewardComparison(h, o, false); !strings.Contains(got, part) {
				t.Fatalf("expected %q in %q", part, got)
			}
		}
		assert(p.Reward{Stat: "health"}, "110 → 135")
		assert(p.Reward{Stat: "resource"}, "100 → 120")
		assert(p.Reward{Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Common"}}, "1.2 → 0.96")
		assert(p.Reward{Upgrade: p.Upgrade{Ability: p.BasicAttack, Rarity: "Common"}}, "100 → 115")
		assert(p.Reward{Upgrade: p.Upgrade{Ability: p.PowerShot, Rarity: "Common"}}, "50 → 60")
		u := p.Upgrade{Ability: p.PowerShot, Rarity: "Common"}
		if h.Upgrades[u] {
			t.Fatal("preview modified upgrades")
		}
		h.Upgrades[u] = true
		if rewardComparison(h, p.Reward{Upgrade: u}, false) != "" {
			t.Fatal("owned upgrade presented as new")
		}
		assert(p.Reward{Skill: p.PowerShot}, "1")
		assert(p.Reward{Upgrade: p.Upgrade{Ability: p.PowerShot, Rarity: "Epic"}}, "1 → 2")
	}
}
func TestExpandedLegendaryCleanseDoesNotAdvertiseEpic(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, ru := range []bool{false, true} {
		russian = ru
		for _, id := range []p.SkillID{p.PilgrimOil, p.VotiveThread} {
			a := config.SkillStats(id, config.Classes[p.Cleric].Abilities[id], p.Upgrades{p.Upgrade{Ability: id, Rarity: "Legendary"}: true})
			s := skillCardEffect(id, a)
			if strings.Contains(s, Text(skillUpgrades[id]["Epic"])) || !strings.Contains(s, Text(skillUpgrades[id]["Legendary"])) {
				t.Fatalf("wrong skill card for %s: %s", id, s)
			}
		}
	}
}
func TestAllyOnlyRewardLabel(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, ru := range []bool{false, true} {
		russian = ru
		for _, c := range []struct {
			class p.ClassID
			u     p.Upgrade
		}{
			{p.Cleric, p.Upgrade{Ability: p.Heal, Rarity: "Legendary"}},
			{p.Guardian, p.Upgrade{Ability: p.Shout, Rarity: "Legendary"}},
			{p.Cleric, p.Upgrade{Ability: p.Dash, Rarity: "Epic"}},
		} {
			h := p.PlayerState{Class: c.class}
			if got := rewardComparison(h, p.Reward{Upgrade: c.u}, false); got != altarText("Requires another hero", "Нужен другой герой") {
				t.Fatal(got)
			}
		}
	}
}
