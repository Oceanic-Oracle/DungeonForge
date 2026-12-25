package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const (
	spearArmLength = .358
	spearLegLength = .447
	// The pike mesh extends 2.91 m backwards from its exact tip. This
	// single grip is inside the existing leather wrapping (1.02..2.32).
	// Never let an IK reach clamp slide the shaft through the gauntlet.
	spearGripDistance = 1.68
)

// The server keeps PhaseTick when entering recover. Retain the last observed
// motion only for that attack, so a reconnect cannot invent a follow-through.
type spearAction struct {
	state string
	start uint64
}

func (g *PrimitiveGeometry) spearMotion(e p.EnemyState, tick float64) spearAction {
	a := spearAction{e.State, e.PhaseTick}
	if _, n := config.SpearTiming(e.State); n > 0 && !e.Dead {
		if g.spearActions == nil {
			g.spearActions = make(map[p.EntityID]spearAction)
		}
		g.spearActions[e.ID] = a
	} else if last, ok := g.spearActions[e.ID]; ok {
		wind, n := config.SpearTiming(last.state)
		age := tick - float64(last.start)
		if !e.Dead && e.State == "recover" && e.PhaseTick == last.start && age >= float64(wind+n) && age < float64(wind+n+config.SpearRecoveryLock) {
			return last
		}
		delete(g.spearActions, e.ID)
	}
	return a
}

type spearPose struct {
	hip, chest, head, shield                      rl.Matrix
	shoulders, elbows, hands, thighs, knees, feet [2]point3
	tip                                           point3
}

// Solve a two-link chain in the plane selected by the elbow/knee pole.
func spearBend(a, b, pole point3, length float32) (point3, point3) {
	delta := rl.Vector3Subtract(b, a)
	d := min(rl.Vector3Length(delta), 2*length-.002)
	axis := rl.Vector3Normalize(delta)
	if d < .001 {
		axis = v3(0, 0, 1)
		d = .001
	}
	end := rl.Vector3Add(a, rl.Vector3Scale(axis, d))
	bend := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(axis, pole))))
	if rl.Vector3LengthSqr(bend) < .01 {
		bend = rl.Vector3Normalize(rl.Vector3CrossProduct(axis, v3(1, 0, 0)))
	}
	if rl.Vector3LengthSqr(bend) < .01 {
		bend = v3(0, 1, 0)
	}
	h := float32(math.Sqrt(float64(max(0, length*length-.25*d*d))))
	return rl.Vector3Add(rl.Vector3Lerp(a, end, .5), rl.Vector3Scale(bend, h)), end
}

// Constrain the gauntlet to a sphere around the exact authoritative tip.
// If the preferred grip lies beyond arm reach, pick the nearest point on
// the grip sphere/arm-reach intersection circle instead of sliding a hand
// forward/backwards on the shaft. The shader mesh and collision tip use
// precisely the same axis and the same fixed leather grip.
func spearGrip(shoulder, tip, preferred point3) point3 {
	const reach = 2*spearArmLength - .004
	axis := rl.Vector3Normalize(rl.Vector3Subtract(preferred, tip))
	if rl.Vector3LengthSqr(axis) < .01 {
		axis = v3(0, 0, -1)
	}
	goal := rl.Vector3Add(tip, rl.Vector3Scale(axis, spearGripDistance))
	if rl.Vector3Distance(goal, shoulder) <= reach {
		return goal
	}
	delta := rl.Vector3Subtract(shoulder, tip)
	d := rl.Vector3Length(delta)
	if d < .001 {
		return goal
	}
	axis = rl.Vector3Scale(delta, 1/d)
	along := (spearGripDistance*spearGripDistance - reach*reach + d*d) / (2 * d)
	along = max(-spearGripDistance, min(spearGripDistance, along))
	center := rl.Vector3Add(tip, rl.Vector3Scale(axis, along))
	r := float32(math.Sqrt(float64(max(0, spearGripDistance*spearGripDistance-along*along))))
	offset := rl.Vector3Subtract(goal, center)
	side := rl.Vector3Normalize(rl.Vector3Subtract(offset, rl.Vector3Scale(axis, rl.Vector3DotProduct(offset, axis))))
	if rl.Vector3LengthSqr(side) < .01 {
		side = rl.Vector3Normalize(rl.Vector3CrossProduct(axis, v3(0, 1, 0)))
	}
	if rl.Vector3LengthSqr(side) < .01 {
		side = v3(1, 0, 0)
	}
	return rl.Vector3Add(center, rl.Vector3Scale(side, r))
}

// During a committed attack the entire visible blade follows the radial
// collision segment, not merely its tip. Pick an orientation in that
// vertical plane while preserving the one fixed grip distance.
func spearRadialGrip(shoulder, tip, preferred point3) point3 {
	u := rl.Vector3Normalize(v3(tip.X, 0, tip.Z))
	if rl.Vector3LengthSqr(u) < .01 {
		return spearGrip(shoulder, tip, preferred)
	}
	const reach = 2*spearArmLength - .012
	dy := max(float32(-1.3), min(float32(1.3), preferred.Y-tip.Y))
	desired := rl.Vector3Add(rl.Vector3Scale(u, -float32(math.Sqrt(float64(spearGripDistance*spearGripDistance-dy*dy)))), v3(0, dy, 0))
	at := func(axis point3) point3 {
		return rl.Vector3Add(tip, rl.Vector3Scale(rl.Vector3Normalize(axis), spearGripDistance))
	}
	if q := at(desired); rl.Vector3Distance(q, shoulder) <= reach {
		return q
	}
	s := rl.Vector3Subtract(shoulder, tip)
	close := rl.Vector3Add(rl.Vector3Scale(u, min(float32(-.04), rl.Vector3DotProduct(s, u))), v3(0, s.Y, 0))
	best := at(close)
	if rl.Vector3Distance(best, shoulder) > reach {
		return best
	}
	lo, hi := float32(0), float32(1)
	for range 12 {
		mid := (lo + hi) * .5
		q := at(rl.Vector3Lerp(rl.Vector3Normalize(desired), rl.Vector3Normalize(close), mid))
		if rl.Vector3Distance(q, shoulder) <= reach {
			best = q
			hi = mid
		} else {
			lo = mid
		}
	}
	return best
}

// The body changes posture on the same fractional shared attack clock as
// collision. The active motion is sharp; the weapon never starts moving
// along some separate clip with a different contact frame.
func spearPhases(a spearAction, tick float64) (w, drive, release float32) {
	wind, n := config.SpearTiming(a.state)
	if n == 0 {
		return
	}
	age := float32(tick - float64(a.start))
	w = animStep(age / float32(wind))
	drive = animStep((age - float32(wind)) / float32(max(1, n-1)))
	release = animStep((age - float32(wind+n)) / float32(config.SpearRecoveryLock))
	return
}

func spearFootTargets(e p.EnemyState, a spearAction, tick float64) [2]point3 {
	w, drive, release := spearPhases(a, tick)
	w, drive = w*(1-release), drive*(1-release)
	base := float32(.13) * (1 - min(1, e.Velocity.Length()/1.6))
	front, width := base+.16*w+.10*drive, .205+.055*w
	if a.state == "brace" {
		front = base + .23*w
	}
	if a.state == "sweep" {
		front = base + .15*w
		width += .035 * w
	}
	return [2]point3{v3(-width, .126, -front-.045*w), v3(width, .126, front)}
}

func poseSpear(e p.EnemyState, a spearAction, tick float64, reaction rigReaction) spearPose {
	return poseSpearFeet(e, a, tick, reaction, spearFootTargets(e, a, tick))
}

func poseSpearFeet(e p.EnemyState, a spearAction, tick float64, reaction rigReaction, feet [2]point3) spearPose {
	age := float32(tick - float64(a.start))
	_, n := config.SpearTiming(a.state)
	windup, drive, release := spearPhases(a, tick)
	w, t := windup*(1-release), drive*(1-release)
	phase := undeadIdlePhase(tick*.12 + float64(e.ID%31))
	lift := max(feet[0].Y, feet[1].Y) - .126
	bob := .012*animSin(phase) + .024*min(1, max(0, lift/.14))
	drop, lean, twist := float32(0), float32(.08), float32(-.20)
	shift := float32(0)
	grip := v3(-.40, 1.10+bob, .02)
	shield := v3(.36, 1.16+bob, .44)
	height := float32(1.33) + .008*animSin(phase)
	move := e.Velocity
	motionSpeed := min(1, move.Length()/3.6)
	if n == 0 || release > 0 {
		f := e.Aim.Sub(e.Position).Normalize()
		right := p.Vec2{X: f.Y, Y: -f.X}
		lean += .095 * move.Dot(f) / max(float32(3.6), move.Length())
		twist += .12 * move.Dot(right) / max(float32(3.6), move.Length())
		drop -= .035 * motionSpeed
		shield.Y += .035 * motionSpeed
	}
	switch a.state {
	case "spear_lunge", "thrust":
		power := float32(.68)
		if a.state == "spear_lunge" {
			power = 1
		}
		// Coil over the rear leg, draw the spear back with the shield
		// raised; then a sudden low torso drive behind the real tip.
		drop += power * (.12*w + .065*t)
		lean += power * (-.27*w + .68*t)
		twist += -.35*w + .66*t
		shift += power * (-.11*w + .30*t)
		grip = rl.Vector3Add(grip, v3(.08*t, .075*w-.08*t, -.52*w+1.00*t))
		shield = rl.Vector3Add(shield, v3(.07*t, .17*w-.14*t, .135*w-.18*t))
		height += (1.08 - height) * w
	case "brace":
		drop += .16 * w
		lean += .19 * w
		twist += .18 * w
		shift -= .085 * w
		grip = rl.Vector3Add(grip, v3(.09*w, -.19*w, .33*w))
		shield = rl.Vector3Add(shield, v3(-.14*w, .13*w, .24*w))
		height += (1.06 - height) * w
	case "sweep":
		drop += .19 * w
		lean += .30 * w
		twist += .89*w - 1.42*t
		shift += .065 * w
		grip = rl.Vector3Add(grip, v3(.31*w-.36*t, -.36*w, .28*w))
		shield = rl.Vector3Add(shield, v3(.14*w, .03*w, -.25*w+.25*t))
		height += (.38 - height) * w
	}
	var pose spearPose
	// Maintain each locked ankle by lowering the pelvis when a wider
	// stance/committed lunge demands it; do not extend the shin bones.
	weightShift := min(.05, max(-.05, (feet[0].Y-feet[1].Y)*.32))
	hip := v3(weightShift, .855+bob-drop, shift)
	hipYaw := twist * .42
	maxHip := hip.Y
	for i, k := range []float32{-1, 1} {
		thigh := jointPoint(jointAt(hip, hipYaw, 0), .126*k, 0, 0)
		dx, dz := thigh.X-feet[i].X, thigh.Z-feet[i].Z
		h := feet[i].Y + float32(math.Sqrt(float64(max(0, (2*spearLegLength-.008)*(2*spearLegLength-.008)-dx*dx-dz*dz)))) - .006
		maxHip = min(maxHip, h)
	}
	hip.Y = max(.40, maxHip)
	pose.hip = jointAt(hip, hipYaw, 0)
	center := jointPoint(jointAt(hip, 0, lean), 0, .538, 0)
	offset := rl.Vector3Add(reaction.shoulders, rl.Vector3Scale(reaction.wave, .83))
	center = rl.Vector3Add(center, offset)
	pose.chest = jointAt(center, twist, lean+offset.Z)
	tip := config.SpearTip(a.state, p.Vec2{Y: 1}, age)
	pose.tip = rl.Vector3Lerp(v3(tip.X, height, tip.Y), v3(0, height, 1.45), release)
	if a.state == "sweep" && release > 0 {
		angle := math.Atan2(float64(tip.X), float64(tip.Y)) * float64(1-release)
		radius := tip.Length()*(1-release) + 1.45*release
		pose.tip.X, pose.tip.Z = radius*float32(math.Sin(angle)), radius*float32(math.Cos(angle))
	}
	kick := rl.Vector3Add(reaction.weapon, rl.Vector3Scale(reaction.wave, .62))
	if n == 0 || release > 0 {
		pose.tip = rl.Vector3Add(pose.tip, rl.Vector3Scale(kick, 1-w))
	}
	// In an extreme reach the torso takes the tiny extra displacement,
	// not an invisible extension of the spear hand or arm. Normal
	// poses sit inside both spheres without this correction.
	shoulder := jointPoint(pose.chest, -.254, 0, 0)
	toTip := rl.Vector3Subtract(pose.tip, shoulder)
	d := rl.Vector3Length(toTip)
	if d > .001 {
		const inner = spearGripDistance - (2*spearArmLength - .012)
		const outer = spearGripDistance + (2*spearArmLength - .012)
		correction := d - max(inner, min(outer, d))
		if abs32(correction) > .0001 {
			center = rl.Vector3Add(center, rl.Vector3Scale(toTip, correction/d))
			pose.chest = jointAt(center, twist, lean+offset.Z)
		}
	}
	preferredGrip := rl.Vector3Add(grip, kick)
	lockedGrip := float32(0)
	if n > 0 {
		lockedGrip = animStep(windup) * (1 - release)
	}
	if lockedGrip > 0 {
		shoulder = jointPoint(pose.chest, -.254, 0, 0)
		radial := spearRadialGrip(shoulder, pose.tip, preferredGrip)
		preferredGrip = rl.Vector3Lerp(preferredGrip, radial, lockedGrip)
		if lockedGrip >= .9999 {
			// With the blade plane locked at actual contact, make its
			// last small reach correction in the shoulder, not the pike.
			delta := rl.Vector3Subtract(radial, shoulder)
			d := rl.Vector3Length(delta)
			if d > 2*spearArmLength-.012 {
				center = rl.Vector3Add(center, rl.Vector3Scale(delta, (d-(2*spearArmLength-.012))/d))
				pose.chest = jointAt(center, twist, lean+offset.Z)
			}
		}
	}
	skull := jointPoint(pose.chest, 0, .219, .066)
	skull = rl.Vector3Add(skull, rl.Vector3Subtract(rl.Vector3Add(reaction.head, reaction.wave), offset))
	pose.head = jointAt(skull, twist*.27, lean*.30+reaction.head.Z)
	for i, k := range []float32{-1, 1} {
		pose.shoulders[i] = jointPoint(pose.chest, .254*k, 0, 0)
		goal := preferredGrip
		if i == 0 {
			goal = spearGrip(pose.shoulders[i], pose.tip, goal)
		} else {
			goal = rl.Vector3Add(shield, kick)
		}
		pose.elbows[i], pose.hands[i] = spearBend(pose.shoulders[i], goal, v3(.84*k, -1, -.28), spearArmLength)
		pose.thighs[i] = jointPoint(pose.hip, .126*k, 0, 0)
		pose.knees[i], pose.feet[i] = spearBend(pose.thighs[i], feet[i], v3(.10*k, 0, 1), spearLegLength)
	}
	pose.shield = jointAt(pose.hands[1], .21+twist*.32, -.13-.14*w)
	return pose
}
