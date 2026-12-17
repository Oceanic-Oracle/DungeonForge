package config

import (
	"dungeonforge/internal/protocol"
	"testing"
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
		if len(c.Abilities) != 4 {
			t.Fatal(id)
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
