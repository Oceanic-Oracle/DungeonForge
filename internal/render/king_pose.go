package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func easeKing(t float32) float32 { t = min(1, max(0, t)); return t * t * (3 - 2*t) }
func kingSin(a float32) float32  { return float32(math.Sin(float64(a))) }
func kingCos(a float32) float32  { return float32(math.Cos(float64(a))) }

// A human-sized knight (approximately 2.3 m including helm and plume;
// the guardian is normalized to 1.9 m). Keep the altar at its own scale.
const morgraveScale float32 = .62

// All offsets are in model space (+Z forward). The phase, action and tick
// are authoritative; no local animation history is needed after a reconnect.
type royalPose struct {
	grip, axis, edge                                                            point3 // mesh +Y, and the sharpened mesh +X edge
	twist, lean, knee, spread, beast, free, stride, socket, tired, flight, claw float32
	drag, bash                                                                  float32
	bashHand, bashPalm                                                          point3
	cry                                                                         float32
}

func (p royalPose) along(d float32) point3 { return rl.Vector3Add(p.grip, rl.Vector3Scale(p.axis, d)) }
func mixKing(a, b, t float32) float32      { return a + (b-a)*t }

// Unlike the symmetric limb cylinders, the blade has a broad face and a
// cutting edge. Keep its complete frame, including roll when pointing vertical.
func bladeMatrix(origin, axis, edge point3, length, width float32) rl.Matrix {
	y := rl.Vector3Normalize(axis)
	x := rl.Vector3Normalize(rl.Vector3Subtract(edge, rl.Vector3Scale(y, rl.Vector3DotProduct(edge, y))))
	z := rl.Vector3CrossProduct(x, y)
	return rl.Matrix{M0: x.X * width, M1: x.Y * width, M2: x.Z * width, M4: y.X * length, M5: y.Y * length, M6: y.Z * length, M8: z.X * width, M9: z.Y * width, M10: z.Z * width, M12: origin.X, M13: origin.Y, M14: origin.Z, M15: 1}
}
func armKing(p royalPose, axis, edge point3) royalPose {
	m := bladeMatrix(point3{}, axis, edge, 1, 1)
	p.axis, p.edge = v3(m.M4, m.M5, m.M6), v3(m.M0, m.M1, m.M2)
	return p
}
func blendKing(p, q royalPose, t float32) royalPose {
	if t <= 0 {
		return p
	}
	if t >= 1 {
		return q
	}
	t = easeKing(t)
	// raylib-go v0.55.1 includes M15 in its matrix trace and does not
	// fold antipodal quaternions for Slerp. Use the 3x3 rotation trace
	// and shortest hemisphere or a wrist can spin at a stance change.
	rotation := func(p royalPose) rl.Quaternion {
		m := bladeMatrix(point3{}, p.axis, p.edge, 1, 1)
		m.M15 = 0
		return rl.QuaternionNormalize(rl.QuaternionFromMatrix(m))
	}
	a, b := rotation(p), rotation(q)
	if a.X*b.X+a.Y*b.Y+a.Z*b.Z+a.W*b.W < 0 {
		b = rl.Quaternion{X: -b.X, Y: -b.Y, Z: -b.Z, W: -b.W}
	}
	r := rl.QuaternionNormalize(rl.QuaternionSlerp(a, b, t))
	fist, palm := q.bashHand, q.bashPalm
	if q.bash <= 0 {
		fist, palm = p.bashHand, p.bashPalm
	} else if p.bash > 0 {
		fist = rl.Vector3Lerp(p.bashHand, q.bashHand, t)
		palm = rl.Vector3Normalize(rl.Vector3Lerp(p.bashPalm, q.bashPalm, t))
	}
	return royalPose{
		grip: rl.Vector3Lerp(p.grip, q.grip, t),
		axis: rl.Vector3RotateByQuaternion(v3(0, 1, 0), r), edge: rl.Vector3RotateByQuaternion(v3(1, 0, 0), r),
		twist: mixKing(p.twist, q.twist, t), lean: mixKing(p.lean, q.lean, t),
		knee: mixKing(p.knee, q.knee, t), spread: mixKing(p.spread, q.spread, t),
		beast: mixKing(p.beast, q.beast, t), free: mixKing(p.free, q.free, t),
		drag:   mixKing(p.drag, q.drag, t),
		stride: mixKing(p.stride, q.stride, t), socket: mixKing(p.socket, q.socket, t), tired: mixKing(p.tired, q.tired, t), flight: mixKing(p.flight, q.flight, t), claw: mixKing(p.claw, q.claw, t), bash: mixKing(p.bash, q.bash, t), bashHand: fist, bashPalm: palm, cry: mixKing(p.cry, q.cry, t),
	}
}

func kingCarry(beast, time float32) royalPose {
	if beast == 0 {
		// Right hand trails outside the hip. Solve the pitch for a rigid
		// blade whose point rests on the floor, clear of the back foot.
		grip := v3(-.94, 1.59, -.18)
		x, y := float32(-.20), -grip.Y/kingBlade
		axis := v3(x, y, -float32(math.Sqrt(float64(1-x*x-y*y))))
		return armKing(royalPose{grip: grip, twist: -.045, lean: .035, free: 1, drag: 1}, axis, v3(-.54, -.8, .46))
	}
	axis := rl.Vector3Normalize(v3(-.07, .065+.15*beast, -1))
	shoulder := v3(-.49, 2.985-1.16*beast, .01+1.00*beast)
	// Broad face down on the pad, handle forward; this is also the
	// endpoint of the weapon pickup after the scream.
	return armKing(royalPose{grip: rl.Vector3Subtract(shoulder, rl.Vector3Scale(axis, .68)),
		twist: -.045 + .085*beast, lean: .035 + .92*beast, beast: beast, free: 1, socket: 1}, axis, v3(-1, 0, 0))
}

// A single inclined swing plane. The blade width (local +X), not its
// face normal, follows the arc tangent on BOTH the forehand and backhand.
func kingCut(angle float32) royalPose {
	s, c := kingSin(angle), kingCos(angle)
	const h, v = .9624252, -.2715469
	// The collision sweep and the visible blade share the same two
	// physical sockets. Reconstruct the hilt by extending the blade
	// segment backwards along its own axis: no second hit cone.
	root, tip := config.KingSweepBlade(angle)
	planar := tip.Sub(root).Mul(1 / (morgraveScale * (kingBlade - kingBladeRoot)))
	grip := root.Mul(1 / morgraveScale).Sub(planar.Mul(kingBladeRoot))
	d := v3(planar.X, v*s, planar.Y)
	tangent := v3(h*c, v*c, -s)
	return armKing(royalPose{grip: v3(grip.X, 2.13+.66*d.Y-.21*c, grip.Y), twist: .54 * s, lean: .18 + .19*c, stride: .54, free: 1}, d, tangent)
}

func highKing() royalPose {
	// In the sagittal cut the leading edge is in the YZ plane all the
	// way through vertical. A look-at made from world-up turns it flat.
	return armKing(royalPose{grip: v3(-.51, 3.32, .37), lean: -.14, free: 1}, v3(0, .84, -.54), v3(0, .54, .84))
}
func hewStrike(t float32) royalPose {
	const a0 = 2.142134
	const a1 = -.656923
	a := mixKing(a0, a1, t)
	p := highKing()
	p.grip = rl.Vector3Lerp(p.grip, v3(-.33, 1.56, 1.08), t)
	p.lean = mixKing(p.lean, .44, t)
	p.stride = .50 * t
	return armKing(p, v3(0, kingSin(a), kingCos(a)), v3(0, -kingCos(a), kingSin(a)))
}
func hewImpact() royalPose { return hewStrike(1) }
func plantedKing() royalPose {
	return armKing(royalPose{grip: v3(0, kingBlade-.10, .98), lean: -.34, spread: 1, free: 1}, v3(0, -1, 0), v3(1, 0, 0))
}

// Body, pose, and effects all use the same buffered clock. Tick/FrameOffset
// remain untouched on the shared snapshot (HUD and other actors have their
// own clocks). Raw fixtures/recordings do not have a buffered SwarmTick.
func morgraveClock(s protocol.Snapshot) protocol.Snapshot {
	if s.SwarmTick > 0 {
		whole, frac := math.Modf(s.SwarmTick)
		s.Tick = uint64(whole)
		s.FrameOffset = float32(frac) / protocol.TickRate
		s.SwarmTick = 0
	}
	return s
}

const kingCutLoad = float64(config.KingSweepLoadTicks) / config.KingSweepTicks
const kingCutFollowTicks = config.KingSweepFollowTicks
const kingHewLoad = 12. / 16
const kingRoarPlant = .44

func sweepAngle(side float32, age float32) float32 { return config.KingSweepAngle(int8(side), age) }

func swingSign(k *protocol.KingState) float32 {
	if k.SwingSide < 0 {
		return -1
	}
	return 1
}

// Keep the first three follow-through ticks exactly as the damaging
// 44g blade, then ease the heavy weapon back to the floor. The age is
// measured from the centre contact, not a particular recovery duration:
// the longer second-cut recovery must not jump to a different guard.
func kingSweepRecovery(side, age float32) royalPose {
	far := kingCut(sweepAngle(side, config.KingSweepTicks+config.KingSweepFollowTicks))
	if age <= config.KingSweepFollowTicks {
		return kingCut(sweepAngle(side, config.KingSweepTicks+max(0, age)))
	}
	return blendKing(far, kingCarry(0, 0), (age-config.KingSweepFollowTicks)/16)
}
func restedKing(k *protocol.KingState, tick float64, side float32) royalPose {
	if k.Contact != 0 {
		age := float32(tick - float64(k.Contact))
		switch k.LastAction {
		case protocol.Sweep:
			return kingSweepRecovery(side, age)
		case protocol.KingBash:
			return kingBashRecover(age)
		}
	}
	return kingCarry(0, 0)
}

// Age and gait weights are analytical, so a reconnect mid-pause cannot
// accidentally replay the sprint or present the creature as upright.
const kingSettleTicks = 5
const kingRiseTicks = 7

// The final harmless return decelerates according to the same nonlinear
// derivative as its actual movement. Let the stride die out before the
// endpoint rather than stopping at full gallop and posing afterwards.
func kingBrakeWeight(k *protocol.KingState, age float32) float32 {
	if k.End <= k.Start {
		return 0
	}
	u := max(float32(0), min(float32(1), age/float32(k.End-k.Start)))
	return config.KingBrakeSpeed(u) / config.KingBrakeSpeed(0)
}
func brakingKing(w float32) royalPose {
	p := kingCarry(1, 0)
	b := 1 - max(float32(0), min(float32(1), w))
	p.knee = .08 * b
	p.lean += .075 * b
	p.stride = .03 * b
	p.tired = .18 * b
	return p
}
func exhaustedKing(age, duration float32) royalPose {
	p := kingCarry(1, 0)
	// Breath through the lowered chest while the free hand bears weight.
	// Keep the same shoulder socket/hand even as the sword droops.
	breath := .5 + .5*kingSin((age-5)*2*math.Pi/18)
	p.tired = 1
	p.knee = .27 + .035*breath
	p.lean += .19 + .04*breath
	p.stride = .07
	p.twist -= .13
	anchor := p.along(.68)
	p = armKing(p, v3(p.axis.X, p.axis.Y-.24, p.axis.Z), p.edge)
	p.grip = rl.Vector3Subtract(anchor, rl.Vector3Scale(p.axis, .68))
	if age < kingSettleTicks {
		return blendKing(brakingKing(0), p, age/kingSettleTicks)
	}
	if duration-age < kingRiseTicks {
		return blendKing(p, kingCarry(1, 0), 1-(duration-age)/kingRiseTicks)
	}
	return p
}

// A feral leap: push from the haunches, lift the free fist off the
// floor and tuck the legs, then drive that same fist back into the floor.
// The giant sword remains on one shoulder; this is intentionally a
// different attack from the phase-one downward blade fissure.
func kingLeapCoil() royalPose {
	p := kingCarry(1, 0)
	p.knee = .30
	p.lean = 1.13
	p.stride = .14
	p.tired = .65
	return p
}
func kingLeapApex() royalPose {
	p := kingCarry(1, 0)
	p.knee = .12
	p.lean = .72
	p.stride = .12
	p.flight = 1
	p.tired = .20
	return p
}
func kingLeapContact() royalPose {
	p := kingCarry(1, 0)
	p.knee = .33
	p.lean = 1.23
	p.stride = .11
	p.tired = .84
	p.claw = 1
	return p
}
func kingLeapWorldHeight(s protocol.Snapshot) float32 {
	s = morgraveClock(s)
	if s.King == nil || s.King.Action != protocol.KingLeap {
		return 0
	}
	return config.KingLeapHeight(float32(float64(s.Tick)-float64(s.King.Start)) + s.FrameOffset*protocol.TickRate)
}
func kingLeapPose(age float32) royalPose {
	if age < config.KingLeapWindup {
		// Lower and visibly load the hind legs; hold the loaded
		// silhouette until the actual takeoff tick.
		p := blendKing(kingCarry(1, 0), kingLeapCoil(), age/6)
		return p
	}
	u := max(float32(0), min(float32(1), (age-config.KingLeapWindup)/config.KingLeapAir))
	if u < .48 {
		return blendKing(kingLeapCoil(), kingLeapApex(), u/.48)
	}
	return blendKing(kingLeapApex(), kingLeapContact(), (u-.48)/.52)
}
func kingLeapRecover(age, duration float32) royalPose {
	return blendKing(kingLeapContact(), kingCarry(1, 0), (age-4)/max(float32(1), duration-4))
}
func kingUsesBeastLimbs(k *protocol.KingState) bool {
	return k.Phase == 2 && (k.Action == protocol.Pounce || k.Action == protocol.Exposed || k.Action == protocol.KingLeap || (k.Action == protocol.Recover && k.LastAction == protocol.KingLeap))
}

// The outgoing run plants before the pause at a true zero-velocity
// endpoint. Only launch out of a rest or leap recovery resets the gait;
// uninterrupted oblique turns keep using displacement-based phase.
func kingSprintWeight(k *protocol.KingState, age float32) float32 {
	if k.Phase != 2 {
		return 0
	}
	switch k.Action {
	case protocol.KingLeap:
		return 1 - easeKing(age/kingSettleTicks)
	case protocol.Pounce:
		if k.Pass > 0 && k.Pass%config.KingPounceCount == 0 {
			return kingBrakeWeight(k, age)
		}
		if k.Pass == 1 || k.LastAction == protocol.Exposed || k.LastAction == protocol.KingLeap {
			return easeKing(age / 3)
		}
		return 1
	}
	return 0
}

func interruptedKing(k *protocol.KingState) royalPose {
	if from := k.Interrupted; from != nil {
		prev := protocol.KingState{Phase: 1, Action: from.Action, LastAction: from.LastAction, Start: from.Start, End: from.End, Contact: from.Contact, SwingSide: from.SwingSide}
		return kingPose(protocol.Snapshot{King: &prev, Tick: k.Start})
	}
	return kingCarry(0, 0)
}
func kingPose(s protocol.Snapshot) royalPose {
	k := s.King
	t := kingProgress(s)
	now := float64(s.Tick) + float64(s.FrameOffset)*protocol.TickRate
	side := swingSign(k)
	beast := kingCarry(1, 0)
	switch k.Action {
	case protocol.Sweep:
		start := restedKing(k, float64(k.Start), -side)
		wind := kingCut(sweepAngle(side, config.KingSweepLoadTicks))
		// Freeze the windup at the lock tick, then drive the exact
		// authoritative edge trajectory through the following four ticks.
		age := t * config.KingSweepTicks
		if age < config.KingSweepLoadTicks {
			return blendKing(start, wind, age/config.KingSweepLoadTicks)
		}
		return kingCut(sweepAngle(side, age))
	case protocol.KingBash:
		start := restedKing(k, float64(k.Start), side)
		return kingBashPose(start, t)
	case protocol.KingHew:
		start := restedKing(k, float64(k.Start), side)
		high := hewStrike(0)
		if t < kingHewLoad {
			u := min(float32(1), t/(kingHewLoad-1./16))
			p := blendKing(start, high, u)
			p.grip.X -= .18 * kingSin(math.Pi*u) * kingSin(math.Pi*u)
			return p
		}
		u := (t - kingHewLoad) / (1 - kingHewLoad)
		return hewStrike(u * u * (2 - u))
	case protocol.Roar:
		set := plantedKing()
		raised := set
		raised.grip = v3(-.41, 3.35, .90)
		raised.lean = .14
		raised.spread = 0
		set.lean = .32
		set.spread = 0
		if t < .28 {
			u := t / .28
			p := blendKing(interruptedKing(k), raised, u)
			// Wind the heavy hilt outside the helmet before turning the
			// point down, including when a high cleave was interrupted.
			p.grip.X -= .61 * kingSin(math.Pi*u) * kingSin(math.Pi*u)
			return p
		}
		if t < kingRoarPlant {
			return blendKing(raised, set, (t-.28)/(kingRoarPlant-.28))
		}
		return blendKing(set, plantedKing(), (t-.49)/.29)
	case protocol.KingLeap:
		return kingLeapPose(float32(now - float64(k.Start)))
	case protocol.Pounce:
		if k.Phase == 2 && k.Pass > 0 && k.Pass%config.KingPounceCount == 0 {
			return brakingKing(kingBrakeWeight(k, float32(now-float64(k.Start))))
		}
	case protocol.Exposed:
		if k.Phase == 2 {
			return exhaustedKing(float32(now-float64(k.Start)), float32(k.End-k.Start))
		}
	case protocol.Recover:
		switch k.LastAction {
		case protocol.KingBash:
			return kingBashRecover(float32(now - float64(k.Start)))
		case protocol.KingLeap:
			return kingLeapRecover(float32(now-float64(k.Start)), float32(k.End-k.Start))
		case protocol.Roar:
			return kingRoarRecovery(float32(now-float64(k.Start)), float32(k.End-k.Start))
		case protocol.Sweep:
			// Mirrored uninterrupted continuation onto the far side.
			return kingSweepRecovery(side, float32(now-float64(k.Start)))
		case protocol.KingHew:
			lo := hewImpact()
			u := min(float32(1), max(float32(0), (t-.09)/.91))
			// Sweep the point around the outside of the right knee on
			// the way back. A direct turn drives it through the floor.
			side := armKing(royalPose{grip: v3(-1.05, 2.08, .36), lean: .22, free: 1}, v3(-1, -.28, 0), v3(0, -1, .35))
			if u < .5 {
				return blendKing(lo, side, 2*u)
			}
			return blendKing(side, kingCarry(0, 0), 2*u-1)
		}
	}
	// The dash IS the attack. Never swing the blade across the torso or
	// stand up just because a new outbound/return leg began.
	if k.Phase >= 2 {
		return beast
	}
	return restedKing(k, now, side)
}

// Pose of the planted hand on a running stride. 0..0.55 is a weight-bearing
// contact (the wrist stays above the knuckles); 0.55..1 is the return swing.
func kingSupport(step, walk float32) point3 {
	cycle := step / (2 * math.Pi)
	u := cycle - float32(math.Floor(float64(cycle)))
	lift := float32(0)
	z := float32(0)
	if u < .55 {
		z = .78 - 1.56*u/.55
	} else {
		v := (u - .55) / .45
		z = -.78 + 1.56*easeKing(v)
		lift = .44 * kingSin(v*math.Pi)
	}
	return v3(.59+.07*walk*lift, .17+walk*lift, 1.28+walk*z)
}

// A sprint has a suspension interval. Each short contact cancels 0.97 m
// of travel exactly (6.2 m per gait cycle); forcing the old 1.75 m walk
// cycle at 27 m/s retriggered it 15 times/second, aliasing into a shuffle.
const kingSprintCycle = 6.2

func kingSprintLimb(step float32) (z, lift float32) {
	u := step / (2 * math.Pi)
	u -= float32(math.Floor(float64(u)))
	const duty = .156
	const span = kingSprintCycle * duty / morgraveScale
	if u < duty {
		return span * (.5 - u/duty), 0
	}
	v := (u - duty) / (1 - duty)
	return span * (easeKing(v) - .5), kingSin(math.Pi*v) * kingSin(math.Pi*v)
}

// Endpoint of the same leg/fist in motion and in a planted stance.
func kingSprintFoot(side, phase, tired, weight float32) point3 {
	z, lift := kingSprintLimb(phase + 2)
	planted := v3(side*(.355+.13*tired), .011, -.41+side*(.19+.26*tired))
	running := v3(side*.355, .011+.56*lift, -.49+z)
	return rl.Vector3Lerp(planted, running, weight)
}
func kingSprintSupport(step, weight float32) point3 {
	z, lift := kingSprintLimb(step)
	return rl.Vector3Lerp(v3(.59, .17, 1.28), v3(.61, .17+.36*lift, 1.28+z), weight)
}

// Bend the elbow in an anatomical plane instead of stretching the forearm
// from a moving midpoint. Even the fully extended silhouettes still reach
// the very same grip; the sword and right fist share a single frame.
func kingElbow(shoulder, hand point3, side float32) point3 {
	line := rl.Vector3Subtract(hand, shoulder)
	axis := rl.Vector3Normalize(line)
	pole := v3(side*.61, -.77, -.32)
	bend := rl.Vector3Normalize(rl.Vector3Subtract(pole, rl.Vector3Scale(axis, rl.Vector3DotProduct(pole, axis))))
	length := rl.Vector3Length(line)
	reach := max(float32(.67), length*.51)
	r := float32(math.Sqrt(float64(max(float32(0), reach*reach-.25*length*length))))
	return rl.Vector3Add(rl.Vector3Lerp(shoulder, hand, .5), rl.Vector3Scale(bend, r))
}

// Map the local Y axis directly onto the grip or bone. Pick a stable
// transverse axis even when the sword is planted vertically.
func kingAxis(origin, axis point3, length, width float32) rl.Matrix {
	y := rl.Vector3Normalize(axis)
	x := rl.Vector3Normalize(v3(y.Z, 0, -y.X))
	if rl.Vector3LengthSqr(x) < .01 {
		x = v3(1, 0, 0)
	}
	z := rl.Vector3CrossProduct(x, y)
	return rl.Matrix{M0: x.X * width, M1: x.Y * width, M2: x.Z * width, M4: y.X * length, M5: y.Y * length, M6: y.Z * length, M8: z.X * width, M9: z.Y * width, M10: z.Z * width, M12: origin.X, M13: origin.Y, M14: origin.Z, M15: 1}
}
func summonHeight(e protocol.EnemyState, tick uint64) float32 {
	// PhaseTick also timestamps ordinary sword windups and hit reactions.
	// Only the authoritative emergence state may sink a living actor
	// through the floor; every later attack starts at ground level.
	if (e.Kind != protocol.SkeletonWarrior && e.Kind != protocol.SkeletonArcher) || e.Dead || e.State != protocol.Emerging || tick < e.PhaseTick {
		return 0
	}
	return -1.68 * (1 - easeKing(float32(tick-e.PhaseTick)/15))
}
func drawKing(g *PrimitiveGeometry, e protocol.EnemyState, s protocol.Snapshot, scene *StylizedScene) {
	s = morgraveClock(s)
	death := float32(0)
	if e.Dead && s.Victory && e.Kind == protocol.Morgrave {
		death = min(1, max(float32(0), float32(float64(s.Tick)-float64(e.PhaseTick))+s.FrameOffset*protocol.TickRate)/30)
		s.King = &protocol.KingState{Direction: e.Aim.Sub(e.Position).Normalize(), Phase: 2, PhaseStart: e.PhaseTick, Action: protocol.Approach, Start: e.PhaseTick, End: e.PhaseTick + 30}
	} else if s.King == nil || e.Dead {
		return
	}
	k := s.King
	mode := 0
	if scene == nil {
		mode = 1
	}
	kit := &g.king[mode]
	if kit[0].VertexCount == 0 {
		for i, b := range forgeKing(mode == 1) {
			kit[i] = b.upload()
		}
	}
	shadow := scene != nil && scene.shadowPass
	e.Aim = e.Position.Add(k.Direction)
	if k.Phase == 2 && k.Action == protocol.Approach && e.Velocity.Length() > .1 {
		// Run around the quarry, not sideways while staring through the flank.
		e.Aim = e.Position.Add(e.Velocity.Normalize())
	}
	facing := g.swarmFacing(e, float64(s.Tick)+float64(s.FrameOffset)*protocol.TickRate)
	scale := morgraveScale
	if e.Kind == protocol.SummonAltar {
		scale = 1
	}
	age := float32(float64(s.Tick)-float64(k.Start)) + s.FrameOffset*protocol.TickRate
	height := kingLeapWorldHeight(s)
	root := modelTransform(worldPosition(e.Position, height), v3(scale, scale, scale), facing.yaw)
	if scene != nil && !shadow {
		scene.setInt("useNormalMap", 0)
		scene.setFloat("actorLight", 1)
		defer scene.setFloat("actorLight", 0)
		defer scene.setFloat("swarmGlow", 0)
	} else if scene == nil {
		defer rl.SetShaderValue(g.shader, g.skullGlow, []float32{0}, rl.ShaderUniformFloat)
	}
	p := kingPose(s)
	charge := kingRuneCharge(k, age)
	fire := kingSoulFire(k, p, age)
	if e.Dead {
		charge, fire = 0, 0
	}
	draw := func(part int, m rl.Matrix) {
		mat := g.material
		if shadow {
			mat = scene.depthMaterial
		} else {
			key := materialMetal
			glow := float32(.09)
			switch part {
			case mantle:
				key = materialCloth
			case parade:
				glow = .24
			case skullFace:
				key = materialBone
				glow = .83
			case reliquary:
				key = materialStone
			case soul:
				glow = 1.1
			case kingRunes:
				glow = .24 + 1.36*charge + .54*fire
			case kingSoulFlame:
				glow = .58 + .28*fire
			case fissure:
				glow = .40
				if k.Phase == 2 {
					glow = .82
				}
				glow += .36 * p.cry
				if k.Action == protocol.KingLeap && age < config.KingLeapWindup {
					glow += .34 * easeKing((age-8)/max(float32(1), config.KingLeapWindup-8))
				}

				if k.Action == protocol.Exposed && k.Phase == 2 {
					// Drain the crack light as the body sags, then a short
					// blue pulse when the next burst is about to begin.
					left := float32(k.End-k.Start) - age
					pulse := float32(0)
					if left > 0 && left < kingRiseTicks {
						pulse = kingSin(math.Pi * (1 - left/kingRiseTicks))
					}
					glow = mixKing(glow, .18+.12*(.5+.5*kingSin(age*.65)), p.tired) + .65*pulse
				}
			}
			if scene != nil {
				mat = scene.materials[materialRoyal]
				scene.setFloat("specularStrength", surfaceStyles[key].specular)
				scene.setFloat("swarmGlow", glow)
			} else {
				rl.SetShaderValue(g.shader, g.skullGlow, []float32{glow}, rl.ShaderUniformFloat)
			}
			tint := rl.White
			if part == kingRunes {
				v := uint8(125 + 130*min(float32(1), charge+.55*fire))
				tint.R, tint.G, tint.B = v, v, v
			}
			mat.GetMap(rl.MapDiffuse).Color = tint
		}
		rl.DrawMesh(kit[part], mat, rl.MatrixMultiply(m, root))
		if scene != nil {
			scene.drawCalls++
			if shadow {
				scene.shadowDraws++
			}
		}
	}
	at := func(p point3) rl.Matrix { return rl.MatrixTranslate(p.X, p.Y, p.Z) }
	if e.Kind == protocol.SummonAltar {
		draw(reliquary, rl.MatrixIdentity())
		draw(soul, at(v3(0, .067*kingSin(frameTime(s)*8), 0)))
		return
	}
	if e.Dead {
		fallen := armKing(royalPose{grip: v3(-.69, .18, .99), knee: 1, lean: 1.45, beast: 1, free: 1}, v3(-.87, 0, -.49), v3(0, 1, 0))
		p = blendKing(p, fallen, death)
	}
	tick := frameTime(s) * protocol.TickRate
	walk := min(1, e.Velocity.Length()/config.KingSpeed)
	march := k.Phase == 1 && !e.Dead
	if march {
		walk = easeKing(facing.walk)
	}
	sprint := kingSprintWeight(k, age)
	if kingUsesBeastLimbs(k) && !e.Dead {
		walk = sprint
	}
	// Accumulate displacement once per buffered frame (not per snapshot
	// or render pass). Both shadow and main pass sample this same gait.
	cycle := float32(1.55)
	if march {
		cycle = kingWalkCycle
	}
	if p.beast > .5 {
		cycle = kingSprintCycle
	}
	step := float32(math.Mod(facing.gait*(2*math.Pi)/(5*float64(cycle)), 2*math.Pi))
	shift := .065 * kingSin(step) * walk
	bob := (.048 + .047*p.beast) * kingCos(2*step) * walk
	if march {
		bob = -.035 * kingCos(2*step) * walk
		if k.Action == protocol.Approach && p.drag > 0 {
			p = kingWalkSway(p, step, walk)
		}
	}
	pelvis := v3(shift, 1.73-.78*p.beast-1.11*p.knee+bob-.18*p.stride, .13*p.beast+.16*p.stride)
	if march {
		pelvis = kingWalkPelvis(p, step, walk, pelvis, k.Action == protocol.Approach)
	}
	torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
	joint := func(x, y, z float32) point3 { return rl.Vector3Transform(v3(x, y, z), torso) }
	chest := rl.MatrixMultiply(modelTransform(v3(0, .62, 0), v3(.74+.025*p.cry, 1.19+.035*p.cry, .78+.065*p.cry), 0), torso)
	draw(cuirass, chest)
	draw(fissure, chest)
	head := kingHeadFrame(p, torso)
	draw(helm, head)
	draw(skullFace, head)
	if death < .46 {
		draw(diadem, head)
	}
	cape := joint(0, 1.13, -.36)
	length := min(1.48, (cape.Y-.12)/1.76)
	billow := .055*kingSin(tick*.14) + .13*walk*kingSin(step-.9) + .42*p.beast*walk
	if e.Dead {
		billow = 0
	}
	draw(mantle, rl.MatrixMultiply(rl.MatrixRotateX(-.13-billow), modelTransform(cape, v3(.69, max(.08, length), 1), p.twist*.48-facing.lag*.57)))
	// Position the broad face ON the right pauldron even as the stride
	// bobs, rather than pinning the grip in world space under a moving pad.
	if p.socket > 0 {
		anchor := rl.Vector3Add(joint(-.45, 1.06, 0), v3(-.045, .262, .015))
		nominal := kingCarry(p.beast, 0).along(.68)
		p.grip = rl.Vector3Add(p.grip, rl.Vector3Scale(rl.Vector3Subtract(anchor, nominal), p.socket))
	}
	weapon := bladeMatrix(p.grip, p.axis, p.edge, 1, 1)
	draw(sword, weapon)
	if !shadow {
		draw(kingRunes, weapon)
	}
	link := func(a, b point3, w float32) {
		d := rl.Vector3Subtract(b, a)
		draw(vambrace, kingAxis(rl.Vector3Lerp(a, b, .5), d, rl.Vector3Length(d), w))
	}
	for _, x := range []float32{-1, 1} {
		phase := step
		if x < 0 {
			phase += math.Pi
		}
		foot := v3(x*(.245+.21*p.stride+.11*p.beast), .011+(.24+.20*p.beast)*walk*max(0, kingSin(phase)), (.43+.31*p.beast)*walk*kingCos(phase)+x*(.19+.38*p.knee+.38*p.stride)-.41*p.beast)
		pitch := float32(0)
		if march {
			foot, pitch = kingWalkFoot(p, x, phase, walk, k.Action == protocol.Approach)
		}
		if p.beast == 1 && kingUsesBeastLimbs(k) && !e.Dead {
			// Interpolate the actual outgoing sprint extremity to the
			// planted crouch, rather than snapping two sets of feet.
			foot = kingSprintFoot(x, phase, p.tired, sprint)
			// Tuck the feet under the pelvis in flight rather than
			// playing the normal running cycle above the floor.
			tucked := v3(x*.34, .47+.10*x, -.23+.23*x)
			foot = rl.Vector3Lerp(foot, tucked, p.flight)
		}
		knee := v3(foot.X, .92-.30*p.beast+.17*walk*max(0, kingSin(phase)), .21+foot.Z*.52+.21*p.stride+.30*p.beast)
		if x < 0 {
			knee.Y -= .73 * p.knee
			knee.Z += .34 * p.knee
		}
		if p.flight > 0 {
			knee.Y = max(knee.Y, foot.Y+.28*p.flight)
			knee.Z += .25 * p.flight
		}
		hip := v3(x*.22+shift, pelvis.Y, pelvis.Z)
		if march {
			knee = rl.Vector3Lerp(knee, kingWalkKnee(hip, foot), walk)
		}
		boot := modelTransform(foot, v3(.71, 1, .96), x*.16)
		if march {
			boot = rl.MatrixMultiply(rl.MatrixRotateX(pitch), boot)
		}
		draw(bootPlate, boot)
		link(foot, knee, .84)
		link(knee, hip, .94)
		shoulder := joint(x*.45, 1.06, 0)
		hand := p.grip
		if x > 0 {
			swing := .16 * walk * kingCos(step)
			if march {
				swing = -.29 * walk * kingCos(step)
			}
			relaxed := joint(.54, -.14, swing)
			support := kingSupport(step, walk)
			if p.beast == 1 && kingUsesBeastLimbs(k) && !e.Dead {
				// The supporting fist stays grounded throughout the
				// vulnerable beat; the chest breathes around it.
				support = kingSprintSupport(step, sprint)
				// Free hand coils near the chest at apex, then drives
				// down and forward into the same contact floor.
				support = rl.Vector3Lerp(support, v3(.76, 1.14, 1.01), p.flight)
				support = rl.Vector3Lerp(support, v3(.68, .17, 1.50), p.claw)
			}
			freeEnd := rl.Vector3Lerp(relaxed, support, p.beast)
			hand = rl.Vector3Lerp(hand, freeEnd, p.free)
			if p.bash > 0 {
				hand = rl.Vector3Lerp(hand, p.bashHand, p.bash)
			}
		}
		hand = rl.Vector3Lerp(hand, v3(x*(1.52+.10*p.cry), 2.77+.09*p.cry, -.27-.10*p.cry), p.spread)
		elbow := kingElbow(shoulder, hand, x)
		link(shoulder, elbow, .76)
		link(elbow, hand, .85)
		if x < 0 {
			// Knuckle row runs ALONG the handle; fingers curl ACROSS it.
			// Glove mesh X follows sword Y and glove Y follows sword X.
			draw(gauntlet, bladeMatrix(hand, p.edge, p.axis, .88, .78))
		} else {
			up := v3(.04, .99, .05+.13*p.beast)
			if p.bash > 0 {
				// Blend the complete fist frame; rotating only the forearm
				// would flip the glove when it reaches horizontal.
				draw(gauntlet, kingBashGlove(hand, up, p))
			} else {
				draw(gauntlet, kingAxis(hand, up, .88, .78))
			}
		}
		yaw := p.twist
		if x < 0 {
			yaw += math.Pi
		}
		pad := modelTransform(shoulder, v3(.77, .64, .77), yaw)
		draw(parade, pad)
		if !shadow && fire > .01 {
			anchor := rl.Vector3Transform(v3(.36, .12, 0), pad)
			draw(kingSoulFlame, kingFlameFrame(anchor, x, tick, fire, sprint))
		}
	}
}
