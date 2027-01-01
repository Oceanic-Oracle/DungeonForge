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
			if r.dungeon.CampaignGargoyleColumn(p) {
				campaignGargoylePier(r.geometry, nil, p, r.dungeon.Room(r.dungeon.FindRoom(p.Position)), columnHeight(p.Position, r.cameraTarget, ModeVoxel))
				continue
			}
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
			r.drawBrazier(p)
		case dungeon.SoulObelisk, dungeon.KnightMemorial:
			mat := r.geometry.material
			mat.GetMap(rl.MapDiffuse).Color = rl.White
			rl.DrawMesh(r.gates.themeProp(p.Kind), mat, modelTransform(worldPosition(p.Position, 0), v3(1, 1, 1), p.Yaw))
		case dungeon.Cage:
			r.geometry.Draw(ShapeCylinder, worldPosition(p.Position, .93), voxelCageScale(p), 0, rgb(0x675345))
		case dungeon.Sarcophagus, dungeon.Throne:
			h := float32(1)
			if p.Kind == dungeon.Throne {
				h = 2.2
			}
			r.geometry.Draw(ShapeCube, worldPosition(p.Position, h*.5), v3(p.Half.X*2, h, p.Half.Y*2), p.Yaw, rgb(0x64636a))
		}
	}
}

// The carved cage was authored for the classic .42m collision circle.
// Generated maze cages have a .60m public radius. Match the horizontal
// silhouette only; the original height, chain and suspension stay intact.
const classicCageRadius = float32(.42)

func cagePropRadius(p dungeon.Prop) float32 {
	if p.Radius > 0 {
		return p.Radius
	}
	// Historical/custom box-shaped data keeps the old visual envelope.
	return classicCageRadius
}

func cageModelScale(p dungeon.Prop) point3 {
	scale := cagePropRadius(p) / classicCageRadius
	return v3(scale, 1, scale)
}

func voxelCageScale(p dungeon.Prop) point3 {
	diameter := cagePropRadius(p) * 2
	return v3(diameter, 1.66, diameter)
}

// Cylinder meshes start at y=0, not at their center. A visible low footing
// matches each prop's collision footprint without widening its upper bowl,
// moving its flame/water plane, or changing authoritative collision data.
type voxelPropBand struct {
	y, height, diameter float32
	tint                color.RGBA
}

func voxelBrazierBands(p dungeon.Prop) [2]voxelPropBand {
	radius := p.Radius
	if radius <= 0 {
		radius = .35 // original classic visual size for custom box props
	}
	c := color.RGBA{R: 65, G: 55, B: 50, A: 255}
	const plinth = float32(.12)
	return [2]voxelPropBand{
		{0, plinth, radius * 2, c},
		{plinth, voxelFuel - plinth, min(float32(.45), radius*2), c},
	}
}

func voxelBasinBands() [3]voxelPropBand {
	const plinth = float32(.12)
	return [3]voxelPropBand{
		{0, plinth, 2 * 1.28, rgb(0x505969)},
		{plinth, .72 - plinth, 2.2, rgb(0x505969)},
		{.72, .01, 1.86, rgb(0x2a3440)},
	}
}

func (r *Renderer) drawVoxelBand(position protocol.Vec2, band voxelPropBand) {
	r.geometry.Draw(ShapeCylinder, worldPosition(position, band.y), v3(band.diameter, band.height, band.diameter), 0, band.tint)
}

func (r *Renderer) drawBrazier(p dungeon.Prop) {
	for _, band := range voxelBrazierBands(p) {
		r.drawVoxelBand(p.Position, band)
	}
}
