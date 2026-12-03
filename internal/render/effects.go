package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) drawDashEffects(snapshot protocol.Snapshot) {
	for _, effect := range snapshot.Dashes {
		age := float32(snapshot.Tick-effect.StartTick) / 30
		fade := 1 - age/.4
		if fade <= 0 {
			continue
		}
		tint := boneColor
		shape := ShapeCylinder
		for _, player := range snapshot.Players {
			if player.ID == effect.EntityID {
				tint = classColor(player.Class)
				if player.Class == protocol.Guardian {
					shape = ShapeCube
				}
				break
			}
		}
		for index := 1; index <= 5; index++ {
			fraction := float32(index) / 6
			position := effect.From.Add(effect.To.Sub(effect.From).Mul(fraction))
			ghost := tint
			ghost.A = uint8(float32(150) * fade * (1 - fraction*.45))
			r.geometry.Draw(shape, worldPosition(position, .65), rl.Vector3{X: .8, Y: 1.2, Z: .8}, 0, ghost)
			ghost.A = uint8(float32(ghost.A) * .8)
			r.geometry.Draw(ShapeSphere, worldPosition(position, 1.45), rl.Vector3{X: .55, Y: .55, Z: .55}, 0, ghost)
		}
	}
}
