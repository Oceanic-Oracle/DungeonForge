package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func spiderBasis(e p.EnemyState, pose p.SpiderPose, voxel bool) rl.Matrix {
	f := e.Aim.Sub(e.Position).Normalize()
	if f.Length() < .01 {
		f.Y = 1
	}
	right := p.Vec2{X: f.Y, Y: -f.X}
	a := float64(pose.Grip) * math.Pi * .5
	sn, cs := float32(math.Sin(a)), float32(math.Cos(a))
	if right.Dot(pose.Normal) < 0 {
		sn = -sn
	}
	// Rotate around the thorax (rather than around a foot), leaving all planted
	// tarsi on the real inner plane (server path is .565 m off its surface).
	face := float32(.235)
	if voxel {
		face = .125
	}
	origin := e.Position.Sub(right.Mul(sn * (.565 - face)))
	return rl.Matrix{M0: right.X * cs, M1: -sn, M2: right.Y * cs, M4: right.X * sn, M5: cs, M6: right.Y * sn, M8: f.X, M10: f.Y,
		M12: origin.X, M13: .024 + pose.Lift + .49*(1-cs), M14: origin.Y, M15: 1}
}

type spiderLeg struct{ hip, knee, ankle, toe point3 }

func spiderLegAt(i int, side, body, load, air float32, e p.EnemyState, pose p.SpiderPose) spiderLeg {
	z := [4]float32{.29, .135, -.045, -.20}[i]
	sweep := [4]float32{.97, .45, -.39, -.95}[i]
	wide := [4]float32{.80, 1.10, 1.06, .84}[i]
	gait := float64(pose.Gait/.79) + float64(i%2)*.5
	if side < 0 {
		gait += .5
	}
	phase := float32(gait - math.Floor(gait))
	const stance = .60
	step := .79 * (stance*.5 - phase)
	lift := float32(0)
	if phase > stance {
		u := (phase - stance) / (1 - stance)
		step = .79 * stance * (animStep(u) - .5)
		lift = .17 * animSin(float32(math.Pi)*u)
	}
	f := e.Aim.Sub(e.Position).Normalize()
	vel := e.Velocity.Normalize()
	sx, sz := step*vel.Dot(p.Vec2{X: f.Y, Y: -f.X}), step*vel.Dot(f)
	if vel.Length() < .01 {
		lift = 0
	}
	toe := v3(side*(wide+.11*load-.21*air)+sx, .022+lift+.18*air, sweep*(1-.18*air)+sz)
	knee := v3(side*(wide*.71+.07*load), body+.30+.13*air-.10*load, (z+sweep)*.42+sz*.26)
	ankle := v3(toe.X*.94, toe.Y+.16+air*.10, toe.Z*.91)
	// On the upright surface grip the low masonry, not air above its cap.
	wallSpan := 1 - .23*pose.Grip
	toe.X *= wallSpan
	ankle.X *= wallSpan
	knee.X *= wallSpan
	return spiderLeg{v3(side*.24, body-.01, z), knee, ankle, toe}
}
func drawCaveSpider(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	pose := p.SpiderPose{}
	if e.Spider != nil {
		pose = *e.Spider
	}
	age := max(0, float32(tick-float64(e.PhaseTick)))
	load, air, rear := float32(0), float32(0), float32(0)
	switch e.State {
	case p.SpiderCrouch:
		load = animStep(age / 12)
	case p.SpiderLeap:
		air = animSin(min(1, age/config.SpiderLeapTicks) * math.Pi)
	case p.SpiderLand:
		load = .72 * (1 - animStep(age/12))
	case p.SpiderSpit:
		rear = animStep(age / 14)
	}
	root := spiderBasis(e, pose, s == nil)
	rig := rigFor(g, s, &g.spider, carveSpider, root)
	defer rig.finish()
	if e.Dead {
		load = .9
		air = 0
	}
	bob := animSin(pose.Gait*7.9) * .018
	body := .43 + bob - .145*load - .092*rear
	rearPitch := -.07 - .34*rear - .11*air
	abd := jointAt(v3(0, body+.06+rear*.22, -.37), 0, rearPitch)
	rig.draw(spAbdomen, abd, 0)
	head := jointAt(v3(0, body+.016, .16), 0, .05+.22*load-.11*air)
	rig.draw(spThorax, head, 0)
	if !rig.shadow && !e.Dead {
		rig.draw(spEyes, head, .32+.44*load+.28*rear)
	}
	for _, side := range []float32{-1, 1} {
		jaw := jointAt(v3(side*.118, -.048, .252), side*(.10+load*.42+air*.31), -.03-load*.32)
		rig.draw(spFang, rl.MatrixMultiply(jaw, head), 0)
		for i := range 4 {
			leg := spiderLegAt(i, side, body, load, air, e, pose)
			if e.Dead {
				leg.knee.Y *= .55
				leg.toe.X *= .64
			}
			rig.limb(spFemur, leg.hip, leg.knee, 0)
			rig.limb(spTibia, leg.knee, leg.ankle, 0)
			rig.limb(spTarsus, leg.ankle, leg.toe, 0)
		}
	}
	if rig.shadow {
		return
	}
	// Soft contact patch remains when dynamic shadows are disabled and during wall
	// traverse. The latter remains low enough to be struck from the floor.
	pos := worldPosition(e.Position, .035)
	rl.DrawCylinderEx(pos, rl.Vector3Add(pos, v3(0, .007, 0)), .52-.11*min(1, pose.Lift), .52-.11*min(1, pose.Lift), 14, rl.Fade(rgb(0x171421), .32))
	if e.Dead {
		return
	}
	if e.State == p.SpiderCrouch {
		// Discrete inward claw scratches mark the locked bite, not a full-room ring.
		for i := range 6 {
			a := float64(i)*math.Pi/3 + .21
			ray := p.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))}
			from := e.SwarmPoint.Add(ray.Mul(config.SpiderBiteReach + .07))
			to := e.SwarmPoint.Add(ray.Mul(config.SpiderBiteReach - .20))
			spiderStrand(from, to, .061, .022, 0xd78f66, .38+.53*load)
		}
	}
	if e.State == p.SpiderLand && age < 9 {
		u := age / 9
		skullBand(e.Position, .08, .42+.63*u, .042*(1-u), rl.Fade(rgb(0xc69b80), .60*(1-u)))
	}
	if e.State == p.SpiderSpit {
		q := jointPoint(rl.MatrixMultiply(head, root), 0, -.06, .38)
		size := .052 + .11*rear
		rl.DrawSphereEx(q, size, 5, 7, rl.Fade(rgb(0xd0ece8), .9))
	}
}
func spiderStrand(a, b p.Vec2, y, width float32, c uint32, alpha float32) {
	n := b.Sub(a).Normalize().Perp().Mul(width)
	if n == (p.Vec2{}) {
		return
	}
	surfaceQuad(worldPosition(a.Sub(n), y), worldPosition(a.Add(n), y), worldPosition(b.Add(n), y), worldPosition(b.Sub(n), y), rl.Fade(rgb(c), alpha))
}
func drawSilk(o p.ProjectileState, tick float64, d *dungeon.Dungeon) {
	if o.Kind == p.SilkWad {
		center := worldPosition(o.Position, o.Height)
		dir := o.Velocity.Normalize()
		rl.DrawSphereEx(center, .16, 5, 7, rgb(0xb9c9d1))
		rl.DrawSphereEx(rl.Vector3Add(center, v3(0, .065, 0)), .095, 4, 6, rgb(0xf8e8ce))
		for i := range 3 {
			last := center
			for j := 1; j <= 6; j++ {
				v := float32(j) / 6
				theta := tick*.34 + float64(i)*2.09 + float64(v)*6.0
				w := dir.Perp().Mul(.12 * float32(math.Cos(theta)) * (1 - v*.5))
				next := worldPosition(o.Position.Sub(dir.Mul(.72*v)).Add(w), o.Height+v*.08+.10*float32(math.Sin(theta)))
				rl.DrawCylinderEx(last, next, .026*(1-.73*v), .022*(1-.82*v), 4, rl.Fade(rgb(0xf0f0d7), .95-.54*v))
				last = next
			}
		}
		return
	}
	const arms = 11
	var ends [arms]p.Vec2
	room := d.FindRoom(o.Position)
	for i := range arms {
		a := float64(i)*2*math.Pi/arms + .13*math.Sin(float64(i*6+int(o.ID%13)))
		v := p.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))}
		ends[i] = v.Mul(d.GroundReach(room, o.Position, v, o.Radius))
	}
	fade := min(1, max(.08, o.Life*2))
	grow := min(1, .70+max(0, (config.SpiderWebSeconds-o.Life))*2.2)
	for i := range arms {
		a := ends[i].Mul(grow)
		b := ends[(i+1)%arms].Mul(grow)
		spiderStrand(o.Position, o.Position.Add(a), .068, .022, 0xe6e1d3, .84*fade)
		for _, u := range []float32{.29, .50, .73, .96} {
			left, right := o.Position.Add(a.Mul(u)), o.Position.Add(b.Mul(u))
			mid := o.Position.Add(a.Add(b).Mul(u * .455))
			spiderStrand(left, mid, .069, .015, 0xacc9d3, .88*fade)
			spiderStrand(mid, right, .069, .015, 0xbfd1d7, .88*fade)
		}
	}
}
