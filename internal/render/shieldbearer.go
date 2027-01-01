package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func guardPose(e p.EnemyState, tick float64, reaction rigReaction, feet [2]point3) (a spearPose) {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	wind, push, low, broken := float32(0), float32(0), float32(0), float32(0)
	switch e.State {
	case config.GuardBash:
		wind = animStep(age / float32(config.GuardWindTicks-1))
		push = animStep((age - float32(config.GuardWindTicks-1)) / config.GuardDriveTicks)
	case config.GuardOpen:
		low = animStep((age + 1) / 6)
	case config.GuardBreak, "stunned":
		broken = animStep((age + 2) / 6)
		low = broken
	}
	coil := wind * (1 - push)
	breathe := .013 * animSin(undeadIdlePhase(tick*.12+float64(e.ID%31)))
	lean := float32(.14) + .13*coil + .42*push - .18*broken
	hip := v3(0, .834+breathe-.115*coil-.095*push-.143*broken, -.06*coil+.092*push-.08*broken)
	a.hip = jointAt(hip, -.04, 0)
	chest := jointPoint(jointAt(hip, 0, lean), 0, .543, 0)
	chest = rl.Vector3Add(chest, rl.Vector3Add(reaction.shoulders, rl.Vector3Scale(reaction.wave, .7)))
	twist := float32(-.12) - .26*coil + .13*push + .4*broken
	a.chest = jointAt(chest, twist, lean)
	skull := jointPoint(a.chest, 0, .234, .032)
	a.head = jointAt(rl.Vector3Add(skull, rl.Vector3Subtract(reaction.head, reaction.shoulders)), twist*.5, lean*.35-.36*broken)
	// Set the face from the same authoritative span used by arrow & bash contact.
	// The rigid equipment follows its hand, not an independently animated float.
	shield := v3(config.GuardOffset+.30*low, 1.055+breathe+.13*coil-.24*low-.044*broken, config.GuardFront-boardZ-.23*coil+(config.GuardBashReach-config.GuardFront)*push-.38*low)
	mace := v3(-.47-.08*coil-.085*broken, 1.005+breathe+.32*coil+.17*broken, .01-.16*coil+.13*push-.12*broken)
	mace = rl.Vector3Add(mace, reaction.weapon)
	for i, k := range []float32{-1, 1} {
		a.shoulders[i] = jointPoint(a.chest, .25*k, 0, 0)
		goal := mace
		if i == 1 {
			goal = shield
		}
		a.elbows[i], a.hands[i] = spearBend(a.shoulders[i], goal, v3(.88*k, -1, -.38), .386)
		a.thighs[i] = jointPoint(a.hip, .135*k, 0, 0)
		a.knees[i], a.feet[i] = spearBend(a.thighs[i], feet[i], v3(.10*k, 0, 1), spearLegLength)
	}
	a.shield = jointAt(a.hands[1], 1.22*low+.24*broken-.25*coil, .20*coil-.27*low-.37*broken)
	axis := rl.Vector3Normalize(v3(-.43-.22*broken, .79-.62*broken+.18*coil, .21+.38*push))
	a.tip = rl.Vector3Add(a.hands[0], rl.Vector3Scale(axis, .60))
	return
}
func drawShieldbearer(g *PrimitiveGeometry, e p.EnemyState, snapshot p.Snapshot, s *StylizedScene) {
	tick := swarmTime(snapshot)
	d := e.Aim.Sub(e.Position)
	yaw := float32(math.Atan2(float64(d.X), float64(d.Y)))
	root := jointAt(worldPosition(e.Position, hordeLift(e, tick)), yaw, 0)
	mode := 0
	if s == nil {
		mode = 1
	}
	if g.watch[mode] == nil {
		g.watch[mode] = shieldbearerMeshes(s == nil)
	}
	rig := meshRig(g, s, g.watch[mode], root)
	defer rig.finish()
	var a spearPose
	var fall float32
	if e.Dead {
		delete(g.spearGaits, e.ID)
		a, fall = g.spearDeath(s, e, tick)
		// The short head stays with the hand after the shield comes to rest.
		a.tip = rl.Vector3Add(a.hands[0], rl.Vector3Scale(rl.Vector3Normalize(v3(-.64, .81*(1-fall), .24+.52*fall)), .60))
	} else {
		act := spearAction{e.State, e.PhaseTick}
		a = guardPose(e, tick, enemyReaction(snapshot, e).local(yaw), g.spearFeet(e, act, tick, yaw))
		if g.spearStances == nil {
			g.spearStances = make(map[p.EntityID]spearPose)
		}
		g.spearStances[e.ID] = a
	}
	if s != nil {
		s.contact(jointPoint(root, 0, 0, -.3*fall), .70+.14*fall, .60+.60*fall, yaw, 130)
		if !rig.shadow {
			s.setFloat("specularStrength", .62)
		}
	}
	rig.draw(maskPart, a.head, 0)
	rig.draw(cuirassPart, a.chest, 0)
	rig.draw(beltPart, a.hip, 0)
	weapon := kingAxis(a.hands[0], rl.Vector3Subtract(a.tip, a.hands[0]), 1, 1)
	for i, k := range []float32{-1, 1} {
		mantle := a.chest
		arm := a.shoulders[i]
		mantle.M12, mantle.M13, mantle.M14 = arm.X, arm.Y, arm.Z
		rig.draw(mantlePart, mantle, 0)
		rig.limb(upperArmPart, arm, a.elbows[i], 0)
		rig.limb(forearmPart, a.elbows[i], a.hands[i], 0)
		glove := a.shield
		if i == 0 {
			glove = weapon
		}
		rig.draw(glovePart, glove, 0)
		rig.limb(thighPart, a.thighs[i], a.knees[i], 0)
		rig.limb(shinPart, a.knees[i], a.feet[i], 0)
		foot := a.feet[i]
		foot.Y -= .119 * (1 - fall)
		toe := k * (.22 + .29*fall)
		if !e.Dead {
			toe = walkAngle(g.spearGaits[e.ID].soleYaw[i] - yaw)
		}
		rig.draw(bootPart, jointAt(foot, toe, -1.43*fall), 0)
	}
	rig.draw(gearPart, weapon, 0)
	rig.draw(shieldPart, a.shield, 0)
	if rig.shadow || e.Dead {
		return
	}
	// Short, local iron glints only on an actual confirmed block. No floor
	// prediction and no persistent particles on duplicate packets.
	for _, h := range snapshot.Hits {
		if h.TargetID != e.ID || h.Absorbed <= 0 {
			continue
		}
		age := hitAge(snapshot, h.Tick)
		if age < 0 || age > .16 {
			continue
		}
		for i := 0; i < 4; i++ {
			alpha := float32(i)*1.58 + float32(h.ID%7)
			k := .045 + age*.74
			p0 := jointPoint(a.shield, .37*k*animSin(alpha), .06+.6*k*animSin(alpha+1.6), .26+k*.29)
			dir := v3(.62*animSin(alpha), .72*animSin(alpha+1.6), .32)
			p1 := rl.Vector3Add(p0, rl.Vector3Scale(dir, .029*(1-age/.17)))
			rl.DrawLine3D(rl.Vector3Transform(p0, root), rl.Vector3Transform(p1, root), rgb(0xffdb94))
		}
	}
}
