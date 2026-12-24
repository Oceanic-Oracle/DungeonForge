package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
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
		if !e.Dead && e.State == "recover" && e.PhaseTick == last.start && age >= float64(wind+n) && age < float64(wind+n+10) {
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
// The wrist is constrained before orienting the weapon, never the tip.
func spearBend(a, b, pole point3, length float32) (point3, point3) {
	delta := rl.Vector3Subtract(b, a)
	axis := rl.Vector3Normalize(delta)
	d := min(rl.Vector3Length(delta), 2*length-.002)
	end := rl.Vector3Add(a, rl.Vector3Scale(axis, d))
	bend := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(axis, pole))))
	h := float32(math.Sqrt(float64(max(0, length*length-.25*d*d))))
	return rl.Vector3Add(rl.Vector3Lerp(a, end, .5), rl.Vector3Scale(bend, h)), end
}

func poseSpear(e p.EnemyState, a spearAction, tick float64, reaction rigReaction) spearPose {
	age := float32(tick - float64(a.start))
	wind, n := config.SpearTiming(a.state)
	var windup, drive, release float32
	if n > 0 {
		windup = animStep(age / float32(wind))
		drive = animStep((age - float32(wind)) / float32(n-1))
		release = animStep((age - float32(wind+n)) / 10)
	}
	w, t := windup*(1-release), drive*(1-release)
	phase := undeadIdlePhase(tick*.39 + float64(e.ID%31))
	walk := min(1, e.Velocity.Length()) * (1 - w)
	stride := animSin(phase) * walk
	bob := .019*animSin(phase*.25) + .032*abs32(stride)
	drop, lean, twist := float32(.02), float32(.11), float32(-.23)
	front, shift := float32(.14), float32(0)
	grip := v3(-.406, 1.04+bob, .28)
	shield := v3(.362, 1.13+bob, .416)
	height := float32(1.34) + bob
	switch a.state {
	case "spear_lunge", "thrust":
		power := float32(.58)
		if a.state == "spear_lunge" {
			power = 1
		}
		drop += power * (.154*w + .038*t)
		lean += power * (-.19*w + .69*t)
		twist += -.49*w + 1.16*t
		front += power * (.11*w + .22*t)
		shift += power * (-.099*w + .255*t)
		grip = rl.Vector3Add(grip, v3(.162*t, .102*w-.108*t, -.54*w+1.49*t))
		shield = rl.Vector3Add(shield, v3(.09*t, .16*w-.261*t, .113*w-.32*t))
		height += (1.086 - height) * w
	case "brace":
		drop += .162 * w
		lean += .214 * w
		twist += .184 * w
		front += .21 * w
		grip = rl.Vector3Add(grip, v3(.111*w, -.19*w, .22*w))
		shield = rl.Vector3Add(shield, v3(-.12*w, .109*w, .193*w))
		height += (1.044 - height) * w
	case "sweep":
		drop += .262 * w
		lean += .481 * w
		twist += .95*w - 1.42*t
		front += .14 * w
		grip = rl.Vector3Add(grip, v3(.39*w-.45*t, -.452*w, .417*w))
		shield = rl.Vector3Add(shield, v3(.221*w, .025*w, -.379*w+.381*t))
		height += (.35 - height) * w
	}
	var pose spearPose
	hip := v3(stride*.045, .92+bob-drop, shift)
	pose.hip = jointAt(hip, twist*.42, 0)
	center := jointPoint(jointAt(hip, 0, lean), 0, .538, 0)
	offset := rl.Vector3Add(reaction.shoulders, rl.Vector3Scale(reaction.wave, .83))
	center = rl.Vector3Add(center, offset)
	pose.chest = jointAt(center, twist, lean+offset.Z)
	skull := jointPoint(pose.chest, 0, .219, .066)
	skull = rl.Vector3Add(skull, rl.Vector3Subtract(rl.Vector3Add(reaction.head, reaction.wave), offset))
	pose.head = jointAt(skull, twist*.29, lean*.34+reaction.head.Z)
	tip := config.SpearTip(a.state, p.Vec2{Y: 1}, age)
	pose.tip = rl.Vector3Lerp(v3(tip.X, height, tip.Y), v3(0, height, 1.45), release)
	if a.state == "sweep" && release > 0 {
		// Bring the blade back around the front knee, not across the wrist.
		angle := math.Atan2(float64(tip.X), float64(tip.Y)) * float64(1-release)
		radius := tip.Length()*(1-release) + 1.45*release
		pose.tip.X, pose.tip.Z = radius*float32(math.Sin(angle)), radius*float32(math.Cos(angle))
	}
	kick := rl.Vector3Add(reaction.weapon, rl.Vector3Scale(reaction.wave, .62))
	if n == 0 || release > 0 {
		pose.tip = rl.Vector3Add(pose.tip, rl.Vector3Scale(kick, 1-w))
	}
	if a.state == "spear_lunge" || a.state == "thrust" {
		// Keep the grip on the same leather wrap throughout the draw and drive.
		axis := rl.Vector3Normalize(rl.Vector3Subtract(grip, pose.tip))
		grip = rl.Vector3Add(pose.tip, rl.Vector3Scale(axis, 1.274))
	}
	for i, k := range []float32{-1, 1} {
		pose.shoulders[i] = jointPoint(pose.chest, .254*k, 0, 0)
		goal := grip
		if i == 1 {
			goal = shield
		}
		pose.elbows[i], pose.hands[i] = spearBend(pose.shoulders[i], rl.Vector3Add(goal, kick), v3(.84*k, -1, -.28), .358)
		pose.thighs[i] = jointPoint(pose.hip, .126*k, 0, 0)
		foot := v3(k*(.207+.083*w), .126+.151*max(0, k*animSin(phase+1.57))*walk, k*(front+.27*stride))
		if i == 1 && a.state == "spear_lunge" {
			foot.Y += .135 * animSin(drive*math.Pi) * (1 - release)
		}
		pose.knees[i], pose.feet[i] = spearBend(pose.thighs[i], foot, v3(.32*k, 0, 1), .447)
	}
	pose.shield = jointAt(pose.hands[1], .21+twist*.39, -.164-.11*w)
	return pose
}
