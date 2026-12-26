package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"image/color"
	"math"
)

type skillIconKey struct {
	class protocol.ClassID
	index int
}

var expandedVisuals = map[protocol.SkillID]func(*Renderer, protocol.Snapshot, protocol.Area){}
var expandedIcons = map[skillIconKey]func(int32, int32, color.RGBA){}
var expandedDescriptions = map[protocol.SkillID]func(config.Ability) string{}

// A narrow ribbon leaves the floor and enemy telegraphs visible.
func skillRing46(center protocol.Vec2, radius, height, width float32, tint color.RGBA) {
	if radius <= 0 || tint.A == 0 {
		return
	}
	const segments = 32
	edge := func(i int) (point3, point3) {
		angle := float32(i) * 2 * math.Pi / segments
		v := protocol.Vec2{X: kingCos(angle), Y: kingSin(angle)}
		return worldPosition(center.Add(v.Mul(radius)), height), worldPosition(center.Add(v.Mul(max(float32(0), radius-width))), height)
	}
	a, b := edge(0)
	for i := 1; i <= segments; i++ {
		c, d := edge(i)
		g46Quad(a, b, d, c, tint)
		a, b = c, d
	}
}
