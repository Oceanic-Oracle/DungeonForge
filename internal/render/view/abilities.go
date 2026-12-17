package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func AbilityDescription(class protocol.ClassID, id protocol.SkillID) string {
	return config.Classes[class].Abilities[id].Effect
}
func Assigned(p protocol.PlayerState, slot protocol.AbilitySlot) config.Ability {
	return config.Classes[p.Class].Abilities[p.Skills[slot]]
}
