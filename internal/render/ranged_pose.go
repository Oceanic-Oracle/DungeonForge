package render

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const crystalHeight = .823

// Draw the staff shoulder back, then follow the release into a small lean.
func clericBodyMotion(t float32, running bool) (turn, lean float32) {
	windup := swingEase(t/.24) * (1 - swingEase((t-.24)/.21))
	reach := swingEase((t-.24)/.26) * (1 - swingEase((t-.51)/.43))
	if running {
		windup *= .7
		reach *= .7
	}
	return .19*reach - .12*windup, .095*reach - .035*windup
}

func (r *cryptRig) castPose(poses []rl.Transform, t float32, running bool) {
	turn, lean := clericBodyMotion(t, running)
	if turn == 0 && lean == 0 {
		return
	}
	pivot := poses[r.hip].Translation
	q := rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(v3(0, 1, 0), turn), rl.QuaternionFromAxisAngle(v3(1, 0, 0), lean))
	rotate := func(i int) {
		p := &poses[i]
		rel := rl.Vector3Subtract(p.Translation, pivot)
		p.Translation = rl.Vector3Add(pivot, rl.Vector3RotateByQuaternion(rel, q))
		p.Rotation = rl.QuaternionMultiply(q, p.Rotation)
	}
	// Follow the neck without changing the direction of the gaze.
	neck := rl.Vector3Lerp(poses[r.arms[0][0]].Translation, poses[r.arms[1][0]].Translation, .5)
	rel := rl.Vector3Subtract(neck, pivot)
	poses[r.head].Translation = rl.Vector3Add(poses[r.head].Translation, rl.Vector3Subtract(rl.Vector3RotateByQuaternion(rel, q), rel))
	rotate(r.chest)
	for _, arm := range r.arms {
		for _, joint := range arm {
			rotate(joint)
		}
	}
	rotate(r.grip)
}

func (r *cryptRig) runningArm(joint int, original, shoulder point3, scale float32) point3 {
	var offset point3
	switch joint {
	case r.arms[1][1]:
		offset = v3(-.14, -.24, .08)
		if r.ranger {
			offset = v3(-.27, -.26, .125)
		}
	case r.grip, r.arms[1][2]:
		offset = v3(-.16, -.18, .43)
		if r.ranger {
			offset = v3(-.27, -.45, .35)
		}
	default:
		return original
	}
	return rl.Vector3Add(shoulder, rl.Vector3Scale(offset, 1/scale))
}

func bowLimb(side, t float32) point3 {
	return v3(0, side*t*.754, -.23*t*t+.029*float32(math.Sin(float64(t)*6)))
}

func bowParts() (rl.Mesh, rl.Mesh) {
	var cord, arrow sculpture
	cord.rod(ivory, point3{}, v3(0, 1, 0), .007, .007, 5)
	arrow.rod(0x958868, point3{}, v3(0, 0, .81), .013, .013, 6)
	arrow.rod(0x858780, v3(0, 0, .79), v3(0, 0, view.RangerArrowLength), .043, 0, 5)
	arrow.rod(0x805831, v3(0, 0, .02), v3(0, 0, .15), .035, .014, 5)
	return cord.upload(), arrow.upload()
}

type bowPose struct {
	grip, nock, palm, elbow, gripElbow point3
	transform                          rl.Matrix
	shoulderDrop                       float32
	loaded                             bool
}

func rangerBow(grip, gripElbow, palm, elbow point3, t, run float32) bowPose {
	// Keep the forearm outside the string throughout the lift. The wrist
	// turns as the elbow opens, before the drawing hand starts pulling.
	ready := swingEase(t/.22) * swingEase((1-t)/.35)
	pull := swingEase((t - .22) / .22)
	rest := bowLimb(1, 1).Z
	const drawDistance = .37
	// Relax the arm at rest, fading the offsets out as the actor falls.
	idle := (1 - run) * swingEase((grip.Y-.35)/.30)
	shift := rl.Vector3Scale(v3(-.025, -.055, -.065), run)
	grip = rl.Vector3Add(grip, rl.Vector3Add(shift, rl.Vector3Scale(v3(0, -.18, -.09), idle)))
	gripElbow = rl.Vector3Add(gripElbow, rl.Vector3Add(rl.Vector3Scale(shift, .5), rl.Vector3Scale(v3(.065, -.11, -.02), idle)))
	arm := rl.Vector3Subtract(gripElbow, grip)
	grip = rl.Vector3Lerp(grip, v3(config.BowSide, config.BowHeight, view.RangerNockForward-rest+drawDistance), ready)
	gripElbow = rl.Vector3Add(grip, rl.Vector3Lerp(arm, v3(-.175, .025, -.31), ready))
	// Flatten the bow as a fallen hand nears the floor.
	low := swingEase((.65 - grip.Y) / .56)
	turn := max((.71-.10*run)*(1-ready), low*math.Pi/2)
	tilt := max((1.02-.08*run)*(1-ready), low*math.Pi/2)
	rotation := rl.MatrixMultiply(rl.MatrixRotateY(turn), rl.MatrixRotateX(-tilt))
	transform := rl.MatrixMultiply(rotation, rl.MatrixTranslate(grip.X, grip.Y, grip.Z))
	hand := rl.Vector3Transform(v3(0, 0, rest-drawDistance*pull), transform)
	nock := rl.Vector3Lerp(hand, rl.Vector3Transform(v3(0, 0, rest), transform), swingEase((t-.5)/.065))
	palm = rl.Vector3Lerp(palm, hand, ready)
	elbow = rl.Vector3Lerp(elbow, v3(.16, config.BowHeight+.07, hand.Z-.08), ready)
	return bowPose{
		grip: grip, nock: nock, palm: palm, elbow: elbow, gripElbow: gripElbow,
		transform: transform, shoulderDrop: (.095*idle + .025*run) * (1 - ready),
		loaded: t >= .22 && t < .5,
	}
}

func clericRecovery(t float32) float32 {
	return swingEase((t - .56) / .38)
}

func staffCast(hand point3, t float32) rl.Matrix {
	weight := swingEase((t-.12)/.32) * (1 - clericRecovery(t))
	// Pivot the shaft and move the hand with it so the crystal reaches
	// the replicated origin even while the legs play a running clip.
	tip := v3(config.StaffSide, config.StaffHeight, config.StaffForward)
	axis := rl.Vector3Normalize(v3(.15, .37, .73))
	target := rl.Vector3Subtract(tip, rl.Vector3Scale(axis, crystalHeight))
	grip := rl.Vector3Lerp(hand, target, weight)
	// Spell1 and Run use opposing wrist rotations. Carry the crystal
	// forward through both clips, lowering the shaft with a fallen hand.
	ready := rl.Vector3Normalize(v3(.55, .71, .44))
	dir := rl.Vector3Normalize(rl.Vector3Lerp(ready, axis, weight))
	if height := max(0, (grip.Y-.04)/.966); dir.Y > height {
		horizontal := rl.Vector3Normalize(v3(dir.X, 0, dir.Z))
		dir = rl.Vector3Scale(horizontal, float32(math.Sqrt(float64(1-height*height))))
		dir.Y = height
	}
	rot := rl.MatrixTranspose(rl.QuaternionToMatrix(rl.QuaternionFromVector3ToVector3(v3(0, 1, 0), dir)))
	return rl.MatrixMultiply(rot, rl.MatrixTranslate(grip.X, grip.Y, grip.Z))
}
