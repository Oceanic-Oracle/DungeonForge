package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) drawNet(projectile protocol.ProjectileState) {
	yaw := math.Atan2(float64(projectile.Velocity.X), float64(projectile.Velocity.Y))
	forward := rl.Vector3{X: float32(math.Sin(yaw)), Z: float32(math.Cos(yaw))}
	right := rl.Vector3{X: float32(math.Cos(yaw)), Z: -float32(math.Sin(yaw))}
	height := projectile.Height
	if height <= 0 {
		height = .65
	}
	center := worldPosition(projectile.Position, height)
	tint := color.RGBA{R: 190, G: 110, B: 220, A: 255}
	for index := -2; index <= 2; index++ {
		offset := float32(index) * .2
		a := rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(right, offset), rl.Vector3Scale(forward, -.45)))
		b := rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(right, offset), rl.Vector3Scale(forward, .45)))
		rl.DrawLine3D(a, b, tint)
		a = rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(forward, offset), rl.Vector3Scale(right, -.45)))
		b = rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(forward, offset), rl.Vector3Scale(right, .45)))
		rl.DrawLine3D(a, b, tint)
	}
}
