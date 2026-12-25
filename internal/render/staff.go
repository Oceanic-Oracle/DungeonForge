package render

import (
	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

func (r *Renderer) drawHealingStaff(position rl.Vector3, yaw float32, active bool, hideRing ...bool) {
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	base := rl.Vector3Add(position, rl.Vector3Add(rl.Vector3Scale(right, .55), rl.Vector3{Y: .25}))
	top := rl.Vector3Add(base, rl.Vector3{Y: 1.65})
	r.staffGeometry(position, base, top, active, hideRing...)
}
func (r *Renderer) castStaff(position point3, yaw, weight float32) {
	base := modelPoint(position, yaw, .55, .25, .13*weight)
	top := rl.Vector3Lerp(modelPoint(position, yaw, .55, 1.9, 0), modelPoint(position, yaw, config.StaffSide, config.StaffHeight, config.StaffForward), weight)
	r.staffGeometry(position, base, top, true)
}
func (r *Renderer) staffGeometry(position, base, top point3, active bool, hideRing ...bool) {
	rl.DrawCylinderEx(base, top, .055, .055, 7, color.RGBA{R: 110, G: 75, B: 45, A: 255})
	pulse := float32(1)
	if active {
		pulse += float32(math.Sin(float64(time.Now().UnixNano())/120000000) * .15)
	}
	glowSize := float32(.68) * pulse
	if active {
		glowSize = .9 * pulse
	}
	glow := color.RGBA{R: 65, G: 235, B: 160, A: 65}
	if active {
		glow.A = 100
	}
	r.geometry.Draw(ShapeSphere, top, rl.Vector3{X: glowSize, Y: glowSize, Z: glowSize}, 0, glow)
	core := color.RGBA{R: 145, G: 255, B: 205, A: 255}
	r.geometry.Draw(ShapeSphere, top, rl.Vector3{X: .34, Y: .34, Z: .34}, 0, core)
	rl.DrawSphereWires(top, glowSize*.55, 6, 10, color.RGBA{R: 100, G: 250, B: 185, A: 180})
	if active && (len(hideRing) == 0 || !hideRing[0]) {
		rl.DrawCircle3D(rl.Vector3Add(position, rl.Vector3{Y: .05}), 1, rl.Vector3{X: 1}, 90, color.RGBA{R: 80, G: 230, B: 155, A: 180})
	}
}
