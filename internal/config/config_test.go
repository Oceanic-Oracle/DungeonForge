package config

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEveryClassHasCompleteLoadout(t *testing.T) {
	for _, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		c := Classes[id]
		if c.MaxHP <= 0 || c.MaxMana <= 0 || c.Dashes <= 0 {
			t.Fatalf("%s has invalid resources", id)
		}
		for _, slot := range []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR} {
			a := c.Abilities[slot]
			if a.Name == "" || a.Cooldown <= 0 || a.Mana <= 0 {
				t.Fatalf("%s %s invalid", id, slot)
			}
		}
	}
	if Classes[protocol.Cleric].Abilities[protocol.SlotQ].Ordinary == 0 {
		t.Fatal("healing must consume ordinary cells")
	}
}
