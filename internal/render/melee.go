package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

func (r *Renderer) drawMeleeWeapon(position rl.Vector3, yaw, side, progress float32, attacking bool, tint color.RGBA) {
	r.meleeBlade(position, yaw, side, progress, attacking, tint, bladeMotion{})
}
func (r *Renderer) meleeBlade(position rl.Vector3, yaw, side, progress float32, attacking bool, tint color.RGBA, motion bladeMotion) {
	forward := rl.Vector3{X: float32(math.Sin(float64(yaw))), Z: float32(math.Cos(float64(yaw)))}
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	hilt := rl.Vector3Add(position, rl.Vector3Add(rl.Vector3Scale(right, side), rl.Vector3{Y: .85}))
	direction := rl.Vector3{Y: 1}
	if attacking {
		hilt = rl.Vector3Add(hilt, rl.Vector3Scale(forward, view.AttackLunge(progress)))
		angle := view.MeleeSwing(progress)
		direction = rl.Vector3Add(rl.Vector3Scale(rl.Vector3{Y: 1}, float32(math.Cos(float64(angle)))), rl.Vector3Scale(forward, float32(math.Sin(float64(angle)))))
		if motion.heat == 0 && progress > .3 && progress < .78 {
			for index := 1; index <= 3; index++ {
				previous := progress - float32(index)*.045
				trailAngle := view.MeleeSwing(previous)
				trailDirection := rl.Vector3Add(rl.Vector3Scale(rl.Vector3{Y: 1}, float32(math.Cos(float64(trailAngle)))), rl.Vector3Scale(forward, float32(math.Sin(float64(trailAngle)))))
				ghost := tint
				ghost.A = uint8(70 - index*15)
				rl.DrawCylinderEx(hilt, rl.Vector3Add(hilt, rl.Vector3Scale(trailDirection, 1.25)), .09, .025, 4, ghost)
			}
		}
	}
	drawVoxelBlade(hilt, direction, right, tint, motion)
}

func drawVoxelBlade(hilt, direction, right point3, tint color.RGBA, motion bladeMotion) {
	tip := rl.Vector3Add(hilt, rl.Vector3Scale(direction, 1.25+1.1*config.AvatarReachBonus*motion.heat))
	motion.fire(rl.Vector3Add(hilt, rl.Vector3Scale(direction, .15)), tip)
	rl.DrawCylinderEx(hilt, tip, .075, .035, 6, tint)
	rl.DrawCylinderEx(rl.Vector3Add(hilt, rl.Vector3Scale(right, -.2)), rl.Vector3Add(hilt, rl.Vector3Scale(right, .2)), .045, .045, 6, color.RGBA{R: 110, G: 85, B: 55, A: 255})
	rl.DrawCylinderEx(hilt, rl.Vector3Add(hilt, rl.Vector3Scale(direction, -.22)), .065, .065, 6, color.RGBA{R: 80, G: 55, B: 40, A: 255})
}

func (r *Renderer) guardianAttackProgress(player protocol.PlayerState) (float32, bool) {
	if player.AttackPending && player.AttackDuration > 0 {
		return swordTempo(1 - player.AttackStateLeft/player.AttackDuration), true
	}
	if player.AttackCooldown <= 0 {
		delete(r.playerAttackStarted, player.ID)
		return 0, false
	}
	cooldown := config.Classes[protocol.Guardian].AttackCooldown
	start, ok := r.playerAttackStarted[player.ID]
	if !ok && player.AttackCooldown >= cooldown-.12 {
		start = time.Now()
		r.playerAttackStarted[player.ID] = start
		ok = true
	}
	if !ok {
		return 0, false
	}
	progress := float32(time.Since(start).Seconds()) / .6
	if progress >= 1 {
		delete(r.playerAttackStarted, player.ID)
		return 1, false
	}
	return progress, true
}
