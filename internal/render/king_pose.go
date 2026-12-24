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

type royalPose struct {
	grip, axis                                         point3
	twist, lean, knee, call, chain, rush, free, stride float32
}

func (p royalPose) along(d float32) point3 { return rl.Vector3Add(p.grip, rl.Vector3Scale(p.axis, d)) }
func (p royalPose) chainHand() point3 {
	return rl.Vector3Lerp(p.along(-.18), v3(-.62, 2.25, 1.23), p.chain)
}

// One continuous cut. The hips lead, the tip crosses the middle of the
// sector on the server contact tick and carries on past the other shoulder.
func kingCut(angle float32) royalPose {
	d := v3(kingSin(angle), 0, kingCos(angle))
	return royalPose{
		grip: v3(.91*d.X, 1.52-.24*d.Z, .91*d.Z),
		axis: d, twist: angle*.59 + .24, lean: .22 + .12*d.Z, stride: 1,
	}
}

func kingPose(s protocol.Snapshot) royalPose {
	k := s.King
	age := float32(s.Tick-k.Start) + s.FrameOffset*protocol.TickRate
	duration := float32(k.End - k.Start)
	t := min(1, age/max(1, duration))
	// Solve the pitch from the grip height so the blade scrapes the tiles
	// throughout the stride, including at fractional render ticks.
	time := frameTime(s)
	h := float32(1.63) + .052*kingSin(time*7.2)
	pitch := (.045 - h) / kingBlade
	run := float32(math.Sqrt(float64(1 - pitch*pitch)))
	a := float32(-2.39) + .062*kingSin(time*3.6)
	p := royalPose{grip: v3(-.65, h, -.04), axis: v3(kingSin(a)*run, pitch, kingCos(a)*run), twist: -.24, free: 1, lean: .07}
	rest := p
	blend := func(to royalPose, a float32) {
		p.grip = rl.Vector3Lerp(p.grip, to.grip, a)
		p.axis = rl.Vector3Normalize(rl.Vector3Lerp(p.axis, to.axis, a))
		p.twist += (to.twist - p.twist) * a
		p.lean += (to.lean - p.lean) * a
		p.call += (to.call - p.call) * a
		p.chain += (to.chain - p.chain) * a
		p.rush += (to.rush - p.rush) * a
		p.free += (to.free - p.free) * a
		p.stride += (to.stride - p.stride) * a
	}
	planted := royalPose{grip: v3(0, 2.36, .91), axis: v3(0, -1, 0), lean: .26}
	thrust := royalPose{grip: v3(0, 2.29, 1.14), axis: v3(0, -1, 0), lean: .33}
	cast := royalPose{grip: v3(.78, 1.55, .28), axis: rl.Vector3Normalize(v3(.65, -.72, -.78)), chain: 1, twist: .54, lean: .22}
	rush := royalPose{grip: v3(-.74, 1.36, .17), axis: rl.Vector3Normalize(v3(-.46, -.49, -.83)), free: 1, rush: 1, twist: -.83, lean: .51}
	switch k.Action {
	case protocol.Roar:
		raised := royalPose{grip: v3(0, 3.65, 1.04), axis: v3(0, -1, 0), lean: -.13}
		blend(raised, easeKing(t/.36))
		blend(thrust, easeKing((t-.72)/.18))
	case protocol.Hook:
		blend(cast, easeKing(t/.47))
		p.chain *= easeKing((t - .52) / .48)
	case protocol.Pull:
		p = cast
		p.chain -= .48 * easeKing(t)
	case protocol.Brace:
		blend(rush, easeKing(t/.65))
		p.lean -= .23 * kingSin(t*math.Pi)
	case protocol.Shoulder:
		p = rush
	case protocol.Sweep:
		u := max(0, (t-.63)/.37)
		blend(kingCut(-2.27*max(0, kingCos(math.Pi*.5*u))), easeKing(t/.56))
	case protocol.Shockwave:
		blend(royalPose{grip: v3(0, 3.64, .49), axis: rl.Vector3Normalize(v3(0, 1, -.28)), lean: -.18}, easeKing(t/.59))
		a := easeKing((t - .69) / .31)
		angle := 1.844 - 2.67*a
		p.axis = rl.Vector3Lerp(p.axis, v3(0, kingSin(angle), kingCos(angle)), easeKing(t/.59))
		p.grip = rl.Vector3Lerp(p.grip, v3(0, 1.93, .88), a)
		p.lean += .55 * a
	case protocol.Ritual:
		planted.call = easeKing(age / 15)
		blend(planted, easeKing(age/8))
	case protocol.Recover, protocol.Exposed:
		elapsed := float32(s.Tick-k.Contact) + s.FrameOffset*protocol.TickRate
		switch k.LastAction {
		case protocol.Roar:
			p = thrust
			p.lean -= .46 * kingSin(t*math.Pi)
		case protocol.Pull, protocol.Hook:
			p = cast
			if k.LastAction == protocol.Pull {
				p.chain = .52
			}
		case protocol.Shoulder:
			p = rush
			p.lean += .2 * kingSin(t*math.Pi)
		case protocol.Sweep:
			p = kingCut(2.19 * kingSin(math.Pi*.5*min(1, elapsed/9)))
		case protocol.Shockwave:
			p = royalPose{grip: v3(0, 1.93, .88), axis: v3(0, kingSin(-.826), kingCos(-.826)), lean: .37}
		case protocol.Ritual:
			p = planted
			p.call = 1 - easeKing(elapsed/12)
		}
		if k.Action == protocol.Exposed {
			blend(planted, easeKing(age/9))
			p.knee = easeKing(age/13) * (1 - easeKing((t-.71)/.29))
			p.grip.Y -= .37 * p.knee
			p.lean += .35 * p.knee
		}
		if k.Action == protocol.Exposed {
			blend(rest, easeKing((t-.78)/.22))
		} else {
			back := easeKing((t - .45) / .55)
			blend(rest, back)
			if k.LastAction == protocol.Sweep {
				// Return the hilt around the hips rather than through the waist.
				p.grip.Z += 1.02 * kingSin(back*math.Pi)
			}
		}
	}
	// A low recovery must pivot on the point instead of cutting through the floor.
	if drop := p.along(kingBlade).Y; drop < .035 && k.Action != protocol.Ritual && k.Action != protocol.Roar && k.Action != protocol.Exposed && k.LastAction != protocol.Ritual && k.LastAction != protocol.Roar {
		p.grip.Y += .035 - drop
	}
	return p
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
	if e.Kind != protocol.SkeletonWarrior || e.Dead || e.PhaseTick == 0 || tick < e.PhaseTick {
		return 0
	}
	return -1.68 * (1 - easeKing(float32(tick-e.PhaseTick)/15))
}
func drawKing(g *PrimitiveGeometry, e protocol.EnemyState, s protocol.Snapshot, scene *StylizedScene) {
	death := float32(0)
	if e.Dead && s.Victory && e.Kind == protocol.Morgrave {
		death = min(1, float32(s.Tick-e.PhaseTick)/30)
		s.King = &protocol.KingState{Direction: e.Aim.Sub(e.Position).Normalize(), Phase: 3, PhaseStart: e.PhaseTick, Action: protocol.Approach, Start: e.PhaseTick, End: e.PhaseTick + 30}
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
	facing := g.swarmFacing(e, float64(s.Tick))
	root := modelTransform(worldPosition(e.Position, 0), v3(1, 1, 1), facing.yaw)
	if scene != nil && !shadow {
		scene.setInt("useNormalMap", 0)
		scene.setFloat("actorLight", 1)
		defer scene.setFloat("actorLight", 0)
		defer scene.setFloat("swarmGlow", 0)
	}
	draw := func(part int, m rl.Matrix) {
		mat := g.material
		if shadow {
			mat = scene.depthMaterial
		} else if scene != nil {
			key := materialMetal
			glow := float32(.09)
			switch part {
			case mantle:
				key = materialCloth
			case skullFace:
				key = materialBone
				glow = .36
			case reliquary:
				key = materialStone
			case soul:
				glow = 1.1
			case fissure:
				glow = .73
				if k.Action == protocol.Exposed {
					glow += .53 * kingSin(frameTime(s)*14)
				}
			}
			mat = scene.materials[materialRoyal]
			scene.setFloat("specularStrength", surfaceStyles[key].specular)
			scene.setFloat("swarmGlow", glow)
		}
		if !shadow {
			mat.GetMap(rl.MapDiffuse).Color = rl.White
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
	p := kingPose(s)
	if e.Dead {
		p.knee = easeKing(death * 2)
		p.lean = 1.5 * easeKing(death)
		a := easeKing(death * 1.6)
		p.grip = v3(.56+.42*a, 1.43-1.25*a, .57+.45*a)
		p.axis = rl.Vector3Normalize(rl.Vector3Lerp(p.axis, v3(.87, 0, -.49), a))
	}
	tick := frameTime(s) * protocol.TickRate
	walk := min(1, e.Velocity.Length()/config.KingSpeed)
	step := tick * .24
	shift := .065 * kingSin(step) * walk
	pelvis := v3(shift, 1.73-1.11*p.knee+.048*kingCos(2*step)*walk-.24*p.rush-.2*p.stride, .16*p.stride)
	torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
	joint := func(x, y, z float32) point3 { return rl.Vector3Transform(v3(x, y, z), torso) }
	chest := rl.MatrixMultiply(modelTransform(v3(0, .62, 0), v3(.74, 1.19, .78), 0), torso)
	draw(cuirass, chest)
	if k.Phase >= 2 {
		draw(fissure, chest)
		draw(fissure, modelTransform(joint(-.25, .97, -.395), v3(.53, .49, .14), p.twist))
	}
	head := rl.MatrixMultiply(rl.MatrixRotateX(-.37*p.knee), rl.MatrixMultiply(modelTransform(v3(0, 1.54, .06), v3(.76, .88, .8), -p.twist*.48), torso))
	draw(helm, head)
	draw(skullFace, head)
	if death < .46 {
		draw(diadem, head)
	}
	for i := -1; i <= 1; i++ {
		x := float32(i)
		a := easeKing(death * 1.39)
		q := rl.Vector3Transform(v3(x*.395, .32, .33-.47*x*x), head)
		q.X += x * a * 1.3
		q.Z += a * (1 - 2*x*x)
		q.Y = q.Y*(1-a) + .12*a + kingSin(a*math.Pi)*.76
		spire := rl.MatrixMultiply(rl.MatrixScale(.85, .89-.2*x*x, 1), rl.MatrixRotateZ(x*(.35+1.24*a)+a))
		draw(crownPoint, rl.MatrixMultiply(spire, at(q)))
	}
	cape := joint(0, 1.13, -.36)
	length := min(1.48, (cape.Y-.12)/1.76)
	billow := .055*kingSin(tick*.14) + .13*walk*kingSin(step-.9) + .48*p.rush
	if e.Dead {
		billow = 0
	}
	draw(mantle, rl.MatrixMultiply(rl.MatrixRotateX(-.13-billow), modelTransform(cape, v3(.69, max(.08, length), 1), p.twist*.48-facing.lag*.57)))
	draw(sword, kingAxis(p.grip, p.axis, 1, 1))
	link := func(a, b point3, w float32) {
		d := rl.Vector3Subtract(b, a)
		draw(vambrace, kingAxis(rl.Vector3Lerp(a, b, .5), d, rl.Vector3Length(d), w))
	}
	for _, x := range []float32{-1, 1} {
		phase := step
		if x < 0 {
			phase += math.Pi
		}
		foot := v3(x*(.245+.21*p.stride), .011+.24*walk*max(0, kingSin(phase)), .43*walk*kingCos(phase)+x*(.19+.38*p.knee+.38*p.stride))
		knee := v3(foot.X, .92+.17*walk*max(0, kingSin(phase)), .21+foot.Z*.52+.21*p.stride)
		if x < 0 {
			knee.Y -= .73 * p.knee
			knee.Z += .34 * p.knee
		}
		draw(bootPlate, modelTransform(foot, v3(.71, 1, .96), x*.16))
		link(foot, knee, .73)
		link(knee, v3(x*.22+shift, pelvis.Y, pelvis.Z), .84)
		shoulder := joint(x*.51, 1.06, 0)
		hand := p.along(x * .18)
		if x < 0 {
			hand = rl.Vector3Lerp(p.chainHand(), v3(-1.18, 2.88, .43), p.call)
		} else {
			hand = rl.Vector3Lerp(hand, v3(.62, 1.59+.42*p.rush, .23+.17*walk*kingCos(step)+.55*p.rush), p.free)
		}
		elbow := rl.Vector3Lerp(shoulder, hand, .49)
		elbow.X += x * .183
		elbow.Y -= .24
		elbow.Z -= .15
		link(shoulder, elbow, .64)
		link(elbow, hand, .71)
		draw(gauntlet, kingAxis(hand, p.axis, .88, .78))
		size := float32(.64)
		if x > 0 {
			size = .77
			if k.Phase == 3 {
				a := min(1, float32(s.Tick-k.PhaseStart)/17)
				if a < 1 && !e.Dead {
					q := shoulder
					q.X += a * 1.1
					q.Y += kingSin(a*math.Pi)*.6 - a*a*1.8
					draw(parade, rl.MatrixMultiply(rl.MatrixRotateZ(a*4), modelTransform(q, v3(size, size, size), 0)))
				}
				draw(gauntlet, at(shoulder))
				draw(fissure, modelTransform(shoulder, v3(.41, .36, .41), 0))
				continue
			}
		}
		yaw := p.twist
		if x < 0 {
			yaw += math.Pi
		}
		draw(parade, modelTransform(shoulder, v3(size, size, size), yaw))
	}
}
