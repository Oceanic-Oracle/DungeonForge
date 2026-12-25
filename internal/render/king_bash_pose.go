package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The armored free fist loads slowly and snaps across the chest in the
// last four authoritative ticks. The sword remains the right shoulder's
// heavy burden: both its axis and anchor turn with the upper torso.
const kingBashLoad = 12. / 16
const kingBashFollowTicks = 3

func kingBashShoulder(p royalPose) royalPose {
	rest := kingCarry(0, 0)
	anchor := rest.along(.68)
	rot := rl.MatrixRotateY(-(p.twist - rest.twist))
	p = armKing(p, rl.Vector3Transform(rest.axis, rot), rl.Vector3Transform(rest.edge, rot))
	p.grip = rl.Vector3Subtract(anchor, rl.Vector3Scale(p.axis, .68))
	p.socket, p.free, p.bash = 1, 1, 1
	return p
}
func kingBashWindup() royalPose {
	p := kingCarry(0, 0)
	p.twist = .48
	p.lean = -.055
	p.stride = .20
	p.knee = .018
	p.bashHand = v3(1.02, 2.58, -.32)
	p.bashPalm = rl.Vector3Normalize(v3(.15, .94, .18))
	return kingBashShoulder(p)
}
func kingBashImpact() royalPose {
	p := kingCarry(0, 0)
	p.twist = -.42
	p.lean = .30
	p.stride = .50
	p.knee = .04
	fist := config.KingBashFist()
	p.bashHand = v3(fist.X/morgraveScale, 1.99, fist.Y/morgraveScale)
	p.bashPalm = rl.Vector3Normalize(v3(.06, .13, -1))
	return kingBashShoulder(p)
}
func kingBashFollow() royalPose {
	p := kingBashImpact()
	p.twist = -.56
	p.lean = .37
	p.stride = .57
	p.knee = .065
	p.bashHand = v3(-.20, 1.72, 1.65)
	p.bashPalm = rl.Vector3Normalize(v3(.09, .49, -.86))
	return kingBashShoulder(p)
}
func kingBashPose(start royalPose, t float32) royalPose {
	wind := kingBashWindup()
	if t < kingBashLoad {
		return blendKing(start, wind, t/kingBashLoad)
	}
	u := (t - kingBashLoad) / (1 - kingBashLoad)
	return blendKing(wind, kingBashImpact(), u)
}
func kingBashRecover(age float32) royalPose {
	follow := kingBashFollow()
	if age <= kingBashFollowTicks {
		return blendKing(kingBashImpact(), follow, age/kingBashFollowTicks)
	}
	return blendKing(follow, kingCarry(0, 0), (age-kingBashFollowTicks)/(config.KingBashRecovery-kingBashFollowTicks))
}

// Exact model-space contact socket shared with the knuckle effect. During
// the damaging snap and follow-through bash=1 and this is the drawn fist.
// Fallback to the analytically relaxed free hand during early windup.
func kingBashHand(s protocol.Snapshot) point3 {
	s = morgraveClock(s)
	p := kingPose(s)
	if p.bash >= 1 {
		return p.bashHand
	}
	pelvis := v3(0, 1.73-.78*p.beast-1.11*p.knee-.18*p.stride, .13*p.beast+.16*p.stride)
	torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
	relaxed := rl.Vector3Transform(v3(.54, -.14, 0), torso)
	return rl.Vector3Lerp(relaxed, p.bashHand, p.bash)
}

func kingBashGlove(hand, up point3, p royalPose) rl.Matrix {
	base := kingAxis(point3{}, up, 1, 1)
	baseEdge := v3(base.M0, base.M1, base.M2)
	palm := rl.Vector3Normalize(rl.Vector3Lerp(up, p.bashPalm, p.bash))
	edge := rl.Vector3Lerp(baseEdge, v3(1, 0, 0), p.bash)
	return bladeMatrix(hand, palm, edge, .88, .78)
}
