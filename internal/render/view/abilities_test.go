package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEveryAbilityHasDescription(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		for slot := range config.Classes[class].Abilities {
			p := protocol.PlayerState{Class: class, Skills: map[protocol.AbilitySlot]protocol.SkillID{protocol.SlotR: slot}}
			if Assigned(p, protocol.SlotQ).Name != "" || Assigned(p, protocol.SlotR).Effect != AbilityDescription(class, slot) || AbilityDescription(class, slot) == "" {
				t.Fatalf("missing %s %s", class, slot)
			}
		}
	}
}
