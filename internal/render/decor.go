package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

func (r *Renderer) drawRoomDecor(room *dungeon.Room) {
	grid := color.RGBA{R: 38, G: 41, B: 48, A: 255}
	for x := room.Bounds.Min.X + 2; x < room.Bounds.Max.X; x += 2 {
		rl.DrawLine3D(worldPosition(protocol.Vec2{X: x, Y: room.Bounds.Min.Y}, .015), worldPosition(protocol.Vec2{X: x, Y: room.Bounds.Max.Y}, .015), grid)
	}
	for y := room.Bounds.Min.Y + 2; y < room.Bounds.Max.Y; y += 2 {
		rl.DrawLine3D(worldPosition(protocol.Vec2{X: room.Bounds.Min.X, Y: y}, .015), worldPosition(protocol.Vec2{X: room.Bounds.Max.X, Y: y}, .015), grid)
	}
}
func (r *Renderer) drawVoxelProps() {
	for _, p := range r.dungeon.Props {
		switch p.Kind {
		case dungeon.Brazier:
			r.drawBrazier(p.Position)
		case dungeon.Cage:
			r.geometry.Draw(ShapeCylinder, worldPosition(p.Position, .93), v3(.84, 1.66, .84), 0, rgb(0x675345))
		case dungeon.Sarcophagus, dungeon.Throne:
			h := float32(1)
			if p.Kind == dungeon.Throne {
				h = 2.2
			}
			r.geometry.Draw(ShapeCube, worldPosition(p.Position, h*.5), v3(p.Half.X*2, h, p.Half.Y*2), p.Yaw, rgb(0x64636a))
		}
	}
}
func (r *Renderer) drawBrazier(position protocol.Vec2) {
	base := worldPosition(position, 0)
	r.geometry.Draw(ShapeCylinder, rl.Vector3Add(base, rl.Vector3{Y: .35}), rl.Vector3{X: .45, Y: .7, Z: .45}, 0, color.RGBA{R: 65, G: 55, B: 50, A: 255})
	if !r.dungeon.Lit(position) {
		return
	}
	pulse := float32(math.Sin(float64(time.Now().UnixNano())/130000000)) * .08
	flame := rl.Vector3Add(base, rl.Vector3{Y: .95})
	r.geometry.Draw(ShapeSphere, flame, rl.Vector3{X: .48 + pulse, Y: .65 + pulse, Z: .48 + pulse}, 0, color.RGBA{R: 250, G: 105, B: 35, A: 100})
	r.geometry.Draw(ShapeSphere, flame, rl.Vector3{X: .25, Y: .4, Z: .25}, 0, color.RGBA{R: 255, G: 205, B: 75, A: 255})
}
