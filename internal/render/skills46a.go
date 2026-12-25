package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"image/color"
)

type skillIconKey struct {
	class protocol.ClassID
	index int
}

var expandedVisuals = map[protocol.SkillID]func(*Renderer, protocol.Snapshot, protocol.Area){}
var expandedIcons = map[skillIconKey]func(int32, int32, color.RGBA){}
var expandedDescriptions = map[protocol.SkillID]func(config.Ability) string{}
