package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (s *StylizedScene) DrawPlayer(player protocol.PlayerState, tick uint64) {
	dash := s.effects.dashLean(player)
	s.reaction = dash.apply(s.effects.playerReaction(player))
	player = clericCastPose(player, tick)
	base := worldPosition(player.Position, 0)
	yaw := float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y)))
	tint := classColor(player.Class)
	if player.Dead {
		tint = color.RGBA{R: 75, G: 77, B: 82, A: 255}
	}
	s.ward = nil
	if s.effects != nil && player.Class == protocol.Guardian {
		s.ward = s.effects.shields[player.ID]
	}
	s.blade = s.effects.motion(player)
	s.gesture = 0
	if s.effects != nil && !player.Dead && player.Class == protocol.Cleric {
		s.gesture = waveGesture(s.effects.snapshot, player.ID)
	}
	modelName := string(player.Class)
	clip, loop := playerAnimation(player)
	if s.actorPoses[player.ID] == nil {
		s.actorPoses[player.ID] = &actorPose{}
	}
	pose := s.actorPoses[player.ID]
	vel := player.Velocity
	if player.Dead || vel.Length() > 11 {
		vel = protocol.Vec2{}
	}
	frame := float64(tick)
	if s.effects != nil && s.effects.snapshot.SwarmTick > 0 {
		frame = s.effects.snapshot.SwarmTick
	}
	pose.syncAttack(player)
	pose.stomp = s.effects.guardianStomp(player)
	pose.cast = cast46Pose{}
	if s.effects != nil && pose.stomp.weight == 0 && s.blade.weight() == 0 && s.gesture == 0 {
		pose.cast = s.effects.actorCast46(player)
	}
	base, yaw = pose.cast.root(base, yaw)
	pose.walk.sampleHero(player.ID, frame, player.Position, vel, float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y))), player.Dead)
	pose.walk.dash = dash
	pose.head = rl.Vector3Add(base, v3(0, 2.18-pose.stomp.dip, 0))
	moving := player.Velocity.Length() > .1
	if !s.drawActorModelMotion(modelName, player.ID, clip, loop, moving, base, yaw) && !s.drawActorModelMotion("player", player.ID, clip, loop, moving, base, yaw) {
		switch player.Class {
		case protocol.Guardian:
			s.drawStyledGuardian(base, yaw, tint, player)
		case protocol.Ranger:
			s.drawStyledRanger(base, yaw, tint, player)
		default:
			s.drawStyledCleric(base, yaw, tint, player)
		}
	}
	if s.shadowPass {
		return
	}
	if player.RootedUntil > float32(tick)/30 {
		drawSnare(player.Position)
	}
	clock := protocol.Snapshot{Tick: tick}
	if s.effects != nil && s.effects.snapshot.Tick != 0 {
		clock = s.effects.snapshot
	}
	if !player.Dead && player.StunnedUntil > frameTime(clock) {
		drawStunStatus(pose.head, swarmTime(clock), player.ID)
	}
}

func (s *StylizedScene) styledLegs(base rl.Vector3, yaw float32, velocity protocol.Vec2, id protocol.EntityID, material styledMaterial, tint color.RGBA, width float32) {
	var w *groundWalk
	if a := s.actorPoses[id]; a != nil {
		w = &a.walk
	}
	mat := modelTransform(base, v3(1, 1, 1), yaw)
	for i := 0; i < 2; i++ {
		hip, knee, foot, bootYaw := blockLeg(w, base, yaw, i, width)
		hip, knee, foot = rl.Vector3Transform(hip, mat), rl.Vector3Transform(knee, mat), rl.Vector3Transform(foot, mat)
		s.segment(hip, knee, width*1.8, material, tint)
		s.segment(knee, foot, width*1.55, material, tint)
		if material == materialMetal {
			s.draw(styledSphere, material, knee, v3(.25, .22, .18), bootYaw, rgb(0x7e97b0))
		}
		s.draw(styledBlock, materialLeather, foot, v3(width*2.4, width*1.4, width*3.8), bootYaw, styledWood)
	}
}

func (s *StylizedScene) drawStyledGuardian(base rl.Vector3, yaw float32, tint color.RGBA, player protocol.PlayerState) {
	darkMetal := color.RGBA{R: 38, G: 48, B: 64, A: 255}
	steel := color.RGBA{R: 126, G: 151, B: 176, A: 255}
	gold := color.RGBA{R: 190, G: 145, B: 65, A: 255}
	s.draw(styledCape, materialCloth, base, rl.Vector3{X: .95, Y: 1, Z: 1}, yaw, color.RGBA{R: 30, G: 55, B: 92, A: 255})
	stamp := s.effects.guardianStomp(player)
	if stamp.weight > 0 {
		body := stamp.body(base, yaw, stompVoxelLegs(player.Velocity, player.ID, .12), .084)
		mat := modelTransform(base, v3(1, 1, 1), yaw)
		for _, leg := range body.legs {
			hip, knee, foot := rl.Vector3Transform(leg[0], mat), rl.Vector3Transform(leg[1], mat), rl.Vector3Transform(leg[2], mat)
			s.segment(hip, knee, .216, materialMetal, darkMetal)
			s.segment(knee, foot, .186, materialMetal, darkMetal)
			s.draw(styledSphere, materialMetal, knee, v3(.25, .22, .18), yaw, steel)
			s.draw(styledBlock, materialLeather, foot, v3(.288, .168, .456), yaw, styledWood)
		}
		base = rl.Vector3Add(base, rl.Vector3Transform(body.shift, rl.MatrixRotateY(-yaw)))
	} else {
		s.styledLegs(base, yaw, player.Velocity, player.ID, materialMetal, darkMetal, .12)
	}
	base = rl.Vector3Add(base, s.reaction.shoulders)
	s.draw(styledCylinder, materialMetal, modelPoint(base, yaw, 0, 1.04, 0), rl.Vector3{X: .9, Y: .68, Z: .62}, yaw, tint)
	s.draw(styledSphere, materialMetal, modelPoint(base, yaw, 0, 1.14, .24), rl.Vector3{X: .72, Y: .5, Z: .26}, yaw, steel)
	s.segment(modelPoint(base, yaw, 0, .91, .38), modelPoint(base, yaw, 0, 1.34, .32), .055, materialMetal, gold)
	s.draw(styledTorus, materialMetal, modelPoint(base, yaw, 0, .78, 0), rl.Vector3{X: 1.12, Y: .65, Z: .9}, yaw, gold)
	s.draw(styledTorus, materialMetal, modelPoint(base, yaw, 0, 1.39, 0), rl.Vector3{X: .85, Y: .55, Z: .72}, yaw, darkMetal)
	for _, side := range []float32{-.5, .5} {
		s.draw(styledSphere, materialMetal, modelPoint(base, yaw, side, 1.32, -.01), rl.Vector3{X: .5, Y: .3, Z: .58}, yaw, steel)
		s.draw(styledBlock, materialMetal, modelPoint(base, yaw, side, 1.42, -.01), rl.Vector3{X: .42, Y: .1, Z: .5}, yaw, gold)
		s.draw(styledCone, materialMetal, modelPoint(base, yaw, side*1.12, 1.58, -.02), rl.Vector3{X: .13, Y: .3, Z: .13}, yaw, gold)
		s.segment(modelPoint(base, yaw, side, 1.18, 0), modelPoint(base, yaw, side, .84, .08), .2, materialMetal, darkMetal)
		s.draw(styledSphere, materialMetal, modelPoint(base, yaw, side, .84, .08), rl.Vector3{X: .23, Y: .25, Z: .24}, yaw, steel)
	}
	s.draw(styledSphere, materialMetal, modelPoint(base, yaw, 0, 1.64, 0), rl.Vector3{X: .58, Y: .61, Z: .56}, yaw, steel)
	for _, side := range []float32{-.23, .23} {
		s.draw(styledBlock, materialMetal, modelPoint(base, yaw, side, 1.51, .16), rl.Vector3{X: .1, Y: .32, Z: .2}, yaw, gold)
	}
	s.draw(styledBlock, materialMetal, modelPoint(base, yaw, 0, 1.64, .29), rl.Vector3{X: .46, Y: .1, Z: .045}, yaw, darkMetal)
	s.draw(styledCone, materialCloth, modelPoint(base, yaw, 0, 2.02, -.05), rl.Vector3{X: .18, Y: .4, Z: .18}, yaw, tint)
	shieldPosition := modelPoint(base, yaw, .68, 1.01, .15)
	if s.ward != nil && !s.shadowPass {
		s.ward.anchor = shieldPosition
	}
	s.draw(styledShield, materialMetal, shieldPosition, rl.Vector3{X: 1.04, Y: 1.08, Z: 1}, yaw, gold)
	s.draw(styledShield, materialMetal, modelPoint(base, yaw, .68, 1.01, .22), rl.Vector3{X: .9, Y: .94, Z: 1}, yaw, tint)
	s.draw(styledSphere, materialMetal, modelPoint(base, yaw, .68, 1.05, .31), rl.Vector3{X: .19, Y: .19, Z: .09}, yaw, gold)
	progress := 1 - player.AttackCooldown/config.Classes[protocol.Guardian].AttackCooldown
	if player.AttackPending && player.AttackDuration > 0 {
		progress = swordTempo(1 - player.AttackStateLeft/player.AttackDuration)
	}
	attacking := player.AttackCooldown > 0 && progress >= 0 && progress <= 1
	s.drawStyledSword(base, yaw, -.62, progress, attacking)
}

func (s *StylizedScene) drawStyledRanger(base rl.Vector3, yaw float32, tint color.RGBA, player protocol.PlayerState) {
	leather := color.RGBA{R: 82, G: 57, B: 40, A: 255}
	darkLeather := color.RGBA{R: 45, G: 34, B: 28, A: 255}
	skin := color.RGBA{R: 198, G: 151, B: 110, A: 255}
	brass := color.RGBA{R: 176, G: 137, B: 65, A: 255}
	s.draw(styledCape, materialCloth, base, rl.Vector3{X: .95, Y: .96, Z: 1}, yaw, color.RGBA{R: 28, G: 78, B: 48, A: 255})
	s.styledLegs(base, yaw, player.Velocity, player.ID, materialLeather, darkLeather, .1)
	base = rl.Vector3Add(base, s.reaction.shoulders)
	s.draw(styledCone, materialCloth, modelPoint(base, yaw, 0, .94, -.08), rl.Vector3{X: .78, Y: 1, Z: .6}, yaw, tint)
	s.draw(styledCylinder, materialLeather, modelPoint(base, yaw, 0, 1.13, .03), rl.Vector3{X: .63, Y: .55, Z: .46}, yaw, leather)
	s.segment(modelPoint(base, yaw, -.29, 1.36, .25), modelPoint(base, yaw, .27, .86, .26), .07, materialLeather, darkLeather)
	s.draw(styledSphere, materialMetal, modelPoint(base, yaw, 0, .82, .28), rl.Vector3{X: .15, Y: .13, Z: .07}, yaw, brass)
	for _, side := range []float32{-.37, .37} {
		s.draw(styledSphere, materialLeather, modelPoint(base, yaw, side, 1.3, -.02), rl.Vector3{X: .28, Y: .19, Z: .35}, yaw, leather)
		s.segment(modelPoint(base, yaw, side, 1.24, 0), modelPoint(base, yaw, side, .88, .2), .15, materialLeather, leather)
		s.draw(styledCylinder, materialLeather, modelPoint(base, yaw, side, .94, .16), rl.Vector3{X: .19, Y: .24, Z: .2}, yaw, darkLeather)
	}
	s.draw(styledSphere, materialSkin, modelPoint(base, yaw, 0, 1.61, .04), rl.Vector3{X: .43, Y: .48, Z: .42}, yaw, skin)
	s.draw(styledSphere, materialCloth, modelPoint(base, yaw, 0, 1.66, -.13), rl.Vector3{X: .58, Y: .59, Z: .5}, yaw, tint)
	s.draw(styledCone, materialCloth, modelPoint(base, yaw, 0, 1.9, -.16), rl.Vector3{X: .42, Y: .45, Z: .42}, yaw, tint)
	s.draw(styledBlock, materialLeather, modelPoint(base, yaw, 0, 1.49, .23), rl.Vector3{X: .3, Y: .12, Z: .05}, yaw, darkLeather)
	s.segment(modelPoint(base, yaw, -.24, .77, -.27), modelPoint(base, yaw, -.24, 1.47, -.27), .24, materialLeather, leather)
	for index := -1; index <= 1; index++ {
		start := modelPoint(base, yaw, -.24+float32(index)*.055, 1.35, -.27)
		s.segment(start, rl.Vector3Add(start, rl.Vector3{Y: .38}), .025, materialWood, styledWood)
	}
	s.drawStyledBow(base, yaw, materialWood, styledWood)
}

func (s *StylizedScene) drawStyledCleric(base rl.Vector3, yaw float32, tint color.RGBA, player protocol.PlayerState) {
	ivory := color.RGBA{R: 218, G: 211, B: 184, A: 255}
	skin := color.RGBA{R: 198, G: 151, B: 110, A: 255}
	gold := color.RGBA{R: 196, G: 151, B: 67, A: 255}
	s.draw(styledCape, materialCloth, base, rl.Vector3{X: 1.08, Y: 1.04, Z: 1}, yaw, color.RGBA{R: 82, G: 48, B: 92, A: 255})
	s.styledLegs(base, yaw, player.Velocity, player.ID, materialLeather, styledWood, .08)
	s.draw(styledCone, materialCloth, modelPoint(base, yaw, 0, .62, 0), rl.Vector3{X: .9, Y: 1.14, Z: .74}, yaw, ivory)
	s.draw(styledTorus, materialCloth, modelPoint(base, yaw, 0, .15, 0), rl.Vector3{X: 1.45, Y: .65, Z: 1.3}, yaw, gold)
	base = rl.Vector3Add(base, s.reaction.shoulders)
	s.draw(styledCylinder, materialCloth, modelPoint(base, yaw, 0, 1.08, 0), rl.Vector3{X: .66, Y: .58, Z: .48}, yaw, ivory)
	s.draw(styledSphere, materialCloth, modelPoint(base, yaw, 0, 1.32, -.02), rl.Vector3{X: .82, Y: .22, Z: .56}, yaw, tint)
	for _, side := range []float32{-.2, .2} {
		s.segment(modelPoint(base, yaw, side, .74, .31), modelPoint(base, yaw, side, 1.33, .25), .09, materialCloth, gold)
	}
	s.draw(styledSphere, materialSkin, modelPoint(base, yaw, 0, 1.6, .03), rl.Vector3{X: .43, Y: .47, Z: .42}, yaw, skin)
	s.draw(styledTorus, materialCloth, modelPoint(base, yaw, 0, 1.76, 0), rl.Vector3{X: .78, Y: .58, Z: .78}, yaw, tint)
	s.draw(styledTorus, materialMetal, modelPoint(base, yaw, 0, 1.69, .02), rl.Vector3{X: .65, Y: .45, Z: .65}, yaw, gold)
	s.draw(styledSphere, materialStone, modelPoint(base, yaw, 0, 1.84, .2), rl.Vector3{X: .12, Y: .15, Z: .08}, yaw, color.RGBA{R: 90, G: 220, B: 180, A: 255})
	s.draw(styledBlock, materialLeather, modelPoint(base, yaw, -.43, 1.02, .22), rl.Vector3{X: .38, Y: .46, Z: .13}, yaw, color.RGBA{R: 75, G: 42, B: 35, A: 255})
	s.draw(styledBlock, materialCloth, modelPoint(base, yaw, -.43, 1.02, .3), rl.Vector3{X: .3, Y: .38, Z: .025}, yaw, ivory)
	s.drawStyledStaff(base, yaw, player.AttackPending)
}

func (s *StylizedScene) drawStyledSword(base rl.Vector3, yaw, side, progress float32, attacking bool) {
	forward := rl.Vector3{X: float32(math.Sin(float64(yaw))), Z: float32(math.Cos(float64(yaw)))}
	right := rl.Vector3{X: float32(math.Cos(float64(yaw))), Z: -float32(math.Sin(float64(yaw)))}
	hilt := rl.Vector3Add(base, rl.Vector3Add(rl.Vector3Scale(right, side), rl.Vector3{Y: .86}))
	direction := rl.Vector3{Y: 1}
	if attacking {
		hilt = rl.Vector3Add(hilt, rl.Vector3Scale(forward, view.AttackLunge(progress)))
		angle := view.MeleeSwing(progress)
		direction = rl.Vector3Add(rl.Vector3Scale(rl.Vector3{Y: 1}, float32(math.Cos(float64(angle)))), rl.Vector3Scale(forward, float32(math.Sin(float64(angle)))))
	}
	tip := rl.Vector3Add(hilt, rl.Vector3Scale(direction, 1.3))
	steel := color.RGBA{R: 211, G: 220, B: 228, A: 255}
	gold := color.RGBA{R: 181, G: 137, B: 59, A: 255}
	s.segmentMesh(styledBlade, hilt, tip, .22, materialMetal, steel)
	s.segment(rl.Vector3Add(hilt, rl.Vector3Scale(right, -.24)), rl.Vector3Add(hilt, rl.Vector3Scale(right, .24)), .075, materialMetal, gold)
	s.segment(hilt, rl.Vector3Add(hilt, rl.Vector3Scale(direction, -.24)), .1, materialLeather, styledWood)
	s.draw(styledSphere, materialMetal, rl.Vector3Add(hilt, rl.Vector3Scale(direction, -.27)), rl.Vector3{X: .14, Y: .14, Z: .14}, 0, gold)
}

func (s *StylizedScene) drawStyledBow(base rl.Vector3, yaw float32, material styledMaterial, tint color.RGBA) {
	upper := modelPoint(base, yaw, -.54, 1.53, .2)
	upperMiddle := modelPoint(base, yaw, -.67, 1.28, .34)
	lowerMiddle := modelPoint(base, yaw, -.67, .76, .34)
	lower := modelPoint(base, yaw, -.54, .51, .2)
	s.segment(upper, upperMiddle, .065, material, tint)
	s.segment(upperMiddle, lowerMiddle, .075, material, tint)
	s.segment(lowerMiddle, lower, .065, material, tint)
	s.segment(upper, lower, .018, materialCloth, color.RGBA{R: 198, G: 190, B: 162, A: 255})
	s.draw(styledCylinder, materialLeather, lowerMiddle, rl.Vector3{X: .12, Y: .25, Z: .12}, yaw, styledWood)
}

func (s *StylizedScene) drawStyledStaff(base rl.Vector3, yaw float32, active bool) {
	bottom := modelPoint(base, yaw, .52, .12, .1)
	top := modelPoint(base, yaw, .52, 1.78, .1)
	gold := color.RGBA{R: 188, G: 145, B: 64, A: 255}
	s.segment(bottom, top, .09, materialWood, styledWood)
	for _, y := range []float32{.3, 1.42, 1.68} {
		s.draw(styledTorus, materialMetal, modelPoint(base, yaw, .52, y, .1), rl.Vector3{X: .42, Y: .35, Z: .42}, yaw, gold)
	}
	glow := color.RGBA{R: 90, G: 210, B: 170, A: 255}
	if active {
		glow = color.RGBA{R: 145, G: 245, B: 205, A: 255}
	}
	s.draw(styledTorus, materialMetal, top, rl.Vector3{X: .78, Y: .78, Z: .78}, yaw, gold)
	for _, side := range []float32{-1, 1} {
		s.segment(modelPoint(base, yaw, .52+side*.18, 1.62, .1), modelPoint(base, yaw, .52+side*.23, 1.96, .1), .045, materialMetal, gold)
	}
	s.draw(styledSphere, materialStone, top, rl.Vector3{X: .28, Y: .32, Z: .28}, 0, glow)
}

func (s *StylizedScene) DrawEnemy(enemy protocol.EnemyState, snapshot protocol.Snapshot) {
	s.reaction = enemyReaction(snapshot, enemy)
	tick := snapshot.Tick
	base := worldPosition(enemy.Position, summonHeight(enemy, tick))
	yaw := float32(math.Atan2(float64(enemy.Aim.X-enemy.Position.X), float64(enemy.Aim.Y-enemy.Position.Y)))
	s.fireRoots = bodyFireRoots(base, yaw)
	clip, loop := enemyAnimation(enemy)
	if s.actorPoses[enemy.ID] == nil {
		s.actorPoses[enemy.ID] = &actorPose{}
	}
	pose := s.actorPoses[enemy.ID]
	vel := enemy.Velocity
	if enemy.Dead || enemy.State == protocol.Emerging {
		vel = protocol.Vec2{}
	}
	pose.walk.sample(enemy.ID, swarmTime(snapshot), enemy.Position, vel, yaw, .155, 1.83, .14)
	pose.markFrame = 0
	if enemy.Trait == protocol.ThunderMark && !enemy.Dead {
		for _, a := range snapshot.TraitAreas {
			if a.Source != enemy.ID {
				continue
			}
			t := float32(swarmTime(snapshot) - float64(a.Start))
			if t >= 0 && t < config.MarkAim+3 {
				clip, loop = "2H_Ranged_Shoot", false
				pose.markFrame = .12 + .37*min(1, t/config.MarkAim) + .15*max(0, t-config.MarkAim)
			}
		}
	}
	pose.attackDuration = enemyActionDuration(enemy)
	if enemy.State == "recover_net" && !pose.netReleased {
		pose.started = s.time - config.NetWindup
	}
	pose.netReleased = enemy.State == "recover_net"
	pose.attackLeft = pose.attackDuration
	swordProgress, timedSword := warriorSwingProgress(enemy, swarmTime(snapshot))
	if timedSword {
		pose.attackLeft *= 1 - swordProgress
	}
	if pose.netReleased {
		pose.attackLeft = config.NetRecovery
	}
	moving := enemy.Velocity.Length() > .1
	tint := color.RGBA{R: 240, G: 232, B: 216, A: 255}
	if enemy.Kind == protocol.SkeletonArcher {
		tint = color.RGBA{R: 238, G: 211, B: 164, A: 255}
	} else if enemy.Kind == protocol.SkeletonCleric {
		tint = color.RGBA{R: 169, G: 218, B: 197, A: 255}
	}
	if s.drawActorModelMotionTint(enemyModelName(enemy.Kind), enemy.ID, clip, loop, moving, base, yaw, tint) {
		return
	}
	if enemy.Dead {
		s.draw(styledSphere, materialBone, modelPoint(base, yaw, .3, .2, .1), rl.Vector3{X: .48, Y: .42, Z: .46}, yaw, boneColor)
		for index := 0; index < 3; index++ {
			start := modelPoint(base, yaw, -.4, .08, float32(index)*.18-.2)
			s.segment(start, rl.Vector3Add(start, rl.Vector3{X: .65}), .07, materialBone, boneColor)
		}
		return
	}
	bone := boneColor
	s.styledLegs(base, yaw, enemy.Velocity, enemy.ID, materialBone, bone, .055)
	s.draw(styledSphere, materialBone, modelPoint(base, yaw, 0, .72, 0), rl.Vector3{X: .4, Y: .25, Z: .3}, yaw, bone)
	shoulders := rl.Vector3Add(base, s.reaction.shoulders)
	gear := rl.Vector3Add(base, s.reaction.weapon)
	s.segment(modelPoint(base, yaw, 0, .77, 0), modelPoint(shoulders, yaw, 0, 1.32, 0), .1, materialBone, bone)
	for index := 0; index < 3; index++ {
		y := .9 + float32(index)*.15
		width := .31 - float32(index)*.025
		rib := rl.Vector3Lerp(base, shoulders, (y-.77)/.55)
		s.segment(modelPoint(rib, yaw, -width, y, .02), modelPoint(rib, yaw, width, y, .02), .065, materialBone, bone)
	}
	for _, side := range []float32{-.36, .36} {
		s.segment(modelPoint(shoulders, yaw, side, 1.27, 0), modelPoint(gear, yaw, side, .83, .12), .075, materialBone, bone)
	}
	base = rl.Vector3Add(base, s.reaction.head)
	s.draw(styledSphere, materialBone, modelPoint(base, yaw, 0, 1.58, 0), rl.Vector3{X: .49, Y: .52, Z: .47}, yaw, bone)
	s.draw(styledCone, materialBone, modelPoint(base, yaw, 0, 1.36, .07), rl.Vector3{X: .34, Y: .22, Z: .34}, yaw, bone)
	eyeColor := color.RGBA{R: 245, G: 85, B: 50, A: 255}
	if enemy.Kind == protocol.SkeletonArcher {
		eyeColor = color.RGBA{R: 245, G: 190, B: 65, A: 255}
	} else if enemy.Kind == protocol.SkeletonCleric {
		eyeColor = color.RGBA{R: 75, G: 245, B: 160, A: 255}
	}
	for _, side := range []float32{-.11, .11} {
		s.draw(styledSphere, materialLeather, modelPoint(base, yaw, side, 1.63, .21), rl.Vector3{X: .12, Y: .14, Z: .07}, yaw, voxelDark)
		s.draw(styledSphere, materialStone, modelPoint(base, yaw, side, 1.63, .245), rl.Vector3{X: .045, Y: .055, Z: .035}, yaw, eyeColor)
	}
	switch enemy.Kind {
	case protocol.SkeletonArcher:
		s.draw(styledCape, materialCloth, shoulders, rl.Vector3{X: .75, Y: .85, Z: .8}, yaw, color.RGBA{R: 65, G: 48, B: 38, A: 255})
		s.draw(styledCone, materialCloth, modelPoint(base, yaw, 0, 1.82, -.08), rl.Vector3{X: .5, Y: .42, Z: .48}, yaw, color.RGBA{R: 65, G: 48, B: 38, A: 255})
		s.drawStyledBow(gear, yaw, materialWood, styledWood)
	case protocol.SkeletonCleric:
		s.draw(styledCape, materialCloth, shoulders, rl.Vector3{X: .85, Y: .95, Z: .9}, yaw, color.RGBA{R: 28, G: 82, B: 67, A: 255})
		s.draw(styledCone, materialCloth, modelPoint(shoulders, yaw, 0, .74, -.04), rl.Vector3{X: .72, Y: .9, Z: .55}, yaw, color.RGBA{R: 35, G: 115, B: 90, A: 255})
		s.drawStyledStaff(gear, yaw, enemy.State == "heal")
	default:
		rust := color.RGBA{R: 102, G: 72, B: 54, A: 255}
		for _, side := range []float32{-.39, .39} {
			s.draw(styledSphere, materialMetal, modelPoint(shoulders, yaw, side, 1.28, 0), rl.Vector3{X: .34, Y: .24, Z: .4}, yaw, rust)
		}
		s.draw(styledCone, materialMetal, modelPoint(base, yaw, 0, 1.84, -.03), rl.Vector3{X: .52, Y: .3, Z: .5}, yaw, rust)
		s.draw(styledShield, materialMetal, modelPoint(gear, yaw, -.48, .98, .12), rl.Vector3{X: .7, Y: .78, Z: .8}, yaw, rust)
		progress := float32(0)
		attacking := enemy.State == "attack" || enemy.State == "stun_attack" || enemy.State == "lunge"
		if timedSword {
			progress = swordProgress
		} else if attacking {
			progress = .5 + .5*float32(math.Sin(float64(s.time*7)))
		}
		s.drawStyledSword(gear, yaw, .5, progress, attacking)
	}
}
