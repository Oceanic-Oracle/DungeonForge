package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Solve the elbow/knee in the plane selected by pole. Cap the reach instead
// of stretching the limb when the target is past the fingertips.
func bentLimb(start, goal, pole point3, upper, lower float32) (point3, point3) {
	d := rl.Vector3Subtract(goal, start)
	axis := rl.Vector3Normalize(d)
	distance := min(upper+lower-.001, max(float32(math.Abs(float64(upper-lower)))+.001, rl.Vector3Length(d)))
	along := (upper*upper - lower*lower + distance*distance) / (2 * distance)
	across := float32(math.Sqrt(float64(max(0, upper*upper-along*along))))
	normal := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(pole, axis))))
	elbow := rl.Vector3Add(start, rl.Vector3Add(rl.Vector3Scale(axis, along), rl.Vector3Scale(normal, across)))
	return elbow, rl.Vector3Add(start, rl.Vector3Scale(axis, distance))
}

type ghoulMotion struct {
	lift, coil, dive, air, jaw, lean, twist, feed float32
	rake                                          [2]float32
}

func ghoulMotionAt(e p.EnemyState, tick float64) ghoulMotion {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	u := min(1, age/float32(max(e.ImpactTick, e.PhaseTick+1)-e.PhaseTick))
	var m ghoulMotion
	switch e.State {
	case "bite_ready":
		m.coil = animStep(age / config.GhoulWindup)
		m.jaw = animStep((age/config.GhoulWindup - .2) / .8)
	case "leap":
		f := min(1, max(0, (age-config.GhoulWindup)/config.GhoulFlight))
		// The committed speed encodes remaining travel, including a stationary bite.
		m.air = 4 * f * (1 - f) * min(1, e.Velocity.Length()/10)
		m.lift = .59 * m.air
		m.coil = 1 - animStep(f*3.4)
		m.dive = animStep(f * 2.7)
		m.jaw = 1 - animStep((f-.72)/.28)
	case "land":
		m.dive = 1 - animStep(age/11)
		m.coil = .55 * animSin(math.Pi*min(1, age/10))
	case "devour":
		m.feed = animStep(age/7) * animStep((config.GhoulDevourTicks-age)/7)
		m.coil = m.feed
		m.jaw = m.feed * (.53 + .47*animSin(age*.69))
	case "claw":
		m.rake[0] = u
	case "claw_return":
		m.rake = [2]float32{1 + u, u}
	case "rake_end":
		m.rake[1] = 1 + min(1, age/9)
	case "stunned":
		m.coil = .67
	}
	for i, f := range m.rake {
		k := float32(i*2 - 1)
		pull, cut, release := animStep(f/.53), animStep((f-.5)/.5), animStep((f-1)/.66)
		m.twist += k * (.44*pull - .94*cut + .5*release)
		m.lean += cut - release
		m.jaw += .4 * (pull - release)
	}
	return m
}

func ghoulHand(k, f, reach float32, rest point3) point3 {
	// Wind past the shoulder, rake diagonally through the target, then follow
	// through across the chest while the opposite shoulder winds up.
	draw := v3(k*.86, 1.26, .04)
	impact := v3(.21*k, .94, reach)
	finish := v3(-k*.33, .46, .52)
	switch {
	case f <= .5:
		return rl.Vector3Lerp(rest, draw, animStep(f*2))
	case f <= 1:
		u := (f - .5) * 2
		q := rl.Vector3Lerp(draw, impact, animStep(u))
		q.Z += .21 * animSin(u*math.Pi)
		return q
	case f <= 1.28:
		return rl.Vector3Lerp(impact, finish, animStep((f-1)/.28))
	default:
		return rl.Vector3Lerp(finish, rest, animStep((f-1.28)/.56))
	}
}

const (
	ghoulScale  = 1.075
	ghoulStride = 2.16
)

// Keep the supporting foot fixed in world space, lifting only the
// returning foot. The opposite leg is half a cycle ahead.
func ghoulStep(cycle float64) (forward, lift float32) {
	const stance = .4
	const half = ghoulStride * stance / (2 * ghoulScale)
	u := float32(cycle - math.Floor(cycle))
	if u < stance {
		return half - u*ghoulStride/ghoulScale, 0
	}
	t := (u - stance) / (1 - stance)
	arc := animSin(t * math.Pi)
	return half * (2*animStep(t) - 1), .171 * arc * arc
}

func drawGhoul(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	if e.State == "bite_ready" {
		e.Aim = e.SwarmPoint
	}
	face := g.swarmFacing(e, tick)
	m := ghoulMotionAt(e, tick)
	yaw := face.yaw
	root := modelTransform(worldPosition(e.Position, m.lift+hordeLift(e, tick)), v3(ghoulScale, ghoulScale, ghoulScale), yaw)
	rig := rigFor(g, s, &g.ghoul, carveGhoul, root)
	defer rig.finish()
	if e.Dead {
		delete(g.poses, e.ID)
		fall := animStep(float32(tick-float64(e.PhaseTick)) / 13)
		if s != nil {
			s.contact(worldPosition(e.Position, 0), .43+.18*fall, .57+.4*fall, yaw, 160)
		}
		fallenGhoul(rig, fall)
		return
	}
	if s != nil {
		s.contact(worldPosition(e.Position, 0), .43, .57, yaw, uint8(160-88*m.air))
	}
	t := undeadIdlePhase(tick)
	step := animStep(face.walk)
	stride := animSin(float32(face.gait)*2*math.Pi+1.89) * step
	breath := .022 * animSin(.17*t+float32(e.ID))
	hip := v3(-.052*m.twist+.036*stride, .746+breath-.242*m.coil-.072*m.dive-.05*stride*stride, -.08-.16*m.coil+.055*m.dive+.08*m.lean)
	chest := jointAt(hip, m.twist-.155*stride, .30+.12*step+.4*m.coil+.68*m.dive+.25*m.lean+.52*m.feed+.17*m.air)
	rig.draw(ghPelvis, jointAt(hip, .13*stride, 0), .04)
	rig.draw(ghChest, chest, .11)
	// Neck extends at contact, keeping the eyes on the target through the twist.
	neck := jointPoint(chest, 0, .49, .224)
	neck.Z += .103 * m.dive
	neck.Y += .044 + .069*m.jaw - .18*m.feed + .038*m.feed*animSin(t*.69)
	skull := jointAt(neck, m.twist*.36, -.19-.24*m.jaw+.25*m.dive+.64*m.feed)
	rig.draw(ghHead, skull, .12)
	mandible := jointAt(jointPoint(skull, 0, -.116, 0), m.twist*.36, -.13+.55*m.jaw+.25*m.dive+.64*m.feed)
	rig.draw(ghJaw, mandible, .07)
	rig.draw(ghEyes, skull, 1.1+.44*m.jaw)
	reach := max(.49, min(1.14, e.Aim.Distance(e.Position)/ghoulScale-.5))
	for i, k := range []float32{-1, 1} {
		thigh := rl.Vector3Add(hip, v3(.107*k, 0, 0))
		forward, lift := ghoulStep(face.gait + .5*float64(i))
		// Feet travel along the real approach instead of through the
		// opponent when an obstacle sends the ghoul sideways.
		dir := e.Velocity.Normalize()
		fwd := p.Vec2{X: kingSin(yaw), Y: kingCos(yaw)}
		right := p.Vec2{X: fwd.Y, Y: -fwd.X}
		side, along := dir.Dot(right), dir.Dot(fwd)
		if along < 0 {
			side, along = -side, -along
		}
		foot := v3(.181*k+forward*step*side, .082+lift*step+.12*m.air, -.078+forward*step*along-.53*m.air+.085*m.lean*k)
		knee, foot := bentLimb(thigh, foot, v3(.32*k, 0, 1), .417, .409)
		rig.limb(ghThigh, thigh, knee, .05)
		rig.limb(ghShin, knee, foot, .06)
		rig.draw(ghFoot, jointAt(foot, .14*k+.45*side*step, .7*m.air), .06)
		shoulder := jointPoint(chest, .212*k, .441, .003)
		hand := v3(.393*k, .553+.117*max(0, k*stride)-.208*m.coil+.47*m.air-.13*m.dive, .344+.355*k*stride-.062*m.coil+.49*m.dive)
		if m.feed > 0 {
			food := min(1.18, e.Aim.Distance(e.Position)/ghoulScale)
			hand = rl.Vector3Lerp(hand, v3(.19*k, .2+.07*m.jaw, food-.12), m.feed)
		}
		hand = ghoulHand(k, m.rake[i], reach, hand)
		elbow, wrist := bentLimb(shoulder, hand, v3(k, .32, -.78), .413, .48)
		rig.limb(ghUpper, shoulder, elbow, .1)
		rig.limb(ghFore, elbow, wrist, .11)
		rig.draw(ghClaws, jointAt(wrist, -.24*k, .27-.18*m.air), .23)
		if !rig.shadow && m.rake[i] > .65 && m.rake[i] < 1.32 {
			clawTrace(root, k, m.rake[i], reach)
		}
	}
	if !rig.shadow && m.feed > 0 {
		// Draw the drain from the actual corpse to the animated mouth.
		at := worldPosition(e.Aim, .15)
		mouth := jointPoint(rl.MatrixMultiply(skull, root), 0, -.08, .23)
		for i := range 9 {
			u := float32(math.Mod((tick-float64(e.PhaseTick))/14+float64(i)/9, 1))
			q := rl.Vector3Lerp(at, mouth, u)
			q.Y += .18 * animSin(u*math.Pi)
			q.X += .14 * (1 - u) * animSin(9*u+float32(i)*2.4)
			rl.DrawSphereEx(q, .042*m.feed*animSin(math.Pi*u), 4, 5, rgb(0xc0fa73))
		}
	}
}

// Hips drop first. The shoulders roll back, the head tips to one side,
// and the limbs settle asymmetrically around the original hit position.
func fallenGhoul(rig carvedRig, fall float32) {
	mix := func(a, b point3) point3 { return rl.Vector3Lerp(a, b, fall) }
	hip := mix(v3(0, .746, -.08), v3(0, .18, 0))
	chest := jointAt(hip, .11*fall, .3-1.77*fall)
	rig.draw(ghPelvis, jointAt(hip, 0, -1.38*fall), 0)
	rig.draw(ghChest, chest, 0)
	neck := jointPoint(chest, 0, .53, .224-.21*fall)
	skull := rl.MatrixMultiply(rl.MatrixRotateZ(-.84*fall), jointAt(neck, 0, -.19-1.31*fall))
	rig.draw(ghHead, skull, 0)
	jaw := jointAt(v3(0, -.116, 0), 0, .06+.33*fall)
	rig.draw(ghJaw, rl.MatrixMultiply(jaw, skull), 0)
	for _, k := range []float32{-1, 1} {
		thigh := rl.Vector3Add(hip, v3(.107*k, 0, 0))
		knee := mix(v3(.18*k, .4, .14), v3(.265*k, .19+.073*k, .362))
		foot := mix(v3(.18*k, .083, -.08), v3(.305*k-.103, .096, .74-.05*k))
		rig.limb(ghThigh, thigh, knee, 0)
		rig.limb(ghShin, knee, foot, 0)
		rig.draw(ghFoot, jointAt(foot, k*(.24+.83*fall), -1.22*fall), 0)
		shoulder := jointPoint(chest, .212*k, .441, .003)
		elbow := mix(v3(.405*k, .823, -.064), v3(.556*k, .11, -.307-.147*k))
		wrist := mix(v3(.393*k, .553, .344), v3(.772*k, .104, .031-.273*k))
		rig.limb(ghUpper, shoulder, elbow, 0)
		rig.limb(ghFore, elbow, wrist, 0)
		rig.draw(ghClaws, jointAt(wrist, k*(-.24+.81*fall), .27-1.27*fall), 0)
	}
}

// Three short, tapered cuts follow the fingers, ending at their actual sweep.
func clawTrace(root rl.Matrix, k, f, reach float32) {
	for j := -1; j <= 1; j++ {
		var last point3
		for i := 0; i <= 7; i++ {
			u := float32(i) / 7
			q := ghoulHand(k, max(.5, f-u*.29), reach, point3{})
			tip := jointPoint(root, q.X+.055*k*float32(j), q.Y-.12+.069*float32(j), q.Z+.25)
			if i > 0 {
				rl.DrawCylinderEx(last, tip, .021*(1.15-u), .021*(1-u), 4, rl.Fade(rgb(0xffc28a), (.97-u*.84)*(1-animStep((f-1)/.32))))
			}
			last = tip
		}
	}
}
