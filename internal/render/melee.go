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
	forward := rl.Vector3{X: float32(math.Sin(float64(yaw))), Z: float32(math.Cos(float64(yaw)))}
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	hilt := rl.Vector3Add(position, rl.Vector3Add(rl.Vector3Scale(right, side), rl.Vector3{Y: .85}))
	direction := rl.Vector3{Y: 1}
	if attacking {
		angle := view.MeleeSwing(progress)
		direction = rl.Vector3Add(rl.Vector3Scale(rl.Vector3{Y: 1}, float32(math.Cos(float64(angle)))), rl.Vector3Scale(forward, float32(math.Sin(float64(angle)))))
	}
	tip := rl.Vector3Add(hilt, rl.Vector3Scale(direction, 1.25))
	rl.DrawCylinderEx(hilt, tip, .075, .035, 6, tint)
	rl.DrawCylinderEx(rl.Vector3Add(hilt, rl.Vector3Scale(right, -.2)), rl.Vector3Add(hilt, rl.Vector3Scale(right, .2)), .045, .045, 6, color.RGBA{R: 110, G: 85, B: 55, A: 255})
	rl.DrawCylinderEx(hilt, rl.Vector3Add(hilt, rl.Vector3Scale(direction, -.22)), .065, .065, 6, color.RGBA{R: 80, G: 55, B: 40, A: 255})
}

func (r *Renderer) guardianAttackProgress(player protocol.PlayerState) (float32, bool) {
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
	progress := float32(time.Since(start).Seconds()) / .32
	if progress >= 1 {
		delete(r.playerAttackStarted, player.ID)
		return 1, false
	}
	return progress, true
}
