package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func AbilityDescription(class protocol.ClassID, id protocol.SkillID) string {
	return config.Classes[class].Abilities[id].Effect
}
func Assigned(p protocol.PlayerState, slot protocol.AbilitySlot) config.Ability {
	id := p.Skills[slot]
	return config.SkillStats(id, config.Classes[p.Class].Abilities[id], p.Upgrades)
}
