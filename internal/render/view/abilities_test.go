package view

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEveryAbilityHasDescription(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		for _, slot := range []protocol.AbilitySlot{protocol.SlotQ, protocol.SlotE, protocol.SlotR} {
			if AbilityDescription(class, slot) == "" {
				t.Fatalf("missing %s %s", class, slot)
			}
		}
	}
}
