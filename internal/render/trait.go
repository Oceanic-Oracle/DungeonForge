package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Matches the ornament and backing plate drawn below. Used by the health
// plate layout before doing any drawing.
func traitLabelWidth(trait protocol.Trait) int32 {
	var label string
	switch trait {
	case protocol.BurningTrail:
		label = Text("Burning trail")
	case protocol.ThunderMark:
		label = Text("Thunderstorm")
	case protocol.Commander:
		label = Text("Commander")
	default:
		return 0
	}
	return textWidth(label, 15) + 28
}

func drawTraitLabel(trait protocol.Trait, x, y int32) {
	label, tint := "", rl.Orange
	var icon []rl.Vector2
	switch trait {
	case protocol.BurningTrail:
		label = Text("Burning trail")
		icon = []rl.Vector2{{X: -6, Y: 5}, {Y: -6}, {X: -1, Y: 5}, {X: 6, Y: -2}}
	case protocol.ThunderMark:
		label, tint = Text("Thunderstorm"), rl.SkyBlue
		icon = []rl.Vector2{{X: 4, Y: -7}, {X: -4}, {X: 4}, {X: -4, Y: 7}}
	case protocol.Commander:
		label, tint = Text("Commander"), rl.Lime
		icon = []rl.Vector2{{X: -6, Y: 5}, {X: -7, Y: -4}, {X: -3}, {Y: -6}, {X: 3}, {X: 7, Y: -4}, {X: 6, Y: 5}, {X: -6, Y: 5}}
	default:
		return
	}
	width := textWidth(label, 15)
	left := x - width/2 - 9
	rl.DrawRectangle(left-5, y-23, width+28, 21, ink)
	drawText(label, left+18, y-20, 15, tint)
	for i, p := range icon {
		icon[i] = rl.Vector2Add(p, rl.Vector2{X: float32(left + 6), Y: float32(y - 13)})
		if i > 0 {
			rl.DrawLineEx(icon[i-1], icon[i], 2, tint)
		}
	}
}

func (r *Renderer) drawTrait(e protocol.EnemyState, s protocol.Snapshot, voxel bool) {
	switch e.Trait {
	case protocol.Commander:
		ring(e.Position, .11, config.CommandRadius, rl.Lime)
		ring(e.Position, 2.04, .43, rl.Lime)
		for _, ally := range s.Enemies {
			if ally.CommandedBy != e.ID || ally.Dead {
				continue
			}
			rl.DrawCylinderEx(worldPosition(e.Position, 1.3), worldPosition(ally.Position, 1.3), .035, .035, 6, rl.Lime)
			ring(ally.Position, .14, .56, rl.Lime)
		}
	case protocol.ThunderMark:
		for _, a := range s.TraitAreas {
			if a.Source == e.ID && a.Kind == e.Trait {
				drawThunder(e, a, s, voxel)
			}
		}
	}
}
