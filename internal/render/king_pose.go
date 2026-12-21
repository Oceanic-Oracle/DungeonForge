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
	grip, axis              point3
	twist, lean, knee, call float32
}

func (p royalPose) along(d float32) point3 { return rl.Vector3Add(p.grip, rl.Vector3Scale(p.axis, d)) }
func kingPose(s protocol.Snapshot) royalPose {
	k := s.King
	age := float32(s.Tick-k.Start) + s.FrameOffset*protocol.TickRate
	duration := float32(k.End - k.Start)
	t := min(1, age/max(1, duration))
	p := royalPose{grip: v3(.32, 1.43, .68), axis: rl.Vector3Normalize(v3(.74, .32, .6))}
	rest := p
	blend := func(to royalPose, a float32) {
		p.grip = rl.Vector3Lerp(p.grip, to.grip, a)
		p.axis = rl.Vector3Normalize(rl.Vector3Lerp(p.axis, to.axis, a))
		p.twist += (to.twist - p.twist) * a
		p.lean += (to.lean - p.lean) * a
		p.call += (to.call - p.call) * a
	}
	planted := royalPose{grip: v3(0, 1.91, .91), axis: v3(0, -1, 0), lean: .26}
	switch k.Action {
	case protocol.Approach:
		if duration == config.KingIntro {
			p.grip.Y += .58 * kingSin(t*math.Pi)
			p.axis.Y += 1.2*kingSin(t*math.Pi) - .63*(1-t)
			p.axis = rl.Vector3Normalize(p.axis)
		}
	case protocol.Sweep:
		a := -1.52 * easeKing(t/.64) * (1 - easeKing((t-.72)/.28))
		d := v3(kingSin(a), 0, kingCos(a))
		blend(royalPose{grip: v3(.78*d.X, 1.38-.12*d.Z, .78*d.Z), axis: d, twist: a * .68, lean: .18}, easeKing(t/.38))
	case protocol.Shockwave:
		blend(royalPose{grip: v3(0, 2.95, .49), axis: rl.Vector3Normalize(v3(0, 1, -.28)), lean: -.18}, easeKing(t/.59))
		a := easeKing((t - .69) / .31)
		angle := 1.844 - 2.67*a
		p.axis = rl.Vector3Lerp(p.axis, v3(0, kingSin(angle), kingCos(angle)), easeKing(t/.59))
		p.grip = rl.Vector3Lerp(p.grip, v3(0, 1.67, .88), a)
		p.lean += .55 * a
	case protocol.Ritual:
		planted.call = easeKing(age / 15)
		blend(planted, easeKing(age/8))
	case protocol.Recover, protocol.Exposed:
		elapsed := float32(s.Tick-k.Contact) + s.FrameOffset*protocol.TickRate
		switch k.LastAction {
		case protocol.Sweep:
			a := 1.49 * easeKing(elapsed/6)
			d := v3(kingSin(a), 0, kingCos(a))
			p = royalPose{grip: v3(.78*d.X, 1.26, .78*d.Z), axis: d, twist: a * .68, lean: .18}
		case protocol.Shockwave:
			p = royalPose{grip: v3(0, 1.67, .88), axis: v3(0, kingSin(-.826), kingCos(-.826)), lean: .37}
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
			blend(rest, easeKing((t-.45)/.55))
		}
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
		p.grip = v3(.56, 1.43-1.31*a, .57)
		p.axis = rl.Vector3Normalize(rl.Vector3Lerp(p.axis, v3(1, 0, 0), a))
	}
	tick := frameTime(s) * protocol.TickRate
	walk := min(1, e.Velocity.Length()/config.KingSpeed)
	step := tick * .34
	shift := .099 * kingSin(step) * walk
	pelvis := v3(shift, 1.14-.62*p.knee+.044*kingCos(2*step)*walk, 0)
	torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
	joint := func(x, y, z float32) point3 { return rl.Vector3Transform(v3(x, y, z), torso) }
	chest := rl.MatrixMultiply(at(v3(0, .54, 0)), torso)
	draw(cuirass, chest)
	if k.Phase >= 2 {
		draw(fissure, chest)
		draw(fissure, modelTransform(joint(-.37, .88, -.506), v3(.62, .46, .14), p.twist))
	}
	head := rl.MatrixMultiply(rl.MatrixRotateX(-.37*p.knee), rl.MatrixMultiply(at(v3(0, 1.34, .04)), torso))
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
		draw(crownPoint, rl.MatrixMultiply(rl.MatrixRotateZ(x*(-.35+1.24*a)+a), at(q)))
	}
	cape := joint(0, .96, -.495)
	length := min(1, (cape.Y-.12)/1.53)
	draw(mantle, rl.MatrixMultiply(rl.MatrixRotateX(-.13-.1*walk*kingSin(step-.9)), modelTransform(cape, v3(1, max(.08, length), 1), p.twist*.48-facing.lag*.57)))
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
		foot := v3(x*.35, .011+.2*walk*max(0, kingSin(phase)), .35*walk*kingCos(phase)+x*(.14+.38*p.knee))
		knee := v3(x*.37, .63+.12*walk*max(0, kingSin(phase)), .21+foot.Z*.52)
		if x < 0 {
			knee.Y -= .414 * p.knee
			knee.Z += .34 * p.knee
		}
		draw(bootPlate, at(foot))
		link(foot, knee, 1.04)
		link(knee, v3(x*.29, pelvis.Y, 0), 1.16)
		shoulder := joint(x*.69, .87, 0)
		hand := p.along(x * .18)
		if x < 0 {
			hand = rl.Vector3Lerp(hand, v3(-1.27, 2.38, .43), p.call)
		}
		elbow := rl.Vector3Lerp(shoulder, hand, .49)
		elbow.X += x * .276
		elbow.Y -= .32
		elbow.Z -= .1
		link(shoulder, elbow, .91)
		link(elbow, hand, .83)
		draw(gauntlet, kingAxis(hand, p.axis, 1, 1))
		size := float32(.62)
		if x > 0 {
			size = 1
			if k.Phase == 3 {
				a := min(1, float32(s.Tick-k.PhaseStart)/17)
				if a < 1 && !e.Dead {
					q := shoulder
					q.X += a * 1.1
					q.Y += kingSin(a*math.Pi)*.6 - a*a*1.8
					draw(parade, rl.MatrixMultiply(rl.MatrixRotateZ(a*4), at(q)))
				}
				draw(gauntlet, at(shoulder))
				draw(fissure, modelTransform(shoulder, v3(.41, .36, .41), 0))
				continue
			}
		}
		draw(parade, modelTransform(shoulder, v3(size, size, size), p.twist))
	}
}
