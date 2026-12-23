package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func swingEase(t float32) float32 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}

// Both renderers use the same local swing. Only the upper body moves
// during a run. All offsets are relative to the unchanged actor origin.
type guardianCut struct {
	weight, yaw, hipYaw, pitch float32
	shift, arm                 point3
	blade                      rl.Quaternion
}

func swordArc(step uint8, t float32) guardianCut {
	axis := rl.Vector3Normalize(v3(.55, 1, 0))
	span := float32(1.65)
	turn := 2*swingEase((t-.38)/.38) - 1
	side := 2*swingEase((t-.44)/.32) - 1
	if step == 2 {
		span, turn, side = -1.77, -turn, -side
	}
	weight := swingEase(t/.35) * swingEase((1-t)/.23)
	reach := swingEase((t-.31)/.18) * swingEase((.89-t)/.18)
	yaw := (.30 + .91*turn) * weight
	hipYaw := yaw * .36
	shift := v3(.16*side, -.055, .18*reach-.03)
	if step == 3 {
		axis, span = v3(0, 1, 0), 2.06
		// Drive the broad cut from the hips before the shoulders unwind.
		hipYaw = (-.54 + 1.12*swingEase((t-.29)/.42)) * weight
		yaw = (.23 + 1.32*turn) * weight
		shift = v3(.20*side, -.09, .19*reach)
	}
	// Lead with the wrist. Its offset brings the sword hand across the
	// body just as the blade passes through the aim line at 60%.
	wrist := .40 + span*.68*(2*swingEase((t-.38)/.44)-1)
	angle := span * (2*swingEase((t-.42)/.36) - 1)
	dir := rl.Vector3RotateByQuaternion(v3(0, 0, 1), rl.QuaternionFromAxisAngle(axis, wrist))
	dir.Y = dir.Y*.52 - .26 + .30*reach
	return guardianCut{
		weight: weight, yaw: yaw, hipYaw: hipYaw, pitch: .08 * reach,
		shift: rl.Vector3Scale(shift, weight),
		arm:   rl.Vector3Scale(rl.Vector3Normalize(dir), .62+.26*reach),
		blade: rl.QuaternionFromAxisAngle(axis, angle*weight),
	}
}

// Rotate the hand, cutting edge and crossguard together when aim changes.
func (cut guardianCut) voxelSwordPose(yaw float32) (hand, blade, right point3) {
	// The block armour is wider than the joint and the voxel blade is longer.
	shoulder := rl.Vector3Transform(v3(-.38, 1.28, 0), rl.MatrixRotateY(-cut.yaw))
	target := rl.Vector3Add(shoulder, rl.Vector3Scale(cut.arm, .90))
	hand = rl.Vector3Lerp(v3(-.58, .85, 0), target, cut.weight)
	lift := rl.QuaternionFromAxisAngle(v3(1, 0, 0), cut.weight*math.Pi/2)
	rotation := rl.QuaternionMultiply(cut.blade, lift)
	aim := rl.MatrixRotateY(-yaw)
	hand = rl.Vector3Transform(rl.Vector3Add(hand, cut.shift), aim)
	blade = rl.Vector3Transform(rl.Vector3RotateByQuaternion(v3(0, 1, 0), rotation), aim)
	right = rl.Vector3Transform(rl.Vector3RotateByQuaternion(v3(1, 0, 0), rotation), aim)
	return
}

func (r *cryptRig) swingPose(p []rl.Transform, swing uint8, t float32, running bool) {
	cut := swordArc(swing, t)
	weight, shift := cut.weight, cut.shift
	if weight == 0 {
		return
	}
	pivot := p[r.hip].Translation
	up, right := v3(0, 1, 0), v3(1, 0, 0)
	rotation := rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(up, cut.yaw), rl.QuaternionFromAxisAngle(right, cut.pitch))
	rotate := func(i int, q rl.Quaternion) {
		rel := rl.Vector3Subtract(p[i].Translation, pivot)
		p[i].Translation = rl.Vector3Add(rl.Vector3Add(pivot, shift), rl.Vector3RotateByQuaternion(rel, q))
		p[i].Rotation = rl.QuaternionMultiply(q, p[i].Rotation)
	}
	rotate(r.chest, rotation)
	rotate(r.head, rl.QuaternionSlerp(rl.Quaternion{W: 1}, rotation, .42))
	for _, i := range r.arms[0] {
		rotate(i, rotation)
	}
	if !running {
		rotate(r.hip, rl.QuaternionFromAxisAngle(up, cut.hipYaw))
		for _, leg := range r.legs {
			rotate(leg[0], rl.QuaternionFromAxisAngle(up, cut.hipYaw))
			p[leg[1]].Translation = rl.Vector3Add(p[leg[1]].Translation, rl.Vector3Scale(shift, .5))
		}
	}

	arm := r.arms[1]
	rotate(arm[0], rotation)
	center := rl.Vector3Lerp(p[arm[0]].Translation, p[r.arms[0][0]].Translation, .5)
	shoulder := rl.Vector3Lerp(center, p[arm[0]].Translation, 1.26)
	// In the guardian socket, local -X points along the blade.
	forward := v3(0, 0, 1)
	pole := v3(-.65, -1, -.28)
	target := rl.Vector3Add(shoulder, cut.arm)
	palm := rl.Vector3Lerp(p[r.grip].Translation, target, weight)
	p[r.grip].Translation = palm
	p[arm[2]].Translation = palm
	// Solve the elbow on the circle shared by the upper arm and forearm.
	line := rl.Vector3Subtract(palm, shoulder)
	d := rl.Vector3Length(line)
	unit := rl.Vector3Normalize(line)
	bend := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(unit, rl.Vector3DotProduct(unit, pole))))
	along := (d*d + .39*.39 - .52*.52) / (2 * max(.001, d))
	height := float32(math.Sqrt(float64(max(0, .39*.39-along*along))))
	elbow := rl.Vector3Add(shoulder, rl.Vector3Add(rl.Vector3Scale(unit, along), rl.Vector3Scale(bend, height)))
	p[arm[1]].Translation = rl.Vector3Lerp(p[arm[1]].Translation, elbow, weight)
	base := p[r.grip].Rotation
	align := rl.QuaternionFromVector3ToVector3(rl.Vector3RotateByQuaternion(v3(-1, 0, 0), base), forward)
	// Blend the guard independently to avoid reversing the arc at 180 degrees.
	delta := rl.QuaternionMultiply(cut.blade, rl.QuaternionSlerp(rl.Quaternion{W: 1}, align, weight))
	for _, i := range []int{r.grip, arm[2]} {
		p[i].Rotation = rl.QuaternionMultiply(delta, p[i].Rotation)
	}
}
