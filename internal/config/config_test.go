package config

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEveryClassHasCompleteLoadout(t *testing.T) {
	for _, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		c := Classes[id]
		if c.MaxHP <= 0 || c.Dashes <= 0 {
			t.Fatalf("%s has invalid resources", id)
		}
		for _, slot := range []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR} {
			a := c.Abilities[slot]
			if a.Name == "" || a.Cooldown <= 0 {
				t.Fatalf("%s %s invalid", id, slot)
			}
		}
	}
	for _, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger} {
		c := Classes[id]
		if c.MaxMana <= 0 || c.ManaRegen <= 0 {
			t.Fatalf("%s has no usable mana", id)
		}
		for slot, ability := range c.Abilities {
			if ability.Mana <= 0 || ability.Ordinary != 0 || ability.Heavy != 0 {
				t.Fatalf("%s %s must use mana only: %+v", id, slot, ability)
			}
		}
	}
	if Classes[protocol.Cleric].Abilities[protocol.SlotQ].Ordinary == 0 {
		t.Fatal("healing must consume ordinary cells")
	}
}
