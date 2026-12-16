package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

// Both graphics modes use the server's locked direction and impact clock.
func (r *Renderer) drawLungeWarning(e protocol.EnemyState) {
	if e.LungeLeft <= 0 {
		return
	}
	dir := e.Aim.Sub(e.Position).Normalize()
	side := dir.Perp()
	remaining := min(1, e.LungeLeft/config.LungeTravel)
	length := config.WarriorReach + config.LungeDistance*remaining
	for d := float32(.2); d < length; d += .2 {
		if !r.dungeon.LineClear(e.Position, e.Position.Add(dir.Mul(d))) {
			length = d
			break
		}
	}
	width := config.LungeHalfWidth
	point := func(x, y, h float32) rl.Vector3 {
		return worldPosition(e.Position.Add(dir.Mul(x)).Add(side.Mul(y)), h)
	}
	quad := func(a, b, c, d rl.Vector3, tint color.RGBA) {
		rl.DrawTriangle3D(a, b, c, tint)
		rl.DrawTriangle3D(a, c, d, tint)
	}
	rect := func(x, u, y, v, h float32, tint color.RGBA) {
		quad(point(x, y, h), point(x, v, h), point(u, v, h), point(u, y, h), tint)
	}
	progress := max(0, min(1, (config.LungeImpact-e.LungeLeft)/(config.LungeImpact-config.LungeTravel)))
	// Keep the full damage lane visible even at the barbs of the arrow.
	rect(0, length, -width, width, .052, color.RGBA{128, 12, 19, 105})
	rect(0, length*progress, -width, width, .056, color.RGBA{231, 43, 16, 110})
	ember := color.RGBA{244, 83, 39, 222}
	gold := color.RGBA{255, 176, 82, 240}
	bone := color.RGBA{255, 226, 161, 250}
	rect(max(0, length-.025), length, -width, width, .063, ember)

	// Scale the spearhead down when the path ends against a wall.
	scale := min(1, length/2)
	tip := length - .09*scale
	base := tip - .94*scale
	for _, sign := range []float32{-1, 1} {
		edge := sign * (width - .02)
		rect(0, length, edge-.02, edge+.02, .063, ember)
		// Mirror each facet while keeping the top face visible.
		facet := func(a, b, c rl.Vector3, tint color.RGBA) {
			if sign < 0 {
				b, c = c, b
			}
			rl.DrawTriangle3D(a, b, c, tint)
		}
		p := func(x, y float32) rl.Vector3 {
			return point(x, sign*y*scale, .069)
		}
		facet(p(.08*length, 0), p(base, .065), p(base, 0), gold)
		facet(p(.08*length, 0), p(.18*length, .13), p(.25*length, 0), bone)
		facet(p(tip, 0), p(base, 0), p(base-.34*scale, .56), color.RGBA{242, 144, 59, 236})
		facet(p(tip, 0), p(base-.34*scale, .56), p(base+.08*scale, .46), bone)
	}
}
