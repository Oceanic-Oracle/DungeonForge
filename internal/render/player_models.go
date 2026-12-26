package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func (r *Renderer) drawPlayerModel(player protocol.PlayerState, tick uint64) {
	base := worldPosition(player.Position, 0)
	yaw := float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y)))
	frame := float64(tick)
	if r.effects.snapshot.SwarmTick > 0 {
		frame = r.effects.snapshot.SwarmTick
	}
	vel := player.Velocity
	if player.Dead || vel.Length() > 11 {
		vel = protocol.Vec2{}
	}
	stride := r.geometry.walkFor(player.ID)
	stride.sampleHero(player.ID, frame, player.Position, vel, yaw, player.Dead)
	stride.dash = r.effects.dashLean(player)
	tint := classColor(player.Class)
	if player.Dead {
		tint = color.RGBA{R: 80, G: 82, B: 88, A: 255}
	}
	rl.DrawCircle3D(worldPosition(player.Position, .02), .65, rl.Vector3{X: 1}, 90, color.RGBA{R: 12, G: 13, B: 16, A: 180})
	shift := stride.dash.apply(r.effects.playerReaction(player)).shoulders
	cast := cast46Pose{}
	if !r.ghost {
		cast = r.effects.actorCast46(player)
	}
	if player.Class != protocol.Guardian {
		if player.Class == protocol.Cleric && waveGesture(r.effects.snapshot, player.ID) > 0 {
			cast = cast46Pose{}
		}
		base, yaw = cast.root(base, yaw)
	}
	switch player.Class {
	case protocol.Guardian:
		r.drawGuardianModel(base, shift, yaw, tint, player)
	case protocol.Ranger:
		r.drawRangerModel(base, shift, yaw, tint, player.Velocity, player.ID, cast)
	case protocol.Cleric:
		player = clericCastPose(player, tick)
		progress := float32(0)
		if player.AttackPending && player.AttackDuration > 0 {
			progress = min(1, max(0, 1-player.AttackStateLeft/player.AttackDuration))
		}
		r.drawClericModel(base, shift, yaw, tint, progress, player.Velocity, player.ID, cast)
	}
	if player.RootedUntil > float32(tick)/30 {
		drawSnare(player.Position)
	}
	clock := protocol.Snapshot{Tick: tick}
	if r.effects.snapshot.Tick != 0 {
		clock = r.effects.snapshot
	}
	if !player.Dead && player.StunnedUntil > frameTime(clock) {
		stamp := r.effects.guardianStomp(player)
		at := rl.Vector3Add(base, v3(0, 2.18-stamp.dip, 0))
		drawStunStatus(at, swarmTime(clock), player.ID)
	}
}
func (r *Renderer) drawGuardianModel(base, shift rl.Vector3, yaw float32, tint color.RGBA, player protocol.PlayerState) {
	motion := r.effects.motion(player)
	yaw = motion.turn(yaw)
	progress, attacking := r.guardianAttackProgress(player)
	cleave := motion.weight()
	swinging := attacking && player.AttackPending && !player.Dead && cleave == 0
	var cut guardianCut
	if swinging {
		cut = swordArc(player.SwordStep, progress)
	}
	stamp := r.effects.guardianStomp(player)
	if r.ghost {
		stamp = guardianStomp{}
	}
	cast := cast46Pose{}
	if !r.ghost && stamp.weight == 0 && cleave == 0 {
		cast = r.effects.actorCast46(player)
	}
	base, yaw = cast.root(base, yaw)
	base.Y *= 1 - stamp.weight
	origin, aim := base, yaw
	var stampBody stompBody
	var bodyShift point3
	brace, _, _, _ := cast.stance()
	if brace > 0 {
		stampBody = cast.brace(stompVoxelLegs(player.Velocity, player.ID, .1), .07)
		bodyShift = stampBody.shift
	} else if stamp.weight > 0 {
		stampBody = stamp.body(origin, aim, stompVoxelLegs(player.Velocity, player.ID, .1), .07)
		bodyShift = rl.Vector3Transform(stampBody.shift, rl.MatrixRotateY(-aim))
	}
	base = rl.Vector3Add(rl.Vector3Add(origin, bodyShift), rl.Vector3Transform(cut.shift, rl.MatrixRotateY(-aim)))
	belt := base
	base = rl.Vector3Add(base, shift)
	// The old cut equations remain intact; carry the same body offset into
	// the independent swing-hand calculation to retain its grip/trajectory.
	shift = rl.Vector3Add(shift, bodyShift)
	yaw += cut.yaw
	headYaw := aim + .42*cut.yaw
	beltYaw := aim
	if w := r.geometry.walks[player.ID]; w != nil && w.hero && w.weight > 0 && brace == 0 && stamp.weight == 0 && !r.ghost {
		beltYaw = w.heading
	}
	if player.Velocity.Length() <= .1 {
		beltYaw += cut.hipYaw
	}
	a := &r.effects.aura
	if motion.heat > 0 && !r.ghost {
		for i, d := range []float32{-1, 1} {
			a.roots[i] = modelPoint(base, yaw, d*.49, 1.34, 0)
			a.roots[i+2] = modelPoint(base, yaw, d*.49, .92, .11)
			a.roots[i+6] = modelPoint(origin, aim, d*.19, .39, 0)
			a.roots[i+4] = modelPoint(base, yaw, 0, .87, d*.26)
		}
		a.ready = true
	}
	metal := color.RGBA{R: 85, G: 115, B: 150, A: 255}
	darkMetal := color.RGBA{R: 45, G: 55, B: 70, A: 255}
	if stamp.weight > 0 || brace > 0 {
		r.drawStompVoxelLegs(origin, aim, .1, darkMetal, stampBody)
		if motion.heat > 0 && !r.ghost {
			mat := modelTransform(origin, v3(1, 1, 1), aim)
			for i, leg := range stampBody.legs {
				a.roots[6+i] = rl.Vector3Transform(rl.Vector3Lerp(leg[0], leg[1], .68), mat)
			}
		}
	} else {
		r.drawModelLegs(origin, aim, player.Velocity, player.ID, darkMetal, .1)
	}
	castBase, castYaw := base, yaw
	if cast.weight > 0 {
		castBase.Y -= bodyShift.Y
		base = modelPoint(base, yaw, 0, 0, cast.k.lean*cast.weight)
		yaw += (cast.k.turn + .65*cast.bearing(yaw)) * cast.weight
		headYaw += cast.k.turn * cast.weight * .32
	}
	r.modelCube(base, yaw, 0, 1.03, 0, .8, .72, .5, tint)
	r.modelCube(belt, beltYaw, 0, .76, .02, .84, .13, .53, color.RGBA{R: 160, G: 125, B: 65, A: 255})
	for _, side := range []float32{-.49, .49} {
		r.modelCube(base, yaw, side, 1.28, 0, .34, .28, .58, metal)
		if cast.weight == 0 && (side > 0 || (cleave == 0 && !swinging)) {
			r.modelCube(base, yaw, side, .96, 0, .18, .5, .22, darkMetal)
		}
	}
	r.modelCube(base, headYaw, 0, 1.6, 0, .56, .5, .52, metal)
	r.modelCube(base, headYaw, 0, 1.65, .275, .48, .13, .035, voxelDark)
	r.modelCube(base, headYaw, 0, 1.87, 0, .62, .12, .56, tint)
	if cast.weight > 0 {
		r.drawVoxelCast46(castBase, castYaw, cast, protocol.Guardian, metal, darkMetal, player.ID, motion)
		return
	}
	shieldOffset := view.OrbitOffset(yaw, .68, .12)
	shieldPosition := rl.Vector3Add(base, rl.Vector3{X: shieldOffset.X, Y: .95, Z: shieldOffset.Y})
	if h := r.effects.shields[player.ID]; h != nil && !r.ghost {
		h.anchor = shieldPosition
	}
	r.geometry.Draw(ShapeCube, shieldPosition, rl.Vector3{X: .2, Y: 1.25, Z: .95}, yaw, color.RGBA{R: 105, G: 160, B: 215, A: 255})
	r.modelCube(base, yaw, .68, .95, .23, .12, .35, .55, color.RGBA{R: 190, G: 215, B: 235, A: 255})
	if cleave > 0 || swinging {
		mat := modelTransform(base, v3(1, 1, 1), yaw)
		var hand, axis, right point3
		if w := cleave; w > 0 {
			hand, axis = motion.grip(motion.age)
			hand = rl.Vector3Lerp(v3(-.58, .85, 0), hand, w)
			axis = rl.Vector3Normalize(rl.Vector3Lerp(v3(0, 1, 0), axis, w))
			hand = rl.Vector3Transform(hand, mat)
			axis = rl.Vector3Transform(axis, rl.MatrixRotateY(-yaw))
		} else {
			hand, axis, right = cut.voxelSwordPose(aim)
			hand = rl.Vector3Add(rl.Vector3Add(origin, shift), hand)
		}
		shoulder := rl.Vector3Transform(v3(-.49, 1.28, 0), mat)
		elbow := rl.Vector3Add(rl.Vector3Lerp(shoulder, hand, .47), v3(0, -.24, 0))
		rl.DrawCylinderEx(shoulder, elbow, .14, .12, 4, metal)
		if motion.heat > 0 && !r.ghost {
			a.roots[2] = rl.Vector3Lerp(elbow, hand, .55)
			a.roots[2].Y += .1
		}
		rl.DrawCylinderEx(elbow, hand, .12, .1, 4, darkMetal)
		if cleave == 0 {
			drawVoxelBlade(hand, axis, right, white, motion)
			return
		}
		tip := rl.Vector3Add(hand, rl.Vector3Scale(axis, 1.139+.992*config.AvatarReachBonus*motion.heat))
		rl.DrawCylinderEx(hand, tip, .084, .025, 5, white)
		motion.fire(rl.Vector3Add(hand, rl.Vector3Scale(axis, .147)), tip)
		motion.trail()
	} else {
		r.meleeBlade(base, yaw, -.58, progress, attacking && !player.Dead, white, motion)
	}
}
func (r *Renderer) drawRangerModel(base, shift rl.Vector3, yaw float32, tint color.RGBA, velocity protocol.Vec2, id protocol.EntityID, casts ...cast46Pose) {
	leather := color.RGBA{R: 85, G: 65, B: 45, A: 255}
	skin := color.RGBA{R: 195, G: 150, B: 110, A: 255}
	r.drawModelLegs(base, yaw, velocity, id, leather, .09)
	beltYaw := yaw
	if w := r.geometry.walks[id]; w != nil && w.hero && w.weight > 0 && !r.ghost {
		beltYaw = w.heading
	}
	r.modelCube(base, beltYaw, 0, .78, .02, .7, .12, .45, leather)
	base = rl.Vector3Add(base, shift)
	cast := firstCast46(casts)
	castBase, castYaw := base, yaw
	if cast.weight > 0 {
		base = modelPoint(base, yaw, 0, 0, cast.k.lean*cast.weight)
		yaw += (cast.k.turn + .65*cast.bearing(yaw)) * cast.weight
	}
	r.modelCube(base, yaw, 0, 1.05, 0, .66, .68, .42, tint)
	r.modelCube(base, yaw, 0, 1.02, -.245, .58, .78, .08, color.RGBA{R: 35, G: 100, B: 55, A: 255})
	for _, side := range []float32{-.4, .4} {
		if cast.weight <= 0 {
			r.modelCube(base, yaw, side, 1.02, 0, .16, .55, .18, leather)
		}
	}
	r.drawHumanHead(base, yaw, skin)
	r.modelCube(base, yaw, 0, 1.83, -.04, .54, .22, .46, tint)
	r.modelCube(base, yaw, 0, 1.63, -.235, .5, .4, .08, tint)
	r.drawQuiver(base, yaw, leather)
	if cast.weight > 0 {
		r.drawVoxelCast46(castBase, castYaw, cast, protocol.Ranger, leather, skin, id, bladeMotion{})
		return
	}
	r.drawArcherBow(base, yaw, "")
}
func (r *Renderer) drawClericModel(base, shift rl.Vector3, yaw float32, tint color.RGBA, progress float32, velocity protocol.Vec2, id protocol.EntityID, casts ...cast46Pose) {
	ivory := color.RGBA{R: 220, G: 215, B: 180, A: 255}
	skin := color.RGBA{R: 195, G: 150, B: 110, A: 255}
	r.drawModelLegs(base, yaw, velocity, id, color.RGBA{R: 90, G: 75, B: 55, A: 255}, .08)
	beltYaw := yaw
	if w := r.geometry.walks[id]; w != nil && w.hero && w.weight > 0 && !r.ghost {
		beltYaw = w.heading
	}
	r.modelCube(base, beltYaw, 0, .55, 0, .72, .85, .52, color.RGBA{R: 145, G: 115, B: 55, A: 255})
	turn, lean := clericBodyMotion(progress, velocity.Length() > .1)
	base = rl.Vector3Add(base, shift)
	cast := firstCast46(casts)
	if progress > 0 || waveGesture(r.effects.snapshot, id) > 0 {
		cast = cast46Pose{}
	}
	if cast.weight > 0 {
		lean += cast.k.lean * cast.weight
		turn -= (cast.k.turn + .65*cast.bearing(yaw)) * cast.weight
	}
	body := modelPoint(base, yaw, 0, 0, .54*lean)
	r.modelCube(body, yaw-turn, 0, 1.05, 0, .68, .62, .44, ivory)
	for _, side := range []float32{-.2, .2} {
		r.modelCube(body, yaw-turn, side, 1.05, .235, .11, .7, .05, tint)
		if cast.weight <= 0 {
			r.modelCube(body, yaw-turn, side*2, 1.03, 0, .17, .55, .2, ivory)
		}
	}
	r.drawHumanHead(base, yaw, skin)
	r.modelCube(body, yaw, 0, 1.84, 0, .56, .12, .48, tint)
	r.modelCube(body, yaw, 0, 1.69, -.23, .52, .32, .08, ivory)
	r.geometry.Draw(ShapeSphere, modelPoint(body, yaw-turn, 0, 1.12, .29), rl.Vector3{X: .2, Y: .2, Z: .2}, 0, color.RGBA{R: 110, G: 255, B: 190, A: 255})
	if cast.weight > 0 {
		r.drawVoxelCast46(base, yaw, cast, protocol.Cleric, ivory, skin, id, bladeMotion{})
		return
	}
	g := waveGesture(r.effects.snapshot, id)
	base.Y += .24 * g
	if g > 0 {
		r.geometry.Draw(ShapeSphere, modelPoint(base, yaw, .55, 1.08, 0), v3(.21, .22, .21), 0, skin)
		gleam(modelPoint(base, yaw, .55, 1.9, 0), .55*g, rgb(0xffedb5))
	}
	if progress > 0 && g == 0 {
		weight := swingEase(progress/.46) * (1 - clericRecovery(progress))
		grip := modelPoint(base, yaw, .48, 1+.12*weight, .14+.41*weight)
		rl.DrawCylinderEx(modelPoint(body, yaw-turn, .4, 1.28, 0), grip, .1, .085, 5, ivory)
		r.castStaff(base, yaw, weight)
	} else {
		r.drawHealingStaff(base, yaw, false)
	}
}
