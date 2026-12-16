package render

import (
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

func (s *StylizedScene) drawCryptActor(name string, rig *cryptRig, position point3, yaw float32, tint color.RGBA, throwing, released bool, progress, bowRun float32) {
	poses := s.poseTransforms[name]
	bind := s.models[name].GetBindPose()
	scale := s.placements[name].scale.Y
	base := modelTransform(position, v3(1, 1, 1), yaw)
	// Lengthen the human stance along the current torso axis. Foot targets
	// stay fixed, including during transitions into a prone pose.
	lift := point3{}
	if !rig.dead {
		lift = rl.Vector3Scale(rl.Vector3Subtract(poses[rig.head].Translation, poses[rig.hip].Translation), .151)
	}
	pos := func(id int) point3 {
		p := rl.Vector3Scale(poses[id].Translation, scale)
		if id == rig.legs[0][2] || id == rig.legs[1][2] {
			return p
		}
		if id == rig.legs[0][1] || id == rig.legs[1][1] {
			return rl.Vector3Add(p, rl.Vector3Scale(lift, .5))
		}
		return rl.Vector3Add(p, lift)
	}
	middle := func(i, j int) point3 { return rl.Vector3Lerp(pos(i), pos(j), .5) }
	draw := func(part int, mat rl.Matrix) {
		s.drawSculpture(rig.parts[part], rl.MatrixMultiply(mat, base), tint)
	}
	fixed := func(part, joint int, p, offset point3) {
		tr := poses[joint]
		tr.Translation = p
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
	fixed(cuirassPart, rig.chest, shoulders, point3{})
	fixed(beltPart, rig.hip, pelvis, point3{})
	grip := poses[rig.grip]
	grip.Translation = pos(rig.grip)
	angle := float32(math.Pi / 2)
	if name == "skeleton_warrior" || name == "skeleton_cleric" {
		angle = 0
	}
	if name == "skeleton_archer" {
		angle = -math.Pi / 2
	}
	equipment := socketMatrix(grip, v3(0, 0, 1), angle)
	if name == "skeleton_archer" {
		equipment = rl.MatrixMultiply(rl.MatrixRotateY(math.Pi/2), equipment)
	}

	var bow bowPose
	if name == "ranger" {
		bow = rangerBow(grip.Translation, pos(rig.arms[1][1]), pos(rig.arms[0][2]), pos(rig.arms[0][1]), progress, bowRun)
		equipment = bow.transform
		bottom := rl.Vector3Transform(bowLimb(-1, 1), equipment)
		top := rl.Vector3Transform(bowLimb(1, 1), equipment)
		link(bowStringPart, bottom, bow.nock)
		link(bowStringPart, bow.nock, top)
		if bow.loaded {
			draw(rangerArrowPart, rl.MatrixTranslate(bow.nock.X, bow.nock.Y, bow.nock.Z))
		}
	} else if name == "cleric" {
		equipment = staffCast(grip.Translation, progress)
	}
	for i, arm := range rig.arms {
		leg := rig.legs[i]
		shoulder := rl.Vector3Lerp(shoulders, pos(arm[0]), 1.26)
		if rig.dead {
			shoulder = rl.Vector3Lerp(shoulders, pos(arm[0]), 1.85)
		}
		if rig.ranger && i == 1 {
			shoulder.Y -= bow.shoulderDrop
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
		link(upperArmPart, shoulder, elbow)
		link(forearmPart, elbow, palm)
		if rig.ranger && i == 1 {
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

	if throwing {
		if !released {
			drawRopeNet(rl.Vector3Transform(grip.Translation, base), float64(yaw), .225, .25, .04)
		}
		return
	}
	draw(gearPart, equipment)
	if name == "skeleton_warrior" {
		tr := poses[rig.shield]
		tr.Translation = pos(rig.shield)
		draw(shieldPart, rl.MatrixMultiply(rl.MatrixRotateY(-.54), socketMatrix(tr, v3(0, 0, 1), math.Pi/2)))
	}
}
