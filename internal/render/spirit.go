package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func drawSpiritArea(e p.EnemyState, tick float64) {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	switch {
	case e.Dead:
		t := age / config.SpiritColdTicks
		if t >= 1 {
			return
		}
		r := config.SpiritColdRadius * t
		skullBand(e.Position, .13, r, .36, rl.Fade(rgb(0x49b8ff), .54*(1-t)))
		skullBand(e.Position, .15, r, .085, rl.Fade(rgb(0xcdffff), 1-t*t))
		for i := range 18 {
			d := radial(float64(i) * math.Pi / 9)
			pos := rl.Vector3Add(worldPosition(e.Position, .12), rl.Vector3Scale(d, r-.12))
			rl.DrawCylinderEx(pos, rl.Vector3Add(pos, v3(0, (1-t)*(.25+.12*float32(i%3)), 0)), .09, .01, 4, rl.Fade(rgb(0xa6eaff), 1-t))
		}
	case e.State == "scream_end" && tick >= float64(e.PhaseTick):
		u := min(1, age/config.SpiritRecovery)
		r := config.SpiritScreamRadius * (1 - (1-u)*(1-u))
		skullBand(e.Position, .16, r, .42, rl.Fade(rgb(0x56e5bf), .65*(1-u*u)))
		skullBand(e.Position, .19, r, .10, rl.Fade(rgb(0xe0fff8), 1-u*u))
		for i := range 24 {
			p := rl.Vector3Add(worldPosition(e.Position, .18), rl.Vector3Scale(radial(float64(i)*math.Pi/12), r))
			rl.DrawCylinderEx(p, rl.Vector3Add(p, v3(0, (1-u)*(.58+.17*float32(i%3)), 0)), .11, .01, 5, rl.Fade(rgb(0x94ffe0), .7*(1-u)))
		}
	case e.State == "scream":
		t := min(1, age/config.SpiritScreamWindup)
		// A held breath draws wisps inward around its shoulders. Nothing
		// is printed at the exact edge of the fear radius.
		for i := range 7 {
			a := float64(i)*2.399 + tick*.017
			soulWisp(func(f float32) point3 {
				d := .34 + f*(.65+t*1.03)
				q := rl.Vector3Add(worldPosition(e.Position, .85+t*.33+f*.42), rl.Vector3Scale(radial(a+float64(f)*.48), d))
				return q
			}, .10, .70, 0x82e0d6)
		}
	}
}

// A continuous curling wake. The root follows the caster or projectile,
// and the far end of each strand tapers to zero opacity.
func soulWisp(at func(float32) point3, width, opacity float32, c uint32) {
	a := at(0)
	for j := 1; j <= 10; j++ {
		f := float32(j) / 10
		next := at(f)
		b := rl.Vector3Add(a, v3(0, width*(1.1-f), 0))
		d := rl.Vector3Add(next, v3(0, width*(1-f), 0))
		tint := rl.Fade(rgb(c), opacity*(1.1-f))
		surfaceQuad(a, b, d, next, tint)
		surfaceQuad(next, d, b, a, tint)
		a = next
	}
}

func drawSpiritOrb(o p.ProjectileState) {
	pos := worldPosition(o.Position, o.Height)
	dir := o.Velocity.Normalize()
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	for i := range 4 {
		soulWisp(func(f float32) point3 {
			t := float32(i)*math.Pi/2 + o.Life*11 - 6*f
			r := .147*(1-f) + .045
			return modelPoint(pos, yaw, r*animSin(t), r*animSin(t+math.Pi/2)-.026, -1.34*f)
		}, .103, .76, 0x6effeb)
	}
	rl.DrawSphereEx(pos, .147, 8, 12, rgb(0xe4fffb))
	rl.DrawSphereEx(pos, .244, 7, 10, rl.Fade(rgb(0x52eadf), .31))
}

// Poses share a neutral stance. Server recovery phases start at the last
// pose of the cast and settle before another action can begin.
type spiritPose struct {
	rise, lean, tilt, spread, raise, reach, glow, pitch, trail float32
}

func spiritMotionAt(e p.EnemyState, tick float64) spiritPose {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	pose := spiritPose{lean: .09, tilt: -.16, spread: .71, raise: -.65, reach: .34, glow: .21, pitch: .57}
	var target spiritPose
	var amount float32
	switch e.State {
	case "scream", "scream_end":
		target = spiritPose{rise: .18, lean: -.18, tilt: -.49, spread: .66, raise: .70, reach: .32, glow: .60, pitch: -1.34}
		amount = animStep(age / config.SpiritScreamWindup)
	case "cast_orb", "cast_orb_end":
		target = spiritPose{lean: .09, tilt: -.06, spread: .225, raise: -.18, reach: .84, glow: .29, pitch: .33}
		amount = animStep(age / config.SpiritOrbWindup)
	case "touch", "touch_end":
		target = spiritPose{lean: .49, tilt: -.16, spread: .24, raise: -.165, reach: .98, glow: .32, pitch: .32}
		amount = animStep(age / config.SpiritTouchWindup)
	case "veil", "veil_end":
		target = spiritPose{rise: -.157, lean: .62, tilt: -.23, spread: .84, raise: .021, reach: -.825, glow: .82, pitch: .23, trail: 1}
		amount = animStep(age / 5)
	case "stunned":
		pose.lean += .32
		pose.tilt += .48
		pose.rise -= .143
		return pose
	default:
		return pose
	}
	switch e.State {
	case "scream_end", "cast_orb_end", "touch_end":
		amount = 1 - animStep(age/config.SpiritRecovery)
	case "veil_end":
		amount = 1 - animStep(age/config.SpiritVeilRecovery)
	}
	mix := func(a, b float32) float32 { return a + (b-a)*amount }
	pose.rise = mix(pose.rise, target.rise)
	pose.lean = mix(pose.lean, target.lean)
	pose.tilt = mix(pose.tilt, target.tilt)
	pose.spread = mix(pose.spread, target.spread)
	pose.raise = mix(pose.raise, target.raise)
	pose.reach = mix(pose.reach, target.reach)
	pose.glow = mix(pose.glow, target.glow)
	pose.pitch = mix(pose.pitch, target.pitch)
	pose.trail = target.trail * amount
	if e.State == "scream" && amount < 1 {
		pose.spread += .32 * animSin(math.Pi*amount)
	}
	if e.State == "cast_orb" && amount < 1 {
		pose.tilt += .23 * animSin(math.Pi*amount)
	}
	return pose
}

func drawSpirit(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	age := max(0, float32(tick-float64(e.PhaseTick)))
	if e.Dead && age >= config.SpiritColdTicks {
		delete(g.poses, e.ID)
		return
	}
	facing := g.swarmFacing(e, tick)
	motion := spiritMotionAt(e, tick)
	var release, fade float32
	if e.Dead {
		delete(g.poses, e.ID)
		progress := age / config.SpiritColdTicks
		release = animStep(progress * 1.4)
		fade = animStep((progress - .07) / .64)
		motion.rise += .83 * release
		motion.tilt -= .66 * release
		motion.raise += 1.07 * release
		motion.spread += .27 * release
		motion.glow += 1.68 * release
		drawSpiritDissipation(e, progress)
		if fade >= 1 {
			return
		}
	}
	rise, lean, tilt, glow := motion.rise, motion.lean, motion.tilt, motion.glow
	spread, raise, reach := motion.spread, motion.raise, motion.reach
	u := animStep(age / float32(max(e.ImpactTick, e.PhaseTick+1)-e.PhaseTick))
	t := undeadIdlePhase(tick*.1 + float64(e.ID))
	veil := e.State == "veil"
	root := jointAt(worldPosition(e.Position, 1.42+rise+.089*animSin(t)+hordeLift(e, tick)), facing.yaw, 0)
	rig := rigFor(g, s, &g.spirit, carveSpirit, root)
	defer rig.finish()
	if veil {
		rig.opacity = 78
	} else if e.Dead {
		rig.opacity = uint8(255 * (1 - fade))
	}
	body := jointAt(v3(0, 0, .43*lean), 0, lean)
	hood := jointAt(jointPoint(body, 0, .013, .043), .12*animSin(t*.69), tilt)
	if s != nil && !veil && !e.Dead {
		s.contact(worldPosition(e.Position, 0), .32, .48, facing.yaw, 79)
	}
	// Long, asynchronous panels pivot from the inside of the mantle.
	for i := range 13 {
		a := float32(i) * 2 * math.Pi / 13
		f := animSin(t*.77 + 2*a)
		base := jointPoint(body, .197*animSin(a), -.25, .154*animSin(a+math.Pi/2))
		length := .82 + .19*animSin(3*a+.4) + .075*f
		if e.Dead {
			// The hem unravels first. Each fold follows a different spiral.
			angle := a + 1.59*release
			base.X += .91 * release * animSin(angle)
			base.Z += .91 * release * animSin(angle+math.Pi/2)
			base.Y += (.14 + .41*f) * release
			length *= 1 - .83*release
		}
		local := jointAt(base, a+.18*f, -.16+.12*f)
		local.M4 += .12*animSin(t+a) - .132*animSin(a)
		local.M6 += .215 + lean*.57 + .15*f

		local.M6 += .73 * motion.trail
		local.M5 *= 1 - .37*motion.trail
		rig.draw(veilFold+i%2, rl.MatrixMultiply(rl.MatrixScale(1, length, 1), local), glow+.04)
	}
	rig.draw(shroud, body, glow)
	rig.draw(cowl, hood, glow)
	rig.draw(spiritMask, hood, .08)
	for _, k := range []float32{-1, 1} {
		shoulder := jointPoint(body, .295*k, .016, 0)
		goal := v3(k*spread, raise+.093*k*animSin(t), reach+.42*lean+.09*k*animSin(.67*t))
		elbow, wrist := bentLimb(shoulder, goal, v3(k, -.6, -.62), .44, .535)
		rig.limb(spiritSleeve, shoulder, elbow, glow)
		rig.limb(spiritArm, elbow, wrist, glow+.126)
		pitch := motion.pitch
		rig.draw(spiritFingers, jointAt(wrist, -.37*k, pitch), glow+.14)
		for i := range 2 {
			m := jointAt(elbow, k*float32(i), .29+.18*animSin(t+k)+lean)
			rig.draw(veilFray, rl.MatrixMultiply(rl.MatrixScale(.69, .46-.19*float32(i), .7), m), glow)
		}
	}
	if rig.shadow {
		return
	}
	rig.opacity = uint8(255 * (1 - fade))
	rig.draw(spiritEyes, hood, 1.08)
	if e.State == "cast_orb" {
		q := jointPoint(root, 0, raise, reach+.153)
		rl.DrawSphereEx(q, .05+.123*u, 7, 9, rgb(0xbffffa))
		rl.DrawSphereEx(q, .09+.186*u, 7, 9, rl.Fade(rgb(0x5cd6ef), .23))
	}
	if e.State == "scream" {
		q := jointPoint(rl.MatrixMultiply(hood, root), 0, .153, .245)
		rl.DrawCylinderEx(q, v3(q.X, q.Y+.05+.104*u, q.Z), .048, .025, 7, rgb(0x72ffff))
	}
	for i := range 7 {
		soulWisp(func(f float32) point3 {
			a := t*.95 + float32(i)*2.4 - f*2.7
			radius := .217 + .34*f + .09*animSin(t+a)
			drop := .093*float32(i) + .51*f
			drift := .22 + .43*f
			drift += .81 * f * motion.trail
			drop *= 1 - .32*motion.trail
			return jointPoint(root, radius*animSin(a), -drop+.18*animSin(a*2), radius*animSin(a+math.Pi/2)-drift)
		}, .121, .34*(1-fade), 0x62cdd7)
	}
}

// Detached wisps outlive the silhouette, fading with the cold front.
func drawSpiritDissipation(e p.EnemyState, progress float32) {
	base := worldPosition(e.Position, 0)
	for i := range 21 {
		seed := float32(i)*2.4 + float32(e.ID)
		u := max(0, min(1, progress*1.25-float32(i%6)*.05))
		if u <= 0 || u >= 1 {
			continue
		}
		at := func(f float32) point3 {
			v := max(0, u-f*.29)
			a := seed + 3.2*v
			r := .16 + v*(.83+.73*animSin(seed*3))
			y := .53 + .22*float32(i%6) + v*(1.9+.74*animSin(seed))
			return rl.Vector3Add(base, v3(r*animSin(a), y, r*animSin(a+math.Pi/2)))
		}
		strength := animSin(math.Pi * u)
		soulWisp(at, .164*strength, .67*strength, 0x67e6ff)
		rl.DrawSphereEx(at(0), .044*strength, 4, 6, rl.Fade(rgb(0xc3ffff), strength))
	}
}
