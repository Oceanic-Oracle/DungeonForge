package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func drawSpearman(g *PrimitiveGeometry, e p.EnemyState, snapshot p.Snapshot, s *StylizedScene) {
	tick := swarmTime(snapshot)
	action := g.spearMotion(e, tick)
	dir := e.Aim.Sub(e.Position)
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	root := jointAt(worldPosition(e.Position, hordeLift(e, tick)), yaw, 0)
	mode := 0
	if s == nil {
		mode = 1
	}
	if g.spear[mode] == nil {
		g.spear[mode] = spearMeshes(s == nil)
	}
	rig := meshRig(g, s, g.spear[mode], root)
	defer rig.finish()
	var pose spearPose
	var fall float32
	if e.Dead {
		delete(g.spearGaits, e.ID)
		pose, fall = g.spearDeath(s, e, tick)
	} else {
		pose = poseSpearFeet(e, action, tick, enemyReaction(snapshot, e).local(yaw), g.spearFeet(e, action, tick, yaw))
		if g.spearStances == nil {
			g.spearStances = make(map[p.EntityID]spearPose)
		}
		g.spearStances[e.ID] = pose
	}
	if s != nil {
		s.contact(jointPoint(root, 0, 0, -.34*fall), .73+.17*fall, .63+.62*fall, yaw, 132)
		if !rig.shadow {
			s.setFloat("specularStrength", .68)
		}
	}
	rig.draw(maskPart, pose.head, 0)
	rig.draw(cuirassPart, pose.chest, 0)
	rig.draw(beltPart, pose.hip, 0)
	for i, k := range []float32{-1, 1} {
		arm := pose.shoulders[i]
		mantle := pose.chest
		mantle.M12, mantle.M13, mantle.M14 = arm.X, arm.Y, arm.Z
		rig.draw(mantlePart, mantle, 0)
		rig.limb(upperArmPart, arm, pose.elbows[i], 0)
		rig.limb(forearmPart, pose.elbows[i], pose.hands[i], 0)
		if i == 0 {
			// The gauntlet's long axis follows the exact held shaft.
			rig.draw(glovePart, kingAxis(pose.hands[0], rl.Vector3Subtract(pose.tip, pose.hands[0]), 1, 1), 0)
		} else {
			rig.draw(glovePart, pose.shield, 0)
		}
		rig.limb(thighPart, pose.thighs[i], pose.knees[i], 0)
		rig.limb(shinPart, pose.knees[i], pose.feet[i], 0)
		foot := pose.feet[i]
		foot.Y -= .119 * (1 - fall)
		toe := k * (.22 + .29*fall)
		if !e.Dead {
			toe = walkAngle(g.spearGaits[e.ID].soleYaw[i] - yaw)
		}
		rig.draw(bootPart, jointAt(foot, toe, -1.43*fall), 0)
		if s != nil {
			s.contact(rl.Vector3Transform(foot, root), .221, .317, yaw, uint8(172*max(0, 1-foot.Y*5)))
		}
	}
	rig.draw(shieldPart, pose.shield, 0)
	rig.draw(gearPart, kingAxis(pose.tip, rl.Vector3Subtract(pose.tip, pose.hands[0]), 1, 1), 0)
	if !rig.shadow && !e.Dead {
		spearEffects(action, tick, root, pose.tip)
	}
}
