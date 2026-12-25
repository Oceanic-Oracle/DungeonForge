package render

import (
	"image/color"
	"math"

	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The shout is instantaneous on the server. The renderer may know about
// it while its actor clock is still interpolating the preceding snapshot.
// Only that already-confirmed event permits a short anticipation; a late
// arrival samples the current follow-through, never restarts the motion.
type guardianStomp struct {
	area                    p.Area
	weight, lift, dip, lean float32 // world metres/radians, not GLB native units
}

const stompSide = .26
const stompForward = .22

func shoutDirection(a p.Area) p.Vec2 {
	d := a.Direction.Normalize()
	if d == (p.Vec2{}) {
		d = p.Vec2{Y: 1}
	}
	return d
}

// Right sole's locked ground contact; the gameplay circle stays centered
// at Area.Center. This same socket seeds the visual impact dust.
func shoutContactPoint(a p.Area) p.Vec2 {
	d := shoutDirection(a)
	return a.Center.Add(d.Mul(stompForward)).Add(d.Perp().Mul(stompSide))
}

func stompAt(a p.Area, ticks float32) guardianStomp {
	type key struct{ tick, weight, lift, dip, lean float32 }
	keys := [...]key{
		{-3, 0, 0, 0, 0}, {-1.65, 1, .43, .015, -.07}, {-.45, 1, .15, .07, .06}, {0, 1, 0, .14, .10},
		{1.6, 1, 0, .18, .13}, {4, .92, 0, .11, .08}, {8, .56, 0, .055, .04}, {13, 0, 0, 0, 0},
	}
	if ticks < keys[0].tick || ticks >= keys[len(keys)-1].tick {
		return guardianStomp{}
	}
	for i := 1; i < len(keys); i++ {
		if ticks <= keys[i].tick {
			a0, b := keys[i-1], keys[i]
			u := swingEase((ticks - a0.tick) / (b.tick - a0.tick))
			blend := func(x, y float32) float32 { return x + (y-x)*u }
			return guardianStomp{area: a, weight: blend(a0.weight, b.weight), lift: blend(a0.lift, b.lift), dip: blend(a0.dip, b.dip), lean: blend(a0.lean, b.lean)}
		}
	}
	return guardianStomp{}
}

func (f *skillFrame) guardianStomp(h p.PlayerState) guardianStomp {
	if f == nil || h.Dead || h.Class != p.Guardian {
		return guardianStomp{}
	}
	var best guardianStomp
	for _, a := range f.snapshot.Areas {
		if a.Skill != p.Shout || a.Owner == 0 || a.Owner != h.ID || a.CastTick > f.snapshot.Tick {
			continue
		}
		stamp := stompAt(a, shoutAge(f.snapshot, a)*p.TickRate)
		if stamp.weight > 0 && (best.weight == 0 || a.CastTick >= best.area.CastTick) {
			best = stamp
		}
	}
	return best
}

// A world-anchored stance is released as the continuously moving player
// outruns the contact point. This avoids feet sliding across the old spot
// or stretched limbs while preserving the authoritative run speed.
func (s guardianStomp) plantWeight(base point3) float32 {
	traveled := p.Vec2{X: base.X, Y: base.Z}.Distance(s.area.Center)
	return s.weight * (1 - swingEase((traveled-.34)/.48))
}
func (s guardianStomp) localFoot(base point3, yaw float32, side int, ground float32) point3 {
	dir := shoutDirection(s.area)
	target := shoutContactPoint(s.area)
	if side == 0 {
		target = s.area.Center.Sub(dir.Perp().Mul(.25)).Sub(dir.Mul(.12))
	}
	d := worldPosition(target.Sub(p.Vec2{X: base.X, Y: base.Z}), 0)
	local := rl.Vector3Transform(d, rl.MatrixRotateY(yaw))
	local.Y = ground - base.Y
	if side == 1 {
		local.Y += s.lift
	}
	return local
}

// Solve a two-link leg around a forward knee pole. The planted foot stays
// at its exact advertised floor height, not at a shortened visual root.
// Small unreachable deviations are distributed down the chain, rather
// than pulling the sole off the floor or creating a backwards knee.
func stompKnee(hip, foot, oldHip, oldKnee, oldFoot point3) point3 {
	a, b := max(float32(.08), rl.Vector3Distance(oldHip, oldKnee)), max(float32(.08), rl.Vector3Distance(oldKnee, oldFoot))
	delta := rl.Vector3Subtract(foot, hip)
	length := rl.Vector3Length(delta)
	if length < .001 {
		return rl.Vector3Add(hip, v3(0, -.08, .12))
	}
	axis := rl.Vector3Scale(delta, 1/length)
	// The knee bends toward the character's forward direction. Retain the
	// original lateral bias gently, never allow the knee to invert backward.
	oldSide := rl.Vector3Subtract(oldKnee, oldHip)
	oldAxis := rl.Vector3Normalize(rl.Vector3Subtract(oldFoot, oldHip))
	oldSide = rl.Vector3Subtract(oldSide, rl.Vector3Scale(oldAxis, rl.Vector3DotProduct(oldSide, oldAxis)))
	pole := rl.Vector3Add(v3(0, 0, 1), rl.Vector3Scale(rl.Vector3Normalize(oldSide), .65))
	pole = rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(pole, axis)))
	if rl.Vector3Length(pole) < .001 {
		pole = v3(0, 1, 0)
		pole = rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(pole, axis)))
	}
	pole = rl.Vector3Normalize(pole)
	// Maintain a natural knee at extreme motion while leaving the exact
	// two endpoint coordinates unchanged. During the designed stance the
	// measured thigh and shin lengths determine the bend normally.
	if length >= a+b-.008 {
		scale := (length + .016) / (a + b)
		a *= scale
		b *= scale
	}
	safeLength := max(length, float32(math.Abs(float64(a-b)))+.001)
	along := min(length, max(0, (a*a-b*b+safeLength*safeLength)/(2*safeLength)))
	height := float32(math.Sqrt(float64(max(0, a*a-along*along))))
	return rl.Vector3Add(hip, rl.Vector3Add(rl.Vector3Scale(axis, along), rl.Vector3Scale(pole, height)))
}

type stompBody struct {
	legs         [2][3]point3
	pivot, shift point3
	rotation     rl.Quaternion
	plant        float32
}

func (b stompBody) upper(at point3) point3 {
	return rl.Vector3Add(rl.Vector3Add(b.pivot, b.shift), rl.Vector3RotateByQuaternion(rl.Vector3Subtract(at, b.pivot), b.rotation))
}
func (b stompBody) direction(dir point3) point3          { return rl.Vector3RotateByQuaternion(dir, b.rotation) }
func (b stompBody) orient(q rl.Quaternion) rl.Quaternion { return rl.QuaternionMultiply(b.rotation, q) }

// Both render modes use the same leg solution and sole target. Input leg
// positions are the sampled original animation in local world units; the
// original mixer, locomotion clock and swing state are untouched.
func (s guardianStomp) body(base point3, yaw float32, old [2][3]point3, ground float32) stompBody {
	out := stompBody{legs: old, pivot: rl.Vector3Lerp(old[0][0], old[1][0], .5), rotation: rl.Quaternion{W: 1}}
	if s.weight <= 0 {
		return out
	}
	out.plant = s.plantWeight(base)
	// Weight transfer towards the striking boot; a deep compression follows
	// actual foot contact. Mild pitch moves the whole upper body and grip as
	// one rigid group, instead of making the sword jump to another socket.
	// Recenter the hips over the two actual soles, with a bias toward the
	// striking foot. A fixed forward offset during a sword twist would
	// make the heel sit behind the pelvis and turn the stomp into a kneel.
	stance := rl.Vector3Lerp(s.localFoot(base, yaw, 0, ground), s.localFoot(base, yaw, 1, ground), .58)
	shift := v3(stance.X-out.pivot.X, 0, stance.Z-out.pivot.Z)
	if n := rl.Vector3Length(shift); n > .22 {
		shift = rl.Vector3Scale(shift, .22/n)
	}
	out.shift = rl.Vector3Scale(shift, out.plant)
	out.shift.Y = -s.dip
	out.rotation = rl.QuaternionFromAxisAngle(v3(1, 0, 0), s.lean)
	for i, leg := range old {
		hip := rl.Vector3Add(leg[0], out.shift)
		target := s.localFoot(base, yaw, i, ground)
		foot := rl.Vector3Lerp(leg[2], target, out.plant)
		knee := stompKnee(hip, foot, leg[0], leg[1], leg[2])
		// Fade back into the original simultaneous run/sword pose smoothly.
		knee = rl.Vector3Lerp(rl.Vector3Add(leg[1], rl.Vector3Scale(out.shift, .5)), knee, max(out.plant, s.weight*.65))
		out.legs[i] = [3]point3{hip, knee, foot}
	}
	return out
}

// Voxel uses the same hip, knee and sole targets with its exact box boot
// centre height. Index 0 is the support (+X) leg, index 1 strikes (-X).
func stompVoxelLegs(velocity p.Vec2, id p.EntityID, width float32) [2][3]point3 {
	left, right := view.StepPose{}, view.StepPose{}
	if velocity.Length() >= .1 {
		left, right = view.GaitPose(motionPhase(velocity, id))
	}
	var legs [2][3]point3
	for i, pose := range []view.StepPose{right, left} {
		side := float32(1-2*i) * .16
		footY := float32(.08) + pose.Lift*.22
		footZ := pose.Stride * .32
		kneeY := (.7+footY)*.52 + pose.Knee*.06
		kneeZ := footZ*.35 + pose.Knee*.12
		legs[i] = [3]point3{v3(side, .7, 0), v3(side, kneeY, kneeZ), v3(side, footY, footZ)}
	}
	return legs
}
func (r *Renderer) drawStompVoxelLegs(base point3, yaw, width float32, tintColor color.RGBA, body stompBody) {
	// Retain the existing ghost tint logic.
	tint := r.modelTint(tintColor)
	mat := modelTransform(base, v3(1, 1, 1), yaw)
	for _, leg := range body.legs {
		hip, knee, foot := rl.Vector3Transform(leg[0], mat), rl.Vector3Transform(leg[1], mat), rl.Vector3Transform(leg[2], mat)
		rl.DrawCylinderEx(hip, knee, width, width, 4, tint)
		rl.DrawCylinderEx(knee, foot, width*.85, width*.85, 4, tint)
		r.modelCube(base, yaw, leg[1].X, leg[1].Y, leg[1].Z, width*2.2, width*2.2, width*2.2, tintColor)
		r.modelCube(base, yaw, leg[2].X, leg[2].Y, leg[2].Z+.06, width*2.4, width*1.4, width*4, tintColor)
	}
}
