package render

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) drawPlayerModel(player protocol.PlayerState, tick uint64) {
	base := worldPosition(player.Position, modelBob(player.Velocity, player.ID))
	yaw := float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y)))
	tint := classColor(player.Class)
	if player.Dead {
		tint = color.RGBA{R: 80, G: 82, B: 88, A: 255}
	}
	rl.DrawCircle3D(worldPosition(player.Position, .02), .65, rl.Vector3{X: 1}, 90, color.RGBA{R: 12, G: 13, B: 16, A: 180})
	switch player.Class {
	case protocol.Guardian:
		r.drawGuardianModel(base, yaw, tint, player)
	case protocol.Ranger:
		r.drawRangerModel(base, yaw, tint)
	case protocol.Cleric:
		r.drawClericModel(base, yaw, tint, player.DamageBuffUntil > float32(tick)/30)
	}
	if player.ShieldUntil > float32(tick)/30 {
		rl.DrawSphereWires(rl.Vector3Add(base, rl.Vector3{Y: 1}), 1.15, 8, 12, color.RGBA{R: 70, G: 190, B: 245, A: 170})
	}
	if player.RootedUntil > float32(tick)/30 {
		rl.DrawCircle3D(worldPosition(player.Position, .08), .9, rl.Vector3{X: 1}, 90, color.RGBA{R: 150, G: 80, B: 200, A: 255})
	}
	if player.StunnedUntil > float32(tick)/30 {
		rl.DrawCircle3D(rl.Vector3Add(base, rl.Vector3{Y: 2.05}), .45, rl.Vector3{X: 1}, 90, color.RGBA{R: 250, G: 200, B: 65, A: 255})
	}
}
func (r *Renderer) drawGuardianModel(base rl.Vector3, yaw float32, tint color.RGBA, player protocol.PlayerState) {
	metal := color.RGBA{R: 85, G: 115, B: 150, A: 255}
	darkMetal := color.RGBA{R: 45, G: 55, B: 70, A: 255}
	for _, side := range []float32{-.18, .18} {
		r.modelCube(base, yaw, side, .22, 0, .22, .35, .3, darkMetal)
		r.modelCube(base, yaw, side, .55, 0, .18, .45, .22, metal)
	}
	r.modelCube(base, yaw, 0, 1.03, 0, .8, .72, .5, tint)
	r.modelCube(base, yaw, 0, .76, .02, .84, .13, .53, color.RGBA{R: 160, G: 125, B: 65, A: 255})
	for _, side := range []float32{-.49, .49} {
		r.modelCube(base, yaw, side, 1.28, 0, .34, .28, .58, metal)
		r.modelCube(base, yaw, side, .96, 0, .18, .5, .22, darkMetal)
	}
	r.modelCube(base, yaw, 0, 1.6, 0, .56, .5, .52, metal)
	r.modelCube(base, yaw, 0, 1.65, .275, .48, .13, .035, voxelDark)
	r.modelCube(base, yaw, 0, 1.87, 0, .62, .12, .56, tint)
	shieldOffset := view.OrbitOffset(yaw, .68, .12)
	shieldPosition := rl.Vector3Add(base, rl.Vector3{X: shieldOffset.X, Y: .95, Z: shieldOffset.Y})
	r.geometry.Draw(ShapeCube, shieldPosition, rl.Vector3{X: .2, Y: 1.25, Z: .95}, yaw, color.RGBA{R: 105, G: 160, B: 215, A: 255})
	r.modelCube(base, yaw, .68, .95, .23, .12, .35, .55, color.RGBA{R: 190, G: 215, B: 235, A: 255})
	progress, attacking := r.guardianAttackProgress(player)
	r.drawMeleeWeapon(base, yaw, -.58, progress, attacking, color.RGBA{R: 225, G: 225, B: 230, A: 255})
}
func (r *Renderer) drawRangerModel(base rl.Vector3, yaw float32, tint color.RGBA) {
	leather := color.RGBA{R: 85, G: 65, B: 45, A: 255}
	skin := color.RGBA{R: 195, G: 150, B: 110, A: 255}
	for _, side := range []float32{-.17, .17} {
		r.modelCube(base, yaw, side, .25, 0, .18, .45, .22, leather)
		r.modelCube(base, yaw, side, .62, 0, .16, .4, .18, color.RGBA{R: 60, G: 90, B: 55, A: 255})
	}
	r.modelCube(base, yaw, 0, 1.05, 0, .66, .68, .42, tint)
	r.modelCube(base, yaw, 0, 1.02, -.245, .58, .78, .08, color.RGBA{R: 35, G: 100, B: 55, A: 255})
	r.modelCube(base, yaw, 0, .78, .02, .7, .12, .45, leather)
	for _, side := range []float32{-.4, .4} {
		r.modelCube(base, yaw, side, 1.02, 0, .16, .55, .18, leather)
	}
	r.drawHumanHead(base, yaw, skin)
	r.modelCube(base, yaw, 0, 1.83, -.04, .54, .22, .46, tint)
	r.modelCube(base, yaw, 0, 1.63, -.235, .5, .4, .08, tint)
	r.drawQuiver(base, yaw, leather)
	r.drawArcherBow(base, yaw, "")
}
func (r *Renderer) drawClericModel(base rl.Vector3, yaw float32, tint color.RGBA, active bool) {
	ivory := color.RGBA{R: 220, G: 215, B: 180, A: 255}
	skin := color.RGBA{R: 195, G: 150, B: 110, A: 255}
	r.modelCube(base, yaw, 0, .55, 0, .72, .85, .52, color.RGBA{R: 145, G: 115, B: 55, A: 255})
	r.modelCube(base, yaw, 0, 1.05, 0, .68, .62, .44, ivory)
	for _, side := range []float32{-.2, .2} {
		r.modelCube(base, yaw, side, 1.05, .235, .11, .7, .05, tint)
		r.modelCube(base, yaw, side*2, 1.03, 0, .17, .55, .2, ivory)
	}
	r.drawHumanHead(base, yaw, skin)
	r.modelCube(base, yaw, 0, 1.84, 0, .56, .12, .48, tint)
	r.modelCube(base, yaw, 0, 1.69, -.23, .52, .32, .08, ivory)
	r.geometry.Draw(ShapeSphere, modelPoint(base, yaw, 0, 1.12, .29), rl.Vector3{X: .2, Y: .2, Z: .2}, 0, color.RGBA{R: 110, G: 255, B: 190, A: 255})
	r.drawHealingStaff(base, yaw, active)
}
