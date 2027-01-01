package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"image/color"
	"math"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	maskPart = iota
	cuirassPart
	beltPart
	mantlePart
	upperArmPart
	forearmPart
	thighPart
	shinPart
	bootPart
	glovePart
	gearPart
	shieldPart
	bowStringPart   = gearPart + 1
	rangerArrowPart = gearPart + 2
)

type cryptRig struct {
	head, chest, hip, grip, shield int
	arms, legs                     [2][3]int
	parts                          []rl.Mesh
	dead                           bool
	ranger                         bool
}

// The staff clip has parallel feet. Stagger the boots on the ground,
// soften the knees and shift the torso and both hands together.
func (r *cryptRig) clericStance(joint int, p point3) point3 {
	for side, leg := range r.legs {
		sign := float32(1 - 2*side)
		switch joint {
		case leg[2]:
			return rl.Vector3Add(p, v3(.14*sign, 0, -.19*sign))
		case leg[1]:
			return rl.Vector3Add(p, v3(.08*sign-.025, -.03, .065-.095*sign))
		}
	}
	return rl.Vector3Add(p, v3(-.05, -.06, .025))
}

func makeCryptRig(name string, m rl.Model) *cryptRig {
	o, ok := orders[name]
	if !ok {
		return nil
	}
	bones := map[string]int{}
	for i, b := range m.GetBones() {
		bones[strings.ToLower(boneInfoName(b))] = i
	}
	valid := true
	bone := func(key string) int {
		i, exists := bones[key]
		if !exists {
			valid = false
		}
		return i
	}
	r := &cryptRig{head: bone("head"), hip: bone("hips"), dead: o.dead}
	chest, wrist := "torso", "fist"
	if o.dead {
		chest, wrist = "chest", "hand"
	}
	r.chest = bone(chest)
	if o.dead {
		r.grip = bone("handslot.r")
		r.shield = bone("handslot.l")
	} else {
		r.grip = bone("weapon.r")
	}
	for i, side := range []string{".l", ".r"} {
		r.arms[i] = [3]int{bone("upperarm" + side), bone("lowerarm" + side), bone(wrist + side)}
		r.legs[i] = [3]int{bone("upperleg" + side), bone("lowerleg" + side), bone("foot" + side)}
	}
	if !valid {
		return nil
	}
	r.parts = []rl.Mesh{
		maskPart: o.mask(), cuirassPart: o.cuirass(), beltPart: o.belt(), mantlePart: o.mantle(),
		upperArmPart: o.limb(false, false), forearmPart: o.limb(false, true),
		thighPart: o.limb(true, false), shinPart: o.limb(true, true),
		bootPart: o.extremity(true), glovePart: o.extremity(false), gearPart: o.regalia(),
	}
	if name == "ranger" {
		r.ranger = true
		cord, arrow := bowParts()
		r.parts = append(r.parts, cord, arrow)
	}
	if o.heavy && o.dead {
		r.parts = append(r.parts, kiteShield())
	}
	return r
}

func (s *StylizedScene) drawCryptActor(name string, rig *cryptRig, position point3, yaw float32, tint color.RGBA, throwing, released bool, progress, bowRun float32, stamp guardianStomp, head *point3, walk *groundWalk, cast cast46Pose) {
	poses := s.poseTransforms[name]
	var motion bladeMotion
	// Dash copies use the same rig, but never own sockets or blade effects.
	if name == "guardian" && tint.A == 255 {
		motion = s.blade
	}
	weight := motion.weight()
	bind := s.models[name].GetBindPose()
	scale := s.placements[name].scale.Y
	base := modelTransform(position, v3(1, 1, 1), yaw)
	// Lengthen the human stance along the current torso axis. Foot targets
	// stay fixed, including during transitions into a prone pose.
	lift := point3{}
	if !rig.dead {
		lift = rl.Vector3Scale(rl.Vector3Subtract(poses[rig.head].Translation, poses[rig.hip].Translation), .151)
	}
	var reaction rigReaction
	if rig.dead || tint.A == 255 {
		reaction = s.reaction.local(yaw)
	}
	clipPos := func(id int) point3 {
		p := rl.Vector3Scale(poses[id].Translation, scale)
		if id == rig.legs[0][2] || id == rig.legs[1][2] {
			return p
		}
		if id == rig.legs[0][1] || id == rig.legs[1][1] {
			return rl.Vector3Add(p, rl.Vector3Scale(lift, .5))
		}
		p = rl.Vector3Add(p, lift)
		if weight > 0 {
			shift := v3(.04, -.09, .12)
			if id == rig.hip {
				shift = rl.Vector3Scale(shift, .55)
			}
			p = rl.Vector3Add(p, rl.Vector3Scale(shift, weight))
		}
		return reaction.joint(rig, id, p)
	}
	// The shipped costume rig is drawn socket-to-socket, not skinned. Apply
	// planted ankles in world metres *after* retargeting the longer human
	// torsos / undead legs, but before any stomp, weapon or death overlay.
	var locomotion [2][3]point3
	walkWeight := walk.weight
	if tint.A != 255 {
		walkWeight = 0
	} // dash copies are separate, displaced actors
	var heading float32
	if walkWeight > 0 {
		heading = walkAngle(walk.heading - yaw)
		mid := rl.Vector3Lerp(clipPos(rig.legs[0][0]), clipPos(rig.legs[1][0]), .5)
		for i, leg := range rig.legs {
			side := 0
			if bind[leg[0]].Translation.X > bind[rig.legs[1-i][0]].Translation.X {
				side = 1
			}
			sign := float32(2*side - 1)
			hip := clipPos(leg[0])
			spread := max(float32(.078), abs32(hip.X-mid.X))
			hip.X, hip.Z = mid.X+sign*spread*kingCos(heading), mid.Z-sign*spread*kingSin(heading)
			floor := float32(.013)
			if rig.dead {
				floor = .119
			}
			foot := walk.local(side, p.Vec2{X: position.X, Y: position.Z}, yaw, floor)
			ankle := foot
			if !rig.dead {
				ankle.Y += .09
			}
			// A little relaxed flex over mid-stance, with a straighter
			// knee as the stride opens. Width/reach follow this rig.
			reach := max(float32(.42), hip.Y-(floor+.09)+.10)
			locomotion[i] = [3]point3{hip, walkKnee(hip, ankle, reach, heading), foot}
		}
	}
	basePos := func(id int) point3 {
		q := clipPos(id)
		if walkWeight > 0 {
			for i, leg := range rig.legs {
				for j, k := range leg {
					if id == k {
						return rl.Vector3Lerp(q, locomotion[i][j], walkWeight)
					}
				}
			}
		}
		return q
	}
	// The animation mixer remains untouched. Apply the stomp only in the
	// final socket/limb presentation, after ordinary gait, sword poses and
	// their transition state have already been sampled. A shadow pass and
	// the colour pass independently produce the same physical stance.
	var stompBody stompBody
	brace, _, _, _ := cast.stance()
	if stamp.weight > 0 || brace > 0 {
		var legs [2][3]point3
		for i, leg := range rig.legs {
			for j, joint := range leg {
				legs[i][j] = basePos(joint)
			}
		}
		if brace > 0 {
			stompBody = cast.brace(legs, .013)
		} else {
			stompBody = stamp.body(position, yaw, legs, .013)
		}
	}
	pos := func(id int) point3 {
		p := basePos(id)
		if cast.weight > 0 && (id == rig.head || id == rig.chest || id == rig.grip) {
			p = cast.shift(p, 1.35, yaw)
		} else if cast.weight > 0 {
			for _, arm := range rig.arms {
				if id == arm[0] || id == arm[1] || id == arm[2] {
					p = cast.shift(p, 1.35, yaw)
					break
				}
			}
		}
		if stamp.weight <= 0 && brace <= 0 {
			return p
		}
		for i, leg := range rig.legs {
			for j, joint := range leg {
				if id == joint {
					return stompBody.legs[i][j]
				}
			}
		}
		return stompBody.upper(p)
	}
	if head != nil {
		*head = rl.Vector3Transform(rl.Vector3Add(pos(rig.head), v3(0, .40, 0)), base)
	}
	middle := func(i, j int) point3 { return rl.Vector3Lerp(pos(i), pos(j), .5) }
	draw := func(part int, mat rl.Matrix) {
		world := rl.MatrixMultiply(mat, base)
		if s.observeCryptPart != nil && tint.A == 255 {
			s.observeCryptPart(name, s.shadowPass, part, world, base)
		}
		s.drawSculpture(rig.parts[part], world, tint)
	}
	fixed := func(part, joint int, p, offset point3) {
		tr := poses[joint]
		tr.Translation = p
		tr.Rotation = reaction.rotate(rig, joint, tr.Rotation)
		if cast.weight > 0 && (joint == rig.chest || joint == rig.head) {
			angle := (cast.k.turn + .65*cast.bearing(yaw)) * cast.weight
			if joint == rig.head {
				angle *= .40
			}
			tr.Rotation = rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(v3(0, 1, 0), angle), tr.Rotation)
		}
		if walk.hero && walkWeight > 0 && joint == rig.hip && stamp.weight == 0 && brace == 0 {
			tr.Rotation = rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(v3(0, 1, 0), heading), bind[joint].Rotation)
		}
		if walkWeight > 0 && (joint == rig.legs[0][2] || joint == rig.legs[1][2]) {
			side := 0
			if bind[joint].Translation.X > (bind[rig.legs[0][2]].Translation.X+bind[rig.legs[1][2]].Translation.X)*.5 {
				side = 1
			}
			flat := rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(v3(0, 1, 0), walkAngle(walk.soleYaw[side]-yaw)), bind[joint].Rotation)
			tr.Rotation = rl.QuaternionSlerp(tr.Rotation, flat, walkWeight)
		}
		if stamp.weight > 0 || brace > 0 {
			if joint == rig.legs[0][2] || joint == rig.legs[1][2] {
				// The boot's bind-axis sole is flat on the floor at contact.
				// Only the lifted right foot flexes before the strike.
				flat := bind[joint].Rotation
				if joint == rig.legs[1][2] && stamp.lift > 0 {
					flat = rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(v3(1, 0, 0), -.35*stamp.lift/.43), flat)
				}
				tr.Rotation = rl.QuaternionSlerp(tr.Rotation, flat, stompBody.plant)
			} else {
				tr.Rotation = stompBody.orient(tr.Rotation)
			}
		}
		mat := attachmentPoseMatrix(tr, bind[joint])
		draw(part, rl.MatrixMultiply(rl.MatrixTranslate(offset.X, offset.Y, offset.Z), mat))
	}
	link := func(part int, a, b point3) {
		dir := rl.Vector3Subtract(b, a)
		length := rl.Vector3Length(dir)
		if length < .001 {
			return
		}
		rot := rl.MatrixTranspose(rl.QuaternionToMatrix(rl.QuaternionFromVector3ToVector3(v3(0, 1, 0), rl.Vector3Scale(dir, 1/length))))
		mat := rl.MatrixMultiply(rl.MatrixScale(1, length, 1), rot)
		draw(part, rl.MatrixMultiply(mat, rl.MatrixTranslate(a.X, a.Y, a.Z)))
	}
	if !s.shadowPass {
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", .65)
	}
	shoulders := middle(rig.arms[0][0], rig.arms[1][0])
	pelvis := middle(rig.legs[0][0], rig.legs[1][0])
	if tint.A == 255 {
		s.contact(position, .69, .54, yaw, 132)
	}
	fixed(maskPart, rig.head, pos(rig.head), v3(0, .122, .025))
	if motion.heat > 0 && !s.shadowPass {
		s.setFloat("armorHeat", motion.heat)
		s.setFloat("armorTime", motion.now)
		chest := poses[rig.chest]
		chest.Translation = shoulders
		if stamp.weight > 0 {
			chest.Rotation = stompBody.orient(chest.Rotation)
		}
		plate := rl.MatrixMultiply(attachmentPoseMatrix(chest, bind[rig.chest]), base)
		for i, z := range []float32{.18, -.18} {
			s.effects.aura.roots[4+i] = rl.Vector3Transform(v3(0, -.31, z), plate)
		}
	}
	fixed(cuirassPart, rig.chest, shoulders, point3{})
	fixed(beltPart, rig.hip, pelvis, point3{})
	grip := poses[rig.grip]
	grip.Translation = pos(rig.grip)
	if stamp.weight > 0 {
		grip.Rotation = stompBody.orient(grip.Rotation)
	}
	angle := float32(math.Pi / 2)
	if name == "skeleton_warrior" || name == "skeleton_cleric" {
		angle = 0
	}
	if name == "skeleton_archer" {
		angle = -math.Pi / 2
	}
	if weight > 0 {
		target, dir := motion.grip(motion.age)
		if stamp.weight > 0 {
			target = stompBody.upper(target)
			dir = stompBody.direction(dir)
		}
		grip.Translation = rl.Vector3Lerp(grip.Translation, target, weight)
		q := rl.QuaternionFromVector3ToVector3(v3(-1, 0, 0), dir)
		grip.Rotation = rl.QuaternionSlerp(grip.Rotation, q, weight)
	}
	equipment := socketMatrix(grip, v3(0, 0, 1), angle)
	if name == "skeleton_archer" {
		equipment = rl.MatrixMultiply(rl.MatrixRotateY(math.Pi/2), equipment)
	}

	var bow bowPose
	if name == "ranger" {
		if cast.bow {
			progress = cast.bowTime
		}
		bow = rangerBow(grip.Translation, pos(rig.arms[1][1]), pos(rig.arms[0][2]), pos(rig.arms[0][1]), progress, bowRun)
		if cast.weight > 0 {
			// Carry the entire bow (including string, nock and arrow) to the
			// skill's hand. An ordinary shot still uses the original rangerBow.
			delta := rl.Vector3Scale(rl.Vector3Subtract(cast.target(cast.k.weapon, yaw, false), bow.grip), cast.weight)
			bow.grip = rl.Vector3Add(bow.grip, delta)
			old := bow.transform
			if cast.bow {
				turn := cast.bearing(yaw) * cast.weight
				matrix := rl.MatrixMultiply(rl.MatrixTranslate(-old.M12, -old.M13, -old.M14), rl.MatrixRotateY(-turn))
				matrix = rl.MatrixMultiply(matrix, rl.MatrixTranslate(bow.grip.X, bow.grip.Y, bow.grip.Z))
				bow.transform = rl.MatrixMultiply(old, matrix)
				bow.nock = rl.Vector3Transform(bow.nock, matrix)
				bow.palm = rl.Vector3Transform(bow.palm, matrix)
			} else {
				bow.transform = cast46Equipment(old, bow.grip, cast.target(cast.k.axis, yaw, false), cast.weight)
				bow.nock = rl.Vector3Transform(v3(0, 0, bowLimb(1, 1).Z), bow.transform)
				bow.palm = rl.Vector3Lerp(bow.palm, cast.target(cast.k.free, yaw, false), cast.weight)
			}
		}
		equipment = bow.transform
		bottom := rl.Vector3Transform(bowLimb(-1, 1), equipment)
		top := rl.Vector3Transform(bowLimb(1, 1), equipment)
		link(bowStringPart, bottom, bow.nock)
		link(bowStringPart, bow.nock, top)
		if bow.loaded {
			arrow := rl.MatrixTranslate(bow.nock.X, bow.nock.Y, bow.nock.Z)
			if cast.bow {
				arrow = rl.MatrixMultiply(rl.MatrixRotateY(-cast.bearing(yaw)*cast.weight), arrow)
			}
			draw(rangerArrowPart, arrow)
		}
	} else if name == "cleric" {
		grip.Translation.Y += .21 * s.gesture
		equipment = staffCast(grip.Translation, progress*(1-s.gesture))
		if !s.shadowPass && s.gesture > 0 {
			top := rl.Vector3Transform(v3(0, crystalHeight, 0), rl.MatrixMultiply(equipment, base))
			gleam(top, .52*s.gesture, rgb(0xffedb5))
		}
	}
	if cast.weight > 0 && !rig.ranger {
		hand := rl.Vector3Lerp(rl.Vector3Transform(point3{}, equipment), cast.target(cast.k.weapon, yaw, false), cast.weight)
		equipment = cast46Equipment(equipment, hand, cast.target(cast.k.axis, yaw, false), cast.weight)
	}
	for i, arm := range rig.arms {
		leg := rig.legs[i]
		shoulder := rl.Vector3Lerp(shoulders, pos(arm[0]), 1.26)
		if rig.dead {
			shoulder = rl.Vector3Lerp(shoulders, pos(arm[0]), 1.85)
		}
		if reaction.shoulders != (point3{}) {
			relative := rl.Vector3Subtract(shoulder, shoulders)
			shoulder = rl.Vector3Add(shoulders, rl.Vector3RotateByQuaternion(relative, reaction.lean))
		}
		if rig.ranger && i == 1 {
			shoulder.Y -= bow.shoulderDrop
		}
		if rig.dead && !s.shadowPass && tint.A == 255 {
			s.fireRoots[i] = rl.Vector3Transform(shoulder, base)
			s.fireRoots[2] = rl.Vector3Transform(rl.Vector3Lerp(shoulders, pelvis, .42), base)
		}
		fixed(mantlePart, rig.chest, shoulder, point3{})
		elbow := pos(arm[1])
		palm := pos(arm[2])
		if i == 1 {
			palm = rl.Vector3Transform(point3{}, equipment)
			if rig.ranger {
				elbow = bow.gripElbow
			} else {
				elbow = rl.Vector3Add(elbow, rl.Vector3Scale(rl.Vector3Subtract(palm, grip.Translation), .5))
			}
		} else if name == "ranger" {
			palm, elbow = bow.palm, bow.elbow
		} else if name == "skeleton_warrior" {
			palm = pos(rig.shield)
		}
		if cast.weight > 0 {
			if i == 0 && !rig.ranger {
				palm = rl.Vector3Lerp(palm, cast.target(cast.k.free, yaw, false), cast.weight)
			}
			side := float32(1 - 2*i)
			bend := castElbow46(shoulder, palm, side)
			elbow = rl.Vector3Lerp(elbow, bend, cast.weight)
			if i == 0 && !s.shadowPass && tint.A == 255 {
				length := float32(1.139)
				if rig.ranger {
					length = 0
				} else if name == "cleric" {
					length = crystalHeight
				}
				tip := rl.Vector3Transform(v3(0, length, 0), rl.MatrixMultiply(equipment, base))
				s.effects.recordCast46(cast, rl.Vector3Transform(palm, base), tip)
			}
		}
		if weight > 0 && i == 1 {
			bend := rl.Vector3Add(rl.Vector3Lerp(shoulder, palm, .46), v3(-.15, -.18, .02))
			elbow = rl.Vector3Lerp(elbow, bend, weight)
		}
		link(upperArmPart, shoulder, elbow)
		link(forearmPart, elbow, palm)
		if name == "guardian" && i == 0 && !s.shadowPass && tint.A == 255 && s.ward != nil {
			s.ward.anchor = rl.Vector3Transform(rl.Vector3Lerp(elbow, palm, .74), base)
		}
		if motion.heat > 0 && !s.shadowPass {
			a := &s.effects.aura
			a.roots[i] = rl.Vector3Transform(rl.Vector3Add(shoulder, v3(0, .035, 0)), base)
			a.roots[2+i] = rl.Vector3Transform(rl.Vector3Add(rl.Vector3Lerp(elbow, palm, .55), v3(0, .09, 0)), base)
			a.roots[6+i] = rl.Vector3Transform(rl.Vector3Lerp(pos(leg[0]), pos(leg[1]), .68), base)
			a.ready = i == len(rig.arms)-1
		}
		if (rig.ranger || weight > 0) && i == 1 {
			draw(glovePart, equipment)
		} else {
			fixed(glovePart, arm[2], palm, point3{})
		}
		link(thighPart, pos(leg[0]), pos(leg[1]))
		ankle := pos(leg[2])
		offset := float32(0)
		if rig.dead {
			offset = -.119
		} else {
			ankle.Y += .09
			offset = -.013
		}
		link(shinPart, pos(leg[1]), ankle)
		if tint.A == 255 {
			foot := rl.Vector3Transform(pos(leg[2]), base)
			strength := max(0, min(1, 1-(foot.Y+offset)*3.1))
			s.contact(foot, .224, .316, yaw, uint8(192*strength))
		}
		fixed(bootPart, leg[2], pos(leg[2]), v3(0, offset, 0))
	}

	if motion.heat > 0 && !s.shadowPass {
		s.setFloat("armorHeat", 0)
	}
	if throwing {
		if !released {
			drawRopeNet(rl.Vector3Transform(grip.Translation, base), float64(yaw), .225, .25, .04)
		}
		return
	}
	draw(gearPart, equipment)
	if name == "guardian" && !s.shadowPass && tint.A == 255 {
		world := rl.MatrixMultiply(equipment, base)
		root := rl.Vector3Transform(v3(0, .147, 0), world)
		tip := rl.Vector3Transform(v3(0, 1.139+.992*config.AvatarReachBonus*motion.heat, 0), world)
		motion.fire(root, tip)
		motion.trail()
	}
	if name == "skeleton_warrior" {
		tr := poses[rig.shield]
		tr.Translation = pos(rig.shield)
		draw(shieldPart, rl.MatrixMultiply(rl.MatrixRotateY(-.54), socketMatrix(tr, v3(0, 0, 1), math.Pi/2)))
	}
}
