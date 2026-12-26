package config

import "dungeonforge/internal/protocol"

const (
	PerfectParryTicks = 9
	IronEchoTicks     = 9
	HareSnareRadius   = 1.8
	BellCoreRadius    = 1
	TautThreadLength  = 5
)

// Expanded active skills own their definitions and upgrade modifiers. They
// register in class-specific files; the old twelve stay in their original order.
var expandedSkillStats = map[protocol.SkillID]func(Ability, protocol.Upgrades) Ability{}

func registerExpandedSkill(class protocol.ClassID, id protocol.SkillID, a Ability, stats func(Ability, protocol.Upgrades) Ability) {
	c := Classes[class]
	if _, exists := c.Abilities[id]; exists || stats == nil {
		panic("duplicate or incomplete expanded skill " + string(id))
	}
	c.Abilities[id] = a
	UpgradeableSkills[class] = append(UpgradeableSkills[class], id)
	expandedSkillStats[id] = stats
}
