package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) drawHealingStaff(position rl.Vector3, yaw float32, active bool) {
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	base := rl.Vector3Add(position, rl.Vector3Add(rl.Vector3Scale(right, .55), rl.Vector3{Y: .25}))
	top := rl.Vector3Add(base, rl.Vector3{Y: 1.65})
	rl.DrawCylinderEx(base, top, .055, .055, 7, color.RGBA{R: 110, G: 75, B: 45, A: 255})
	orb := color.RGBA{R: 80, G: 190, B: 145, A: 255}
	if active {
		orb = color.RGBA{R: 120, G: 245, B: 180, A: 255}
	}
	r.geometry.Draw(ShapeSphere, top, rl.Vector3{X: .38, Y: .38, Z: .38}, 0, orb)
}
