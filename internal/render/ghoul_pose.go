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

const (
	ghoulScale  = 1.075
	ghoulStride = 2.16
	ghoulStance = .36
)

type ghoulMotion struct {
	lift, coil, dive, air, jaw, lean, twist, feed float32
	land, tug, daze, fall, comboTick              float32
	rake                                          [2]float32
}

func ghoulMotionAt(e p.EnemyState, tick float64) ghoulMotion {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	u := min(1, age/float32(max(e.ImpactTick, e.PhaseTick+1)-e.PhaseTick))
	var m ghoulMotion
	if e.Dead {
		m.fall = animStep(age / 15)
		m.coil = .54 * animStep(age/4) * (1 - animStep((age-4)/6))
		m.jaw = animStep(age/4) - .68*animStep((age-8)/7)
		return m
	}
	switch e.State {
	case "bite_ready":
		// Brace, draw the head back and hold the final pose at target lock.
		m.coil = animStep(age / config.GhoulWindup)
		m.jaw = animStep((age - 4) / (config.GhoulWindup - 5))
	case "leap":
		f := min(1, max(0, (age-config.GhoulWindup)/config.GhoulFlight))
		// A point-blank bite still lunges but doesn't leave the floor.
		m.air = 4 * f * (1 - f) * min(1, e.Velocity.Length()/10)
		m.lift = .61 * m.air
		m.coil = 1 - animStep(f/.38)
		m.dive = animStep(f / .78)
		m.jaw = 1 - animStep((f-.65)/.35)
	case "land":
		m.dive = 1 - animStep((age-2)/11)
		m.land = animStep(age/3) * (1 - animStep((age-3)/8))
	case "devour":
		m.feed = animStep(age/7) * animStep((config.GhoulDevourTicks-age)/7)
		m.coil = m.feed
		// Bite down, then lift with the neck before the next bite.
		cycle := (age - 7) / 10
		f := cycle - float32(math.Floor(float64(cycle)))
		m.jaw = m.feed * (1 - animStep(f/.24) + animStep((f-.59)/.41))
		m.tug = m.feed * animStep((f-.16)/.34) * (1 - animStep((f-.5)/.5))
	case "claw":
		return ghoulCombo(u * config.GhoulClawTicks)
	case "claw_return":
		return ghoulCombo(config.GhoulClawTicks + u*config.GhoulReturnTicks)
	case "rake_end":
		return ghoulCombo(config.GhoulClawTicks + config.GhoulReturnTicks + age)
	case "stunned":
		m.daze = 1
		m.coil = .46
	}
	return m
}

// Use a single clock for both cuts, including the follow-through after hit two.
func ghoulCombo(t float32) ghoulMotion {
	m := ghoulMotion{comboTick: t}
	second := (t - config.GhoulClawTicks) / config.GhoulReturnTicks
	switch {
	case second < 0:
		m.rake[0] = t / config.GhoulClawTicks
	case second < 1:
		m.rake = [2]float32{1 + second, second}
	default:
		m.rake[1] = min(2, second)
	}
	for i, f := range m.rake {
		k := float32(i*2 - 1)
		pull := animStep(f / .56)
		cut := animStep((f - .56) / .55)
		release := animStep((f - 1.11) / .83)
		m.twist += k * (.57*(pull-cut) - .52*(cut-release))
		m.lean += cut - release - .28*(pull-cut)
		m.jaw += .52 * (pull - release)
	}
	return m
}

// Hermite return with the same horizontal velocity at toe-off and contact.
// The heel folds up early and the foot unfolds ahead of the next plant.
func ghoulStep(cycle float64) (forward, lift float32) {
	const travel = ghoulStride / ghoulScale
	const half = travel * ghoulStance / 2
	u := float32(cycle - math.Floor(cycle))
	if u < ghoulStance {
		return half - u*travel, 0
	}
	t := (u - ghoulStance) / (1 - ghoulStance)
	arc := animSin(t * math.Pi)
	return -half + travel*(animStep(t)-t*(1-ghoulStance)), .275 * arc * arc * (1 + .36*animSin(2*math.Pi*t))
}

type ghoulBody struct {
	pelvis, chest, skull, jaw rl.Matrix
	run, stride, sway, breath float32
}

func ghoulJoint(p point3, yaw, pitch, roll float32) rl.Matrix {
	return rl.MatrixMultiply(rl.MatrixRotateZ(roll), jointAt(p, yaw, pitch))
}

func ghoulBodyAt(m ghoulMotion, face swarmPose, tick float64, id p.EntityID) ghoulBody {
	t := undeadIdlePhase(tick)
	phase := float32(id%97) * 1.73
	run := animStep(face.walk) * (1 - m.fall)
	cycle := float32(face.gait-math.Floor(face.gait)) * 2 * math.Pi
	stride := animSin(cycle+1.97) * run
	sway := animSin(cycle+.44) * run
	load := animSin(2*cycle-.51) * run
	idle := (1 - run) * (1 - m.coil) * (1 - m.dive) * (1 - m.fall) * (1 - min(1, m.jaw*2))
	breath := animSin(.15*t+phase) * idle
	look := (.11*animSin(.09*t+phase) + .055*animSin(.23*t+phase)) * idle
	hip := v3(-.052*m.twist-.051*sway+.024*breath,
		.724+.015*breath-.049*load-.026*run-.214*m.coil-.049*m.dive-.145*m.land-.51*m.fall,
		-.092-.152*m.coil+.093*m.dive+.076*m.lean-.041*m.land+.08*m.fall)
	pelvis := ghoulJoint(hip, .164*stride+.108*m.twist+.69*face.course*run, -1.37*m.fall, .081*sway)
	yaw := m.twist - .254*stride - .25*face.lag*run + .19*m.fall
	pitch := .419 + .174*run - .043*load + .034*breath + .355*m.coil + .392*m.dive + .192*m.air +
		.21*m.lean + .408*m.feed - .177*m.tug + .142*m.land
	pitch += (-1.48 - pitch) * m.fall
	chest := ghoulJoint(hip, yaw, pitch, -.122*sway+.135*m.twist+.048*breath-.21*m.fall)
	// Keep the gaze level as the spine pitches and the shoulders counter-rotate.
	neck := jointPoint(chest, 0, .517, .246-.215*m.fall)
	neck.Z += .056*m.dive - .036*m.coil
	neck.Y += .045 + .032*load + .048*m.jaw - .058*m.feed + .055*m.tug - .05*m.daze
	headYaw := .22*m.twist + look + .027*stride
	headPitch := -.128 - .024*breath - .238*m.jaw + .098*m.dive + .72*m.feed + .35*m.daze - 1.22*m.fall
	headRoll := -.074*m.twist + .041*sway + .062*idle*animSin(.13*t+phase) + .33*m.daze - .88*m.fall
	skull := ghoulJoint(neck, headYaw, headPitch, headRoll)
	hinge := jointAt(v3(0, -.061, .014), 0, .072+.728*m.jaw+.048*breath+.11*m.daze)
	return ghoulBody{pelvis, chest, skull, rl.MatrixMultiply(hinge, skull), run, stride, sway, breath}
}

// Both bones share the normal of their bend plane. This keeps the shin,
// elbow spur and bracer from spinning when the limb passes through vertical.
type ghoulChain struct {
	base, bend, end, axis point3
	tip                   rl.Matrix
}

func ghoulIK(base, goal, pole point3, upper, lower float32) ghoulChain {
	bend, end := bentLimb(base, goal, pole, upper, lower)
	axis := rl.Vector3Normalize(rl.Vector3CrossProduct(rl.Vector3Subtract(end, base), pole))
	return ghoulChain{base: base, bend: bend, end: end, axis: axis}
}

func ghoulBone(a, b, x point3) rl.Matrix {
	y := rl.Vector3Subtract(b, a)
	z := rl.Vector3Normalize(rl.Vector3CrossProduct(x, y))
	return rl.Matrix{M0: x.X, M1: x.Y, M2: x.Z, M4: y.X, M5: y.Y, M6: y.Z, M8: z.X, M9: z.Y, M10: z.Z, M12: a.X, M13: a.Y, M14: a.Z, M15: 1}
}

func ghoulLeg(body ghoulBody, m ghoulMotion, face swarmPose, i int) ghoulChain {
	k := float32(i*2 - 1)
	base := jointPoint(body.pelvis, k*.119, 0, 0)
	phase := face.gait + .5*float64(i)
	forward, lift := ghoulStep(phase)
	// Rotate both tracks around the pelvis so a sidestep doesn't cross the legs.
	course := face.course * body.run
	track := jointAt(point3{}, course, 0)
	goal := jointPoint(track, .208*k, .084+lift*body.run, forward*body.run)
	goal.Z += -.085 + .089*k*(1-body.run)
	goal = rl.Vector3Lerp(goal, v3(.23*k, .303+.117*k, -.596+.157*k), m.air)
	goal = rl.Vector3Lerp(goal, v3(k*.341-.073, .156, .721-.079*k), m.fall)
	pole := jointPoint(track, (.49+.32*m.coil)*k, .12*m.fall, 1-.61*m.fall)
	leg := ghoulIK(base, goal, pole, .448, .43)
	swing := float32(phase - math.Floor(phase))
	u := max(0, (swing-ghoulStance)/(1-ghoulStance))
	pitch := body.run * animSin(math.Pi*u) * animSin(2*math.Pi*u) * .65
	leg.tip = jointAt(leg.end, .185*k+course+.89*k*m.fall, pitch+.75*m.air-1.04*m.fall)
	return leg
}

// The hand passes through the hit on a single arc. The palm turns over
// during the cut, then carries across the body before dropping to rest.
func ghoulRake(k, f, reach float32, rest, angles point3) (point3, point3) {
	if f <= 0 || f >= 1.94 {
		return rest, angles
	}
	draw := v3(k*.904, 1.396, -.085)
	high := v3(-.26, -.21*k, .87*k)
	switch {
	case f <= .52:
		u := animStep(f / .52)
		return rl.Vector3Lerp(rest, draw, u), rl.Vector3Lerp(angles, high, u)
	case f < 1.32:
		u := animStep((f - .52) / .8)
		wrist := v3(k*(.904-1.341*u*(.39+.61*u)), 1.396-.974*u, -.085+.563*u)
		wrist.Z += 4 * u * (1 - u) * (reach - .216)
		return wrist, rl.Vector3Lerp(high, v3(.42, -.8*k, -.47*k), u)
	default:
		u := animStep((f - 1.32) / .62)
		return rl.Vector3Lerp(v3(-.437*k, .422, .478), rest, u), rl.Vector3Lerp(v3(.42, -.8*k, -.47*k), angles, u)
	}
}

func ghoulArm(body ghoulBody, m ghoulMotion, distance float32, i int) ghoulChain {
	k := float32(i*2 - 1)
	shoulder := jointPoint(body.chest, .258*k, .465, .002)
	drive := k * body.stride
	rest := (1 - body.run) * (1 - m.dive) * (1 - m.coil)
	hand := v3(.453*k+.039*body.sway+.082*k*m.coil,
		.487+.055*k*rest+.03*body.breath+.154*drive*drive+.063*drive-.166*m.coil-.125*m.dive-.073*m.land,
		.264+.102*k*rest+.494*drive-.228*m.coil+.44*m.dive)
	angles := v3(.602-.402*drive-.252*m.coil-.374*m.dive+.068*body.breath, -.21*k-.139*body.sway, .29*k+.21*drive)
	// Splay the arms at takeoff, one leading and one tucked behind the head.
	spread := m.air * m.air
	hand = rl.Vector3Lerp(hand, v3(.676*k, 1.021+.153*k, .604+.391*k), spread)
	angles = rl.Vector3Lerp(angles, v3(-.07, .221*k, .81*k), spread)
	hand = rl.Vector3Lerp(hand, v3(.267*k, .234+.069*m.tug, min(.984, distance-.174)-.087*m.tug), m.feed)
	angles = rl.Vector3Lerp(angles, v3(.083, -.355*k, .18*k), m.feed)
	hand, angles = ghoulRake(k, m.rake[i], min(1.134, max(.565, distance-.267)), hand, angles)
	hand = rl.Vector3Lerp(hand, v3(.77*k, .116, -.143-.204*k), m.fall)
	angles = rl.Vector3Lerp(angles, v3(-.607, 1.23*k, 1.48*k), m.fall)
	arm := ghoulIK(shoulder, hand, v3(k, .18-.28*m.fall, -.885), .448, .485)
	arm.axis = rl.Vector3Negate(arm.axis)
	arm.tip = ghoulJoint(arm.end, angles.Y, angles.X, angles.Z)
	return arm
}

func (limb ghoulChain) draw(rig carvedRig, upper, lower, tip int, glow float32) {
	rig.draw(upper, ghoulBone(limb.base, limb.bend, limb.axis), glow)
	rig.draw(lower, ghoulBone(limb.bend, limb.end, limb.axis), glow)
	rig.draw(tip, limb.tip, glow)
}

// A kill can interrupt any attack. Hold the last hand targets while the
// arms fall and let the spine and feet settle over the first six ticks.
func (g *PrimitiveGeometry) ghoulFrame(e p.EnemyState, tick float64) (swarmPose, ghoulMotion) {
	if e.State == "bite_ready" {
		e.Aim = e.SwarmPoint
	}
	face := g.swarmFacing(e, tick)
	m := ghoulMotionAt(e, tick)
	if !e.Dead {
		if face.lastGhoul == nil {
			face.lastGhoul = new(ghoulMotion)
			g.poses[e.ID] = face
		}
		*face.lastGhoul = m
	} else if m.fall == 1 {
		delete(g.poses, e.ID)
	} else if prev := face.lastGhoul; prev != nil {
		hold := 1 - animStep(float32(tick-float64(e.PhaseTick))/6)
		m.coil += (prev.coil - m.coil) * hold
		m.jaw += (prev.jaw - m.jaw) * hold
		m.lift, m.air, m.dive = prev.lift*hold, prev.air*hold, prev.dive*hold
		m.twist, m.lean, m.land = prev.twist*hold, prev.lean*hold, prev.land*hold
		m.feed, m.tug, m.daze = prev.feed*hold, prev.tug*hold, prev.daze*hold
		m.rake = prev.rake
	}
	return face, m
}

func drawGhoul(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	face, m := g.ghoulFrame(e, tick)
	root := modelTransform(worldPosition(e.Position, m.lift+hordeLift(e, tick)), v3(ghoulScale, ghoulScale, ghoulScale), face.yaw)
	rig := rigFor(g, s, &g.ghoul, carveGhoul, root)
	defer rig.finish()
	if s != nil {
		s.contact(worldPosition(e.Position, 0), .48+.18*m.fall, .603+.4*m.fall, face.yaw, uint8(160-88*m.air))
	}
	body := ghoulBodyAt(m, face, tick, e.ID)
	glow := float32(.095)
	if e.Dead {
		glow = 0
	} else {
		rig.draw(ghEyes, body.skull, 1.24+.52*m.jaw)
	}
	rig.draw(ghPelvis, body.pelvis, .64*glow)
	rig.draw(ghChest, body.chest, glow)
	rig.draw(ghHead, body.skull, 1.35*glow)
	rig.draw(ghJaw, body.jaw, glow)
	distance := e.Aim.Distance(e.Position) / ghoulScale
	for i := range 2 {
		leg := ghoulLeg(body, m, face, i)
		leg.draw(rig, ghThigh, ghShin, ghFoot, .78*glow)
		arm := ghoulArm(body, m, distance, i)
		arm.draw(rig, ghUpper, ghFore, ghLeftClaw+i, 1.28*glow)
		if !e.Dead && !rig.shadow && m.rake[i] > .65 && m.rake[i] < 1.46 {
			clawTrace(root, e.ID, face, tick, distance, i, m.comboTick)
		}
	}
	if !e.Dead && !rig.shadow && m.feed > 0 {
		at := worldPosition(e.Aim, .15)
		mouth := jointPoint(rl.MatrixMultiply(body.jaw, root), 0, -.021, .17)
		for i := range 9 {
			u := float32(math.Mod((tick-float64(e.PhaseTick))/14+float64(i)/9, 1))
			q := rl.Vector3Lerp(at, mouth, u)
			q.Y += .18 * animSin(u*math.Pi)
			q.X += .14 * (1 - u) * animSin(9*u+float32(i)*2.4)
			rl.DrawSphereEx(q, .042*m.feed*animSin(math.Pi*u), 4, 5, rgb(0xc0fa73))
		}
	}
}

// Sample the same solved wrist as the mesh, including the previous attack
// phase when a trail spans the impact tick. No frame history is required.
func clawTrace(root rl.Matrix, id p.EntityID, face swarmPose, tick float64, distance float32, hand int, comboTick float32) {
	var last [3]point3
	for i := 0; i <= 7; i++ {
		u := float32(i) / 7
		m := ghoulCombo(comboTick - 2.6*u)
		if m.rake[hand] < .55 {
			break
		}
		arm := ghoulArm(ghoulBodyAt(m, face, tick-2.6*float64(u), id), m, distance, hand)
		wrist := rl.MatrixMultiply(arm.tip, root)
		for j := range last {
			tip := rl.Vector3Transform(ghoulTalon(hand, j), wrist)
			if i > 0 {
				rl.DrawCylinderEx(last[j], tip, .021*(1.15-u), .021*(1-u), 4, rl.Fade(rgb(0xffc28a), (.97-u*.84)*(1-animStep((m.rake[hand]-1.12)/.34))))
			}
			last[j] = tip
		}
	}
}
