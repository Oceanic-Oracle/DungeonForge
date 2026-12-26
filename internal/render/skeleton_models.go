package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

func (r *Renderer) drawSkeletonModel(enemy protocol.EnemyState, tick uint64) {
	base := worldPosition(enemy.Position, summonHeight(enemy, tick))
	yaw := float32(math.Atan2(float64(enemy.Aim.X-enemy.Position.X), float64(enemy.Aim.Y-enemy.Position.Y)))
	if enemy.Dead {
		delete(r.attackStarted, enemy.ID)
		delete(r.geometry.walks, enemy.ID)
		r.drawSkeletonRemains(base, yaw)
		return
	}
	frame := float64(tick)
	if r.effects.snapshot.SwarmTick > 0 {
		frame = r.effects.snapshot.SwarmTick
	}
	r.geometry.walkFor(enemy.ID).sample(enemy.ID, frame, enemy.Position, enemy.Velocity, yaw, .155, 1.83, .14)
	reaction := enemyReaction(r.effects.snapshot, enemy)
	r.drawSkeletonBody(base, yaw, enemy, reaction)
	gear := rl.Vector3Add(base, reaction.weapon)
	head := rl.Vector3Add(base, reaction.head)
	base = rl.Vector3Add(base, reaction.shoulders)
	switch enemy.Kind {
	case protocol.SkeletonArcher:
		leather := color.RGBA{R: 90, G: 60, B: 45, A: 255}
		r.modelCube(base, yaw, 0, 1.02, .15, .2, .58, .08, leather)
		r.drawQuiver(base, yaw, leather)
		r.drawArcherBow(gear, yaw, enemy.State)
	case protocol.SkeletonCleric:
		r.modelCube(base, yaw, 0, .62, 0, .68, .7, .45, color.RGBA{R: 35, G: 115, B: 90, A: 255})
		r.modelCube(base, yaw, 0, 1.03, .18, .48, .5, .08, color.RGBA{R: 65, G: 155, B: 120, A: 255})
		r.geometry.Draw(ShapeSphere, modelPoint(base, yaw, 0, 1.12, .28), rl.Vector3{X: .22, Y: .22, Z: .22}, 0, color.RGBA{R: 100, G: 255, B: 180, A: 255})
		r.drawHealingStaff(gear, yaw, enemy.State == "heal", lichWardHeal(r.effects.snapshot, enemy))
	default:
		metal := color.RGBA{R: 105, G: 80, B: 65, A: 255}
		for _, side := range []float32{-.4, .4} {
			r.modelCube(base, yaw, side, 1.28, 0, .3, .24, .42, metal)
		}
		r.modelCube(head, yaw, 0, 1.83, -.02, .54, .13, .48, color.RGBA{R: 80, G: 65, B: 60, A: 255})
		r.modelCube(gear, yaw, -.52, 1.0, .08, .18, .85, .7, metal)
		r.modelCube(gear, yaw, -.52, 1.0, .18, .1, .32, .36, color.RGBA{R: 145, G: 105, B: 75, A: 255})
		progress := float32(0)
		attacking := enemy.State == "attack" || enemy.State == "stun_attack" || enemy.State == "lunge"
		if synced, ok := warriorSwingProgress(enemy, frame); ok {
			progress = synced
		} else if attacking {
			start, ok := r.attackStarted[enemy.ID]
			if !ok {
				start = time.Now()
				r.attackStarted[enemy.ID] = start
			}
			progress = float32(time.Since(start).Seconds()) / .65
		} else {
			delete(r.attackStarted, enemy.ID)
		}
		r.drawMeleeWeapon(gear, yaw, .48, progress, attacking, color.RGBA{R: 215, G: 210, B: 195, A: 255})
	}
}
func (r *Renderer) drawSkeletonBody(base rl.Vector3, yaw float32, enemy protocol.EnemyState, reaction bodyReaction) {
	bone := boneColor
	joint := color.RGBA{R: 180, G: 175, B: 155, A: 255}
	r.drawModelLegs(base, yaw, enemy.Velocity, enemy.ID, bone, .052)
	r.drawSkeletonArms(base, yaw, enemy.Velocity, enemy.ID, reaction)
	r.modelCube(base, yaw, 0, .68, 0, .4, .18, .25, joint)
	base = rl.Vector3Add(base, reaction.wave)
	head := rl.Vector3Add(base, reaction.head)
	shoulders := rl.Vector3Add(base, reaction.shoulders)
	// Shear the vertical axis of the spine cube. Its bottom stays at
	// the pelvis and its top follows the shoulder line.
	center := modelPoint(rl.Vector3Lerp(base, shoulders, .5), yaw, 0, 1.02, -.03)
	spine := modelTransform(center, v3(.12, .58, .12), yaw)
	spine.M4 += reaction.shoulders.X
	spine.M5 += reaction.shoulders.Y
	spine.M6 += reaction.shoulders.Z
	r.geometry.drawTransformed(ShapeCube, spine, r.modelTint(bone))
	for index := 0; index < 3; index++ {
		width := .6 - float32(index)*.07
		y := .88 + float32(index)*.16
		rib := rl.Vector3Lerp(base, shoulders, (y-.73)/.58)
		r.modelCube(rib, yaw, 0, y, .04, width, .08, .3, bone)
	}
	for _, side := range []float32{-.37, .37} {
		r.modelCube(shoulders, yaw, side, 1.29, 0, .17, .16, .17, joint)
	}
	base = head
	r.modelCube(base, yaw, 0, 1.56, 0, .48, .46, .44, bone)
	r.modelCube(base, yaw, 0, 1.34, .03, .36, .15, .38, joint)
	eyeColor := color.RGBA{R: 245, G: 85, B: 50, A: 255}
	if enemy.Kind == protocol.SkeletonArcher {
		eyeColor = color.RGBA{R: 245, G: 190, B: 65, A: 255}
	} else if enemy.Kind == protocol.SkeletonCleric {
		eyeColor = color.RGBA{R: 75, G: 245, B: 160, A: 255}
	}
	for _, side := range []float32{-.11, .11} {
		r.modelCube(base, yaw, side, 1.61, .232, .1, .13, .035, voxelDark)
		r.modelCube(base, yaw, side, 1.61, .255, .04, .05, .025, eyeColor)
	}
	r.modelCube(base, yaw, 0, 1.47, .235, .07, .09, .035, voxelDark)
	for _, side := range []float32{-.1, 0, .1} {
		r.modelCube(base, yaw, side, 1.35, .235, .055, .08, .03, color.RGBA{R: 235, G: 230, B: 205, A: 255})
	}
}
func (r *Renderer) drawSkeletonRemains(base rl.Vector3, yaw float32) {
	r.modelCube(base, yaw, .35, .18, .1, .48, .42, .44, boneColor)
	r.modelCube(base, yaw, .35, .18, .33, .1, .12, .035, voxelDark)
	for index := 0; index < 3; index++ {
		r.modelCube(base, yaw, -.25, .08, float32(index)*.17-.2, .65, .08, .1, boneColor)
	}
}
