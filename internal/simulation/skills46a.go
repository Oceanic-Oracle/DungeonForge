package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// Authoritative dispatch. Validation must be side-effect free: it runs before
// resources and the per-skill cooldown are committed. A zone tick is called
// even on the last tick so delayed effects do not lose their final contact.
type expandedSkill struct {
	cast     func(*World, *Player, protocol.SkillID, protocol.Vec2, protocol.Vec2, config.Ability)
	validate func(*World, *Player, protocol.Vec2, protocol.Vec2, config.Ability) error
	tick     func(*World, *zone, float32) bool
}

var expandedSkills = map[protocol.SkillID]expandedSkill{}
