package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func swingEase(t float32) float32 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}

// The server resolves all three attacks at 60%. Lead with the shoulders,
// then the elbow and finally the blade. Keep the running leg layer intact.
func (r *cryptRig) swingPose(p []rl.Transform, swing uint8, t float32, running bool) {
	weight := swingEase(t/.38) * swingEase((1-t)/.26)
	if weight == 0 {
		return
	}
	overhead := swing == 3
	turn := swingEase((t - .30) / .42)
	reach := swingEase((t-.39)/.21) * swingEase((.81-t)/.21)
	yaw := (-1.06 + 1.49*turn) * weight
	pitch := float32(.08) * reach
	shift := v3(.07-.14*turn, -.055, .16*turn-.05)
	if overhead {
		yaw = (-.61 + .62*turn) * weight
		pitch = (-.12 + .42*swingEase((t-.4)/.32)) * weight
		shift = v3(-.06*turn, .045-.16*turn, .21*turn-.04)
	}
	shift = rl.Vector3Scale(shift, weight)
	pivot := p[r.hip].Translation
	up, right := v3(0, 1, 0), v3(1, 0, 0)
	rotation := rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(up, yaw), rl.QuaternionFromAxisAngle(right, pitch))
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
		rotate(r.hip, rl.QuaternionFromAxisAngle(up, yaw*.36))
		for _, leg := range r.legs {
			rotate(leg[0], rl.QuaternionFromAxisAngle(up, yaw*.36))
			p[leg[1]].Translation = rl.Vector3Add(p[leg[1]].Translation, rl.Vector3Scale(shift, .5))
		}
	}

	arm := r.arms[1]
	rotate(arm[0], rotation)
	center := rl.Vector3Lerp(p[arm[0]].Translation, p[r.arms[0][0]].Translation, .5)
	shoulder := rl.Vector3Lerp(center, p[arm[0]].Translation, 1.26)
	// In the guardian socket, local -X points along the blade.
	forward := v3(0, 0, 1)
	axis := up
	handAngle := -1.24 + 2.18*swingEase((t-.35)/.42)
	bladeAngle := -1.86 + 3.72*swingEase((t-.42)/.36)
	pole := v3(-.65, -1, -.28)
	if overhead {
		axis = right
		handAngle = -1.34 + 2.05*swingEase((t-.36)/.36)
		bladeAngle = -2.18 + 3.12*swingEase((t-.37)/.362)

		pole = v3(-1, -.5, .1)
	}
	dir := rl.Vector3RotateByQuaternion(forward, rl.QuaternionFromAxisAngle(axis, handAngle))
	if overhead {
		dir.X = .19
	} else {
		dir.Y = -.30 + .24*reach
	}
	target := rl.Vector3Add(shoulder, rl.Vector3Scale(rl.Vector3Normalize(dir), .62+.25*reach))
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
	delta := rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(axis, bladeAngle), align)
	delta = rl.QuaternionSlerp(rl.Quaternion{W: 1}, delta, weight)
	for _, i := range []int{r.grip, arm[2]} {
		p[i].Rotation = rl.QuaternionMultiply(delta, p[i].Rotation)
	}
}
