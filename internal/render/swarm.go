package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func swarmTime(s protocol.Snapshot) float64 {
	if s.SwarmTick > 0 {
		return s.SwarmTick
	}
	return float64(s.Tick)
}
func windup(e protocol.EnemyState, tick float64) float32 {
	if e.ImpactTick == 0 {
		return 0
	}
	if tick >= float64(e.ImpactTick) {
		return 1
	}
	left := float32(float64(e.ImpactTick) - tick)
	if e.State == "bite" {
		return max(0, 1-left/config.RatBiteTicks)
	}
	if e.Kind == protocol.BoneRat {
		return min(1, max(0, float32(tick-float64(e.PhaseTick))/config.RatWindupTicks))
	}
	return max(0, 1-left/config.SkullWindupTicks)
}

type swarmPose struct {
	tick      float64
	yaw, lag  float32
	position  protocol.Vec2
	gait      float64
	walk      float32
	course    float32 // ghoul travel angle relative to the target
	lastGhoul *ghoulMotion
}

func (g *PrimitiveGeometry) swarmFacing(e protocol.EnemyState, tick float64) swarmPose {
	if g.poses == nil {
		g.poses = make(map[protocol.EntityID]swarmPose)
	}
	old, ok := g.poses[e.ID]
	d := e.Aim.Sub(e.Position)
	yaw := old.yaw
	if d.Length() > .001 {
		yaw = float32(math.Atan2(float64(d.X), float64(d.Y)))
	}
	lag := float32(0)
	if ok && tick >= old.tick && tick-old.tick < 10 {
		turn := float32(math.Remainder(float64(yaw-old.yaw), 2*math.Pi))
		lag = min(1, max(-1, old.lag*float32(math.Exp(-.24*float64(tick-old.tick)))+turn))
	}
	gait, walk, course := old.gait, old.walk, old.course
	if ok && tick >= old.tick && tick-old.tick < 10 {
		stride := e.Position.Sub(old.position)
		sign := 1.
		if stride.Dot(d) < 0 {
			sign = -1
		}
		if e.Kind == protocol.Ghoul {
			// A full two-step cycle covers 2.16 m. A leap never advances the feet.
			fade := float32(tick-old.tick) / 4
			if e.State == "move" && e.Velocity.Length() > .1 {
				// Keep the last stride direction through the stop, even when
				// the simulation has zeroed velocity for an attack.
				if distance := stride.Length(); distance > .0001 {
					heading := math.Atan2(float64(stride.X), float64(stride.Y)) - float64(yaw)
					// Prefer the same leading leg on nearly lateral strides.
					if math.Abs(math.Cos(heading)) < .05 && walk > 0 {
						sign = math.Copysign(1, math.Cos(heading-float64(course)))
					}
					if sign < 0 {
						heading += math.Pi
					}
					course = float32(math.Remainder(heading, 2*math.Pi))
					gait += sign * float64(distance) / ghoulStride
				}
				walk = min(1, walk+fade)
			} else {
				walk = max(0, walk-fade)
			}
		} else if e.Kind == protocol.BoneRat {
			// A quadruped trot, only on the ground. A pounce must not
			// fast-forward several paw cycles before the landing.
			if e.State != "pounce" && e.State != "dead" {
				gait += sign * float64(stride.Length()) * (2 * math.Pi / 1.05)
			}
		} else if e.Kind == protocol.Morgrave {
			gait += sign * float64(stride.Length()) * 5
			// A short fade on gait envelopes avoids popping the feet
			// into a fresh stride at an approach/attack boundary. The
			// sprint uses its own explicit phase-II curve unchanged.
			fade := float32(tick-old.tick) / 3
			if e.Velocity.Length() > .05 {
				walk = min(1, walk+fade)
			} else {
				walk = max(0, walk-fade)
			}
		} else {
			gait += sign * float64(stride.Length()) * 5
		}
	} else {
		walk = 0
	}
	p := swarmPose{tick: tick, yaw: yaw, lag: lag, position: e.Position, gait: gait, walk: walk, course: course}
	if e.Kind == protocol.Ghoul && tick >= old.tick && tick-old.tick < 10 {
		p.lastGhoul = old.lastGhoul
	}
	g.poses[e.ID] = p
	return p
}

func drawSwarm(g *PrimitiveGeometry, e protocol.EnemyState, tick float64, s *StylizedScene) {
	if e.Dead && e.Kind != protocol.BoneRat {
		delete(g.poses, e.ID)
		swarmDebris(e, tick)
		return
	}
	mode := 0
	shadow := s != nil && s.shadowPass
	if s == nil {
		mode = 1
	}
	kit := &g.swarm[mode]
	if kit[0].VertexCount == 0 {
		parts := buildSwarm(s == nil)
		for i := range parts {
			kit[i] = parts[i].upload()
		}
	}
	pose := g.swarmFacing(e, tick)
	// raymath MatrixRotateY sets M8=-sin(angle). modelTransform negates yaw.
	lift := hordeLift(e, tick)
	root := modelTransform(worldPosition(e.Position, lift), v3(1, 1, 1), pose.yaw)
	mat := g.material
	if shadow {
		mat = s.depthMaterial
	} else if s != nil {
		mat = s.materials[materialBone]
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", surfaceStyles[materialBone].specular)
		s.setFloat("actorLight", 1)
		defer s.setFloat("actorLight", 0)
	}
	draw := func(part swarmPart, m rl.Matrix, tint color.RGBA) {
		if !shadow {
			mat.GetMap(rl.MapDiffuse).Color = tint
		}
		rl.DrawMesh(kit[part], mat, rl.MatrixMultiply(m, root))
		if s != nil {
			s.drawCalls++
			if shadow {
				s.shadowDraws++
			}
		}
	}
	glow := func(part swarmPart, strength float32, transform rl.Matrix) {
		if shadow {
			return
		}
		if s != nil {
			s.setFloat("swarmGlow", strength)
			defer s.setFloat("swarmGlow", 0)
		} else if part == skullHeat {
			rl.SetShaderValue(g.shader, g.skullGlow, []float32{strength}, rl.ShaderUniformFloat)
			defer rl.SetShaderValue(g.shader, g.skullGlow, []float32{0}, rl.ShaderUniformFloat)
		}
		tint := color.RGBA{255, uint8(105 + min(150, strength*64)), 130, 255}
		if part == skullHeat {
			tint = color.RGBA{uint8(45 + min(210, strength*66)), uint8(130 + min(125, strength*48)), 255, 255}
		}
		draw(part, transform, tint)
	}
	phase := float64(tick)*.63 + float64(e.ID)
	speed := min(1, e.Velocity.Length()/6.4)
	progress := windup(e, tick)
	tr := rl.MatrixTranslate
	mul := rl.MatrixMultiply
	if e.Kind == protocol.BoneRat {
		if e.Dead {
			delete(g.poses, e.ID)
			// Roll around the spine, then let the tail and paws settle.
			fall := animStep(float32(tick-float64(e.PhaseTick)) / 9)
			roll := mul(tr(0, -.3, 0), rl.MatrixRotateZ(1.48*fall))
			root = mul(mul(roll, tr(0, .3-.11*fall, 0)), root)
			if s != nil {
				s.contact(worldPosition(e.Position, 0), .33, .62, pose.yaw, 155)
			}
			draw(ratBody, rl.MatrixIdentity(), rl.White)
			draw(ratHead, tr(0, 0, .025*fall), rl.White)
			draw(ratJaw, mul(rl.MatrixRotateX(-.38*fall), tr(0, .224, .299+.025*fall)), rl.White)
			for _, k := range []float32{-1, 1} {
				for _, z := range []float32{-1, 1} {
					draw(ratLeg, mul(rl.MatrixRotateX((.24*k-.56*z)*fall), tr(k*.162, .277, z*.228)), rl.White)
				}
			}
			tail := tr(0, .335, -.348)
			for i := range 8 {
				taper := 1 - float32(i)*.107
				tail = mul(rl.MatrixRotateX(.23*fall), tail)
				draw(ratTail, mul(rl.MatrixScale(taper, taper, 1), tail), rl.White)
				tail = mul(tr(0, 0, -.104), tail)
			}
			return
		}
		crouch, air := progress, float32(0)
		if e.State == "pounce" {
			takeoff := float64(e.PhaseTick + config.RatWindupTicks)
			u := max(0, min(1, (tick-takeoff)/max(1, float64(e.ImpactTick)-takeoff)))
			// A shorter committed flight produces a lower arc at the same takeoff speed.
			duration := float32(float64(e.ImpactTick) - takeoff)
			air = float32(math.Sin(math.Pi*u)) * min(1, max(0, duration/config.RatFlightTicks))
			crouch = max(0, 1-3*float32(u))
		}
		if e.State == "recover" && tick >= float64(e.PhaseTick) {
			crouch = max(0, 1-float32(tick-float64(e.PhaseTick))/5)
		}
		stride := float32(math.Sin(pose.gait)) * speed * (1 - air)
		lift := .13*air - .064*crouch
		root = mul(mul(rl.MatrixScale(1, 1-.1*crouch, 1+.17*air), tr(0, lift, 0)), root)
		if s != nil {
			s.contact(worldPosition(e.Position, 0), .32, .56, pose.yaw, 145)
		}
		draw(ratBody, rl.MatrixIdentity(), rl.White)
		snap, open := float32(0), progress
		if e.State == "bite" {
			open = float32(math.Sin(math.Pi * float64(progress)))
			snap = max(0, progress*3-2) - .35*open
		}
		if e.State == "recover" {
			snap = crouch
		}
		head := tr(0, .045*open, .13*snap)
		draw(ratHead, head, rl.White)
		draw(ratJaw, mul(mul(rl.MatrixRotateX(-.63*open+.08*stride), tr(0, .224, .299)), head), rl.White)
		for _, x := range []float32{-1, 1} {
			for _, z := range []float32{-1, 1} {
				angle := (stride*x*.68 + air*1.04 + crouch*.85) * z
				if z > 0 {
					angle += snap * .83
				}
				pawY := float32(.277)
				// Diagonal pairs alternate. Flex the returning paws into the
				// body rather than rocking all four rigid legs into the floor.
				if e.State != "pounce" {
					arc := max(float32(0), float32(math.Cos(pose.gait))*x*z)
					pawY += .067 * arc * arc * speed
					// Rotate about the toes at touchdown: the arc's apparent
					// fore/rear reach no longer lifts the standing leg.
					if arc == 0 {
						pawY -= .263*(1-kingCos(angle)) - .04*kingSin(angle)
					}
				}
				draw(ratLeg, mul(rl.MatrixRotateX(angle), tr(x*.168, pawY, z*.228)), rl.White)
			}
		}
		tail := tr(0, .335, -.348)
		for i := 0; i < 8; i++ {
			f := float32(i)
			bend := .102*float32(math.Sin(phase*.44-float64(i)*.56)) + .16*pose.lag
			pitch := float32(0)
			if i == 0 {
				pitch = .76
			}
			if i == 3 {
				pitch = -.54
			}
			if i == 5 {
				pitch = -.3
			}
			tail = mul(mul(rl.MatrixRotateX(pitch), rl.MatrixRotateY(bend)), tail)
			taper := 1 - f*.107
			draw(ratTail, mul(rl.MatrixScale(taper, taper, 1), tail), rl.White)
			tail = mul(tr(0, 0, -.104), tail)
		}
		glow(ratEyes, 1.8, head)
		return
	}
	h := 1.1 + .068*float32(math.Sin(phase*.23))
	if e.State == "dive" {
		h -= .55 * max(0, 1-float32(float64(e.ImpactTick)-tick)/config.SkullFlightTicks)
	}
	tilt := mul(rl.MatrixRotateX(-speed*.28+.15*progress), rl.MatrixRotateZ(-pose.lag*.45))
	root = mul(mul(tilt, tr(0, h, 0)), root)
	if s != nil {
		s.contact(worldPosition(e.Position, 0), .41, .4, 0, 85)
	}
	draw(skullBone, rl.MatrixIdentity(), rl.White)
	draw(skullJaw, mul(rl.MatrixRotateX(-.12-.69*progress), tr(0, -.2, .047)), rl.White)
	glow(skullHeat, .35+progress*(1.4+2*progress), rl.MatrixIdentity())
	if !shadow && h+lift > 0 {
		drawSkullFire(e, h+lift, phase, progress)
	}
}
func swarmDebris(e protocol.EnemyState, tick float64) {
	if e.State == "exploded" {
		drawSkullBlast(e, tick)
		return
	}
	start := float64(e.PhaseTick)
	height := float32(.29)
	if e.Kind == protocol.ExplodingSkull {
		height = 1.1
	}
	if start == 0 || tick < start || tick-start >= 21 {
		return
	}
	t := float32(tick-start) / 21
	for i := 0; i < 15; i++ {
		d := radial(float64(i) * 2.4)
		p := e.Position.Add(protocol.Vec2{X: d.X, Y: d.Z}.Mul(t * .63))
		y := max(.06, height+float32(i%5)*t-5*t*t)
		rl.DrawCube(worldPosition(p, y), .082*(1-t), .13*(1-t), .062, rgb(0xe3caa4))
	}
}
