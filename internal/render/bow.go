package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) drawArcherBow(position rl.Vector3, yaw float32, state string) {
	forward := rl.Vector3{X: float32(math.Sin(float64(yaw))), Z: float32(math.Cos(float64(yaw)))}
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	center := rl.Vector3Add(position, rl.Vector3Add(rl.Vector3Scale(right, .48), rl.Vector3{Y: 1.05}))
	top := rl.Vector3Add(center, rl.Vector3{Y: .55})
	bottom := rl.Vector3Add(center, rl.Vector3{Y: -.55})
	middle := rl.Vector3Add(center, rl.Vector3Scale(forward, .18))
	wood := r.modelTint(color.RGBA{R: 135, G: 85, B: 45, A: 255})
	rl.DrawCylinderEx(bottom, middle, .045, .045, 6, wood)
	rl.DrawCylinderEx(middle, top, .045, .045, 6, wood)
	stringCenter := middle
	if state == "shoot" {
		stringCenter = rl.Vector3Add(center, rl.Vector3Scale(forward, -.16))
	}
	stringColor := r.modelTint(color.RGBA{R: 215, G: 205, B: 175, A: 255})
	rl.DrawLine3D(top, stringCenter, stringColor)
	rl.DrawLine3D(stringCenter, bottom, stringColor)
}
