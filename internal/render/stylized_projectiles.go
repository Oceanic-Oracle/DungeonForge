package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (s *StylizedScene) DrawProjectile(projectile protocol.ProjectileState) bool {
	height := projectile.Height
	if height <= 0 {
		height = .65
	}
	center := worldPosition(projectile.Position, height)
	direction := projectile.Velocity.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	yaw := float32(math.Atan2(float64(direction.X), float64(direction.Y)))
	if projectile.Kind == protocol.Bolt {
		s.drawHolyBolt(projectile, center, direction)
		return true
	}
	if projectile.Kind != protocol.Arrow && projectile.Kind != protocol.PowerArrow {
		return false
	}
	tint := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	if rig := s.cryptActors["ranger"]; rig != nil && !projectile.Hostile && projectile.Kind == protocol.Arrow {
		if !s.shadowPass {
			s.setFloat("actorLight", 1)
			s.setInt("useNormalMap", 0)
			s.setFloat("specularStrength", .65)
			defer s.setFloat("actorLight", 0)
		}
		s.drawSculpture(rig.parts[rangerArrowPart], rangerArrowTransform(center, direction, yaw), tint)
		return true
	}
	scale := float32(1)
	if projectile.Hostile {
		tint = color.RGBA{R: 255, G: 185, B: 155, A: 255}
	}
	if projectile.Kind == protocol.PowerArrow {
		tint = color.RGBA{R: 115, G: 255, B: 220, A: 255}
		scale = 1.35
		s.drawPowerArrowTrail(center, direction, tint)
	}
	return s.drawModel("arrow", center, rl.Vector3{X: scale, Y: scale, Z: scale}, yaw, tint)
}

// The projectile tracks the tip. The shared mesh starts at the nock.
func rangerArrowTransform(tip point3, direction protocol.Vec2, yaw float32) rl.Matrix {
	nock := rl.Vector3Subtract(tip, worldPosition(direction.Mul(view.RangerArrowLength), 0))
	return modelTransform(nock, v3(1, 1, 1), yaw)
}

func (s *StylizedScene) drawPowerArrowTrail(center rl.Vector3, direction protocol.Vec2, tint color.RGBA) {
	trailDirection := worldPosition(direction.Mul(-1), 0)
	for index := 1; index <= 5; index++ {
		position := rl.Vector3Add(center, rl.Vector3Scale(trailDirection, float32(index)*.2))
		ghost := tint
		ghost.A = uint8(125 - index*18)
		rl.DrawSphereEx(position, .16-float32(index)*.018, 8, 10, ghost)
	}
}

func (s *StylizedScene) drawHolyBolt(projectile protocol.ProjectileState, center rl.Vector3, direction protocol.Vec2) {
	core := color.RGBA{R: 255, G: 225, B: 135, A: 255}
	glow := color.RGBA{R: 255, G: 180, B: 65, A: 105}
	if projectile.Hostile {
		core = color.RGBA{R: 150, G: 255, B: 200, A: 255}
		glow = color.RGBA{R: 55, G: 220, B: 145, A: 105}
	}
	pulse := 1 + float32(math.Sin(float64(s.time*14+float32(projectile.ID))))*.12
	rl.DrawSphereEx(center, .13*pulse, 12, 16, core)
	rl.DrawSphereEx(center, .23*pulse, 10, 12, glow)
	s.draw(styledTorus, materialStone, center, rl.Vector3{X: .75 * pulse, Y: .75 * pulse, Z: .75 * pulse}, s.time*3, glow)
	trailDirection := worldPosition(direction.Mul(-1), 0)
	for index := 1; index <= 5; index++ {
		distance := float32(index) * .16
		if distance > projectile.Position.Sub(projectile.SpawnPosition).Dot(direction) {
			break
		}
		position := rl.Vector3Add(center, rl.Vector3Scale(trailDirection, distance))
		position.Y += float32(math.Sin(float64(s.time*9+float32(index)))) * .025
		ghost := glow
		ghost.A = uint8(105 - index*16)
		rl.DrawSphereEx(position, .105-float32(index)*.012, 8, 10, ghost)
	}
}
