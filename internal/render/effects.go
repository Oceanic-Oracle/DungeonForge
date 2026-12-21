package render

import (
	"math"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) drawDashEffects(snapshot protocol.Snapshot) {
	for _, effect := range snapshot.Dashes {
		age := frameTime(snapshot) - float32(effect.StartTick)/protocol.TickRate
		fade := 1 - age/.4
		if age < 0 || fade <= 0 {
			continue
		}
		if effect.Teleport {
			for j := 0; j < 5; j++ {
				h := float32(j) * .35
				rl.DrawCircle3D(worldPosition(effect.From, h+1-fade), .7*fade, rl.Vector3{X: 1}, 90, rl.SkyBlue)
				rl.DrawCircle3D(worldPosition(effect.To, h+fade), .15+.6*(1-fade), rl.Vector3{X: 1}, 90, gold)
			}
			continue
		}
		tint := boneColor
		shape := ShapeCylinder
		current := effect.To
		var player *protocol.PlayerState
		var enemy *protocol.EnemyState
		for index := range snapshot.Players {
			if snapshot.Players[index].ID == effect.EntityID {
				player = &snapshot.Players[index]
				tint = classColor(player.Class)
				current = player.Position
				if player.Class == protocol.Guardian {
					shape = ShapeCube
				}
				break
			}
		}
		for index := range snapshot.Enemies {
			if snapshot.Enemies[index].ID == effect.EntityID {
				enemy = &snapshot.Enemies[index]
				current = enemy.Position
				break
			}
		}
		for index, position := range view.DashTrail(effect, current) {
			fraction := float32(index+1) / 5
			ghost := tint
			ghost.A = uint8(float32(105) * fade * fraction)
			if r.stylized != nil {
				drawn := false
				if player != nil {
					clip, loop := playerAnimation(*player)
					yaw := float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y)))
					moving := player.Velocity.Length() > .1
					drawn = r.stylized.drawActorModelMotionTint(string(player.Class), player.ID, clip, loop, moving, worldPosition(position, 0), yaw, ghost)
					if !drawn {
						drawn = r.stylized.drawActorModelMotionTint("player", player.ID, clip, loop, moving, worldPosition(position, 0), yaw, ghost)
					}
				} else if enemy != nil {
					clip, loop := enemyAnimation(*enemy)
					yaw := float32(math.Atan2(float64(enemy.Aim.X-enemy.Position.X), float64(enemy.Aim.Y-enemy.Position.Y)))
					moving := enemy.Velocity.Length() > .1
					drawn = r.stylized.drawActorModelMotionTint(enemyModelName(enemy.Kind), enemy.ID, clip, loop, moving, worldPosition(position, 0), yaw, ghost)
				}
				if drawn {
					continue
				}
			}
			r.geometry.Draw(shape, worldPosition(position, .65), rl.Vector3{X: .8, Y: 1.2, Z: .8}, 0, ghost)
			ghost.A = uint8(float32(ghost.A) * .8)
			r.geometry.Draw(ShapeSphere, worldPosition(position, 1.45), rl.Vector3{X: .55, Y: .55, Z: .55}, 0, ghost)
		}
	}
}
