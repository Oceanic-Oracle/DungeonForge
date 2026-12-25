package config

import (
	"maps"
	"testing"

	"dungeonforge/internal/protocol"
)

func TestEveryClassHasCompleteLoadout(t *testing.T) {
	for _, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		c := Classes[id]
		if c.MaxHP <= 0 || c.MaxMana < DashManaCost || c.ManaRegen <= 0 {
			t.Fatalf("%s has invalid resources", id)
		}
		if RewardWeights["Common"] <= RewardWeights["Legendary"] {
			t.Fatal("rarity weights")
		}
		if len(c.Abilities) != 10 || len(UpgradeableSkills[id]) != len(c.Abilities) {
			t.Fatalf("%s: catalog=%d, upgradeable=%d", id, len(c.Abilities), len(UpgradeableSkills[id]))
		}
		catalog := map[protocol.SkillID]bool{}
		rarities := map[string]int{}
		for _, k := range UpgradeableSkills[id] {
			a, exists := c.Abilities[k]
			if !exists || catalog[k] {
				t.Fatalf("%s: duplicate or unknown %s", id, k)
			}
			catalog[k] = true
			rarities[a.Rarity]++
		}
		if !maps.Equal(rarities, map[string]int{"Common": 4, "Rare": 2, "Epic": 2, "Legendary": 2}) {
			t.Fatalf("%s: %v", id, rarities)
		}
		for slot, a := range c.Abilities {
			if a.Name == "" || a.Effect == "" || RewardWeights[a.Rarity] <= 0 || a.Cooldown <= 0 {
				t.Fatalf("%s %s invalid", id, slot)
			}
		}
	}
	for _, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger} {
		for slot, ability := range Classes[id].Abilities {
			if ability.Mana <= 0 || ability.Ordinary != 0 || ability.Heavy != 0 {
				t.Fatalf("%s %s must use mana only: %+v", id, slot, ability)
			}
		}
	}
	if Classes[protocol.Cleric].Abilities[protocol.Heal].Ordinary == 0 {
		t.Fatal("healing must consume ordinary cells")
	}
	if DashManaCost <= 0 {
		t.Fatal("dash must consume mana")
	}
}
