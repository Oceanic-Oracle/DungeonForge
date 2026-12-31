package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

func (r *Renderer) drawRoomDecor(room *dungeon.Room) {
	height := float32(.015)
	if room.Role == dungeon.RoleAltar {
		// Keep grid lines just above the voxel floor and below the mosaic.
		height = -.018
	}
	grid := color.RGBA{R: 38, G: 41, B: 48, A: 255}
	for x := room.Bounds.Min.X + 2; x < room.Bounds.Max.X; x += 2 {
		rl.DrawLine3D(worldPosition(protocol.Vec2{X: x, Y: room.Bounds.Min.Y}, height), worldPosition(protocol.Vec2{X: x, Y: room.Bounds.Max.Y}, height), grid)
	}
	for y := room.Bounds.Min.Y + 2; y < room.Bounds.Max.Y; y += 2 {
		rl.DrawLine3D(worldPosition(protocol.Vec2{X: room.Bounds.Min.X, Y: y}, height), worldPosition(protocol.Vec2{X: room.Bounds.Max.X, Y: y}, height), grid)
	}
}
func (r *Renderer) drawVoxelProps() {
	for _, p := range r.dungeon.Props {
		if !r.dungeon.Lit(p.Position) {
			continue
		}
		switch p.Kind {
		case dungeon.Column:
			r.geometry.mask.withRoomStone(r.dungeon, p.Position, func() {
				diameter := p.Radius * 2
				height := columnHeight(p.Position, r.cameraTarget, ModeVoxel)
				for _, band := range [...]struct {
					y, h, scale float32
					color       uint32
				}{
					{0, .32, 1, granite}, {.32, .16, .86, limestone}, {.48, 1.82, .74, slate},
					{2.30, .16, .86, limestone}, {2.46, .36, 1, granite}, {2.82, .12, .92, limestone},
				} {
					w := diameter * band.scale
					r.geometry.Draw(ShapeCylinder, worldPosition(p.Position, band.y*height), v3(w, band.h*height, w), 0, rgb(band.color))
				}
			})
		case dungeon.Brazier:
			r.drawBrazier(p.Position)
		case dungeon.SoulObelisk, dungeon.KnightMemorial:
			mat := r.geometry.material
			mat.GetMap(rl.MapDiffuse).Color = rl.White
			rl.DrawMesh(r.gates.themeProp(p.Kind), mat, modelTransform(worldPosition(p.Position, 0), v3(1, 1, 1), p.Yaw))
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
}
