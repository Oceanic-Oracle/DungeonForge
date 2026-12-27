package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Directional forged-metal and stone silhouettes. All animation phases are
// sampled from the authoritative cast tick; a reconnect doesn't replay a cast.
// Geometry is deliberately bounded (not a particle emitter) at every quality.
type g46Frame struct{ origin, forward, right p.Vec2 }

func g46Basis(o, d p.Vec2) g46Frame {
	d = d.Normalize()
	if d == (p.Vec2{}) {
		d.Y = 1
	}
	return g46Frame{o, d, d.Perp()}
}
func (b g46Frame) at(x, h, z float32) point3 {
	return worldPosition(b.origin.Add(b.right.Mul(x)).Add(b.forward.Mul(z)), h)
}
func g46Color(hex uint32, alpha float32) color.RGBA {
	c := rgb(hex)
	c.A = uint8(255 * max(0, min(1, alpha)))
	return c
}
func g46Face(a, b, c point3, tint color.RGBA) {
	rl.DrawTriangle3D(a, b, c, tint)
	rl.DrawTriangle3D(a, c, b, tint)
}
func g46Quad(a, b, c, d point3, col color.RGBA) { g46Face(a, b, c, col); g46Face(a, c, d, col) }
func g46Rod(a, b point3, wide, end float32, col color.RGBA) {
	if rl.Vector3DistanceSqr(a, b) > .00001 {
		rl.DrawCylinderEx(a, b, wide, end, 5, col)
	}
}
func g46Fade(t float32) float32 { return 1 - animStep(t) }

// Raised kite shield with a folded steel face and a gilded winged boss.
func g46Shield(b g46Frame, centerX, y, z, size, alpha float32) {
	if size < .01 || alpha < .01 {
		return
	}
	q := func(x, h, d float32) point3 { return b.at(centerX+x*size, y+h*size, z+d*size) }
	mid := q(0, .08, .19)
	for _, sign := range []float32{-1, 1} {
		pts := []point3{q(0, .72, 0), q(.54*sign, .47, 0), q(.47*sign, -.15, 0), q(.29*sign, -.47, 0), q(0, -.72, 0)}
		trim := [...]uint32{0xffe6a3, 0xba793e, 0x895439, 0xedbe72}
		for i := 1; i < len(pts); i++ {
			a, d := pts[i-1], pts[i]
			inA, inD := rvMix(a, mid, .115), rvMix(d, mid, .115)
			back := worldPosition(b.forward.Mul(-.092*size), 0)
			g46Quad(a, d, rvAdd(d, back), rvAdd(a, back), g46Color(0x482d29, alpha))
			g46Face(rvAdd(a, back), rvAdd(d, back), rvAdd(mid, back), g46Color(0x293543, alpha))
			g46Quad(a, d, inD, inA, g46Color(trim[i-1], alpha))
			g46Face(inA, inD, mid, g46Color([...]uint32{0x517293, 0x214260, 0x122843, 0x293d54}[i-1], alpha))
			g46Rod(inA, inD, .011*size, .011*size, g46Color(0xffda85, alpha))
			g46Rod(a, d, .018*size, .018*size, g46Color(0xe5ac65, alpha))
			if i < 4 {
				rl.DrawSphereEx(rvMix(d, inD, .5), .026*size, 4, 6, g46Color(0xffefbf, alpha))
			}
		}
		for i := range 3 {
			h := .34 - .115*float32(i)
			g46Face(q(0, h-.23, .20), q(sign*(.48-.062*float32(i)), h, .09), q(.13*sign, h-.06, .195), g46Color(0xffde8a, alpha))
		}
	}
	g46Rod(q(0, .72, 0), mid, .024*size, .065*size, g46Color(0xffe6a2, alpha))
	g46Rod(mid, q(0, -.72, 0), .065*size, .008*size, g46Color(0xffbd63, alpha))
	g46Rod(mid, q(0, .08, .255), .148*size, .105*size, g46Color(0xa0662e, alpha))
	g46Rod(q(0, .08, .255), q(0, .08, .279), .105*size, .076*size, g46Color(0xffdf8d, alpha))
	rl.DrawSphereEx(q(0, .08, .279), .068*size, 5, 8, g46Color(0xb4ffff, alpha))
}

func g46Chain(fx *skillLightBatch, grip point3, to p.Vec2, age float32) {
	from := p.Vec2{X: grip.X, Y: grip.Z}
	b := g46Basis(from, to.Sub(from))
	extent := to.Distance(from) * animStep(age/.135) * g46Fade((age-.39)/.23)
	if extent < .1 {
		return
	}
	fade := g46Fade((age - .42) / .21)
	n := max(2, int(extent/.46))
	link := extent / float32(n)
	for i := range n {
		t := (float32(i) + .5) / float32(n)
		h := grip.Y + (1.04-grip.Y)*t - .25*animSin(math.Pi*t)*(1-animStep(age/.25))
		w, up := float32(.14), float32(-.035)
		if i%2 == 0 {
			w, up = -.035, .144
		}
		at := func(j int) point3 {
			ang := float32(j) * math.Pi / 4
			return b.at(w*kingSin(ang), h+up*kingSin(ang), t*extent+.66*link*kingCos(ang))
		}
		for j := range 8 {
			tint := uint32(0xd86727)
			if j < 4 {
				tint = 0xffba57
			}
			g46Rod(at(j), at(j+1), .029, .029, g46Color(tint, fade))
		}
		fx.glow(b.at(0, h, t*extent), .48, 0xff5418, .45*fade)
	}
	tip := b.at(0, 1.05, extent+.25)
	for _, sign := range []float32{-1, 1} {
		edge := b.at(sign*.38, 1.13, extent-.32)
		g46Face(tip, edge, b.at(0, 1.28, extent-.18), g46Color(0xffd776, fade))
		fx.beam(tip, edge, .15, 0xff6818, fade)
		fx.strip(lightSpark, edge, b.at(sign*.7, .57, extent-.62), .19, .015, 0xff8234, fade)
	}
	fx.glow(tip, .85, 0xff620b, fade)
}

func g46Crest(fx *skillLightBatch, c, d p.Vec2, t float32, back bool) {
	if t < -.11 || t > .46 {
		return
	}
	b := g46Basis(c, d)
	col := uint32(0xff6014)
	if back {
		col = 0x40bfff
	}
	fade := g46Fade((t - .18) / .28)
	fx.floor(lightBloom, c, 1.6, 0, col, fade*.9)
	for j := range 7 {
		angle := float32(j) * 2.39996
		stem := b.at(0, .071, 0)
		for k := range 3 {
			r := .45 * float32(k+1)
			theta := angle + .18*kingSin(3*float32(k)+angle)
			next := b.at(kingSin(theta)*r, .072, kingCos(theta)*r)
			fx.strip(lightRay, stem, next, .16, .08, col, fade)
			stem = next
		}
	}
	if t < 0 {
		return
	}
	rise := animStep(t/.09) * fade
	for j := range 5 {
		side := float32(j - 2)
		x := side * .43
		h := rise * (1.9 - .5*abs32(side) + .19*animSin(float32(17*j)))
		offset := .28 * animSin(float32(17*j))
		tip := b.at(x*1.28, h+.04, (.39+offset)*rise)
		cut := b.at(x-.14, h*.69, .09+offset)
		a, z, g := b.at(x-.28, .04, -.31+offset), b.at(x+.29, .04, -.22+offset), b.at(x, .04, .48+offset)
		g46Face(a, z, cut, rgb(0x382a31))
		g46Face(z, tip, cut, rgb(0x64454a))
		g46Face(a, g, tip, rgb(0x211c28))
		g46Face(a, cut, tip, rgb(0x43333a))
		edge := b.at(x+.14, h*.43, .46+offset)
		g46Face(z, edge, g, rgb(0x1e1c26))
		g46Face(z, tip, edge, rgb(0x42343b))
		g46Face(edge, tip, g, rgb(0x302129))
		fx.strip(lightArc, g, edge, .15, .11, col, fade)
		fx.strip(lightArc, edge, tip, .11, .06, col, fade)
		fx.strip(lightRay, a, cut, .19, .09, col, fade)
		fx.beam(cut, tip, .11, col, fade)
		fx.glow(edge, .42, col, .77*fade)
	}
	fx.burst(b.at(0, .34, .15), t, 1.52, col, 18)
}

func g46Standard(fx *skillLightBatch, a p.Area, age, now float32) {
	b := g46Basis(a.Center, a.Direction)
	life := min(float32(1), max(float32(0), (a.Until-now)/.25))
	rise := animStep(age / .19)
	if len(a.Path) > 0 {
		rise = 1
		t := animStep(age / .4)
		fx.floor(lightRipple, a.Center, a.Radius*t*1.13, 0, 0xffc456, 1-t)
		fx.burst(worldPosition(a.Path[0], 1.2), age, 1.1, 0xffad43, 12)
	}
	skillRing46(a.Center, a.Radius, .055, .05, g46Color(0xffbd63, .62*life))
	if a.StrongFinal {
		for i := 0; i < 9; i++ {
			angle := float32(i) * 2.40
			v := p.Vec2{X: kingSin(angle), Y: kingCos(angle)}
			q := min(float32(1), age/.58)
			b2 := g46Basis(a.Center.Add(v.Mul(q*(.7+float32(i%3)*.52))), v)
			h := .4 + 1.6*animSin(q*math.Pi)
			g46Face(b2.at(-.10, h, 0), b2.at(.12, h+.18, .05), b2.at(.02, h+.36, .21), g46Color(0xe4b773, life))
		}
		fx.burst(worldPosition(a.Center, 1.35), age, 2.4, 0xffad43, 30)
		return
	}
	base := b.at(0, .05, 0)
	height := 2.46 * rise
	fx.floor(lightSeal, a.Center, a.Radius, now*.085, 0xff9a27, .88*life)
	fx.star(b.at(0, height+.44, 0), .91, 0xffc248, life)
	fx.strip(lightSpark, base, b.at(0, height+.42, 0), 1.2, .22, 0xff7822, life*.46)
	g46Rod(base, b.at(0, height+.28, 0), .052, .035, g46Color(0xa98249, life))
	g46Rod(b.at(0, height+.12, 0), b.at(0, height+.45, 0), .11, .001, g46Color(0xffe2a8, life))
	// Woven cloth from the fixed pole to a split swallowtail, with a bright
	// diagonal border following the folds rather than a static square.
	sections := 7
	pt := func(i int, hem float32) point3 {
		t := float32(i) / float32(sections)
		wave := animSin(t*8-age*4.8) * .10 * t
		notch := float32(0)
		if i == sections-1 {
			notch = .28
		}
		return b.at(.025+t*1.28, height-.09-hem*(.77-notch)-.075*t, wave)
	}
	for i := 0; i < sections; i++ {
		col := uint32(0x9b3440)
		if i%3 == 0 {
			col = 0xb44b45
		}
		g46Quad(pt(i, 0), pt(i+1, 0), pt(i+1, 1), pt(i, 1), g46Color(col, life))
		g46Rod(pt(i, .82), pt(i+1, .82), .019, .016, g46Color(0xf0c678, life))
	}
	for i := 0; i < a.VolleyCount && i < 4; i++ {
		ang := now*.58 + float32(i)*2*math.Pi/float32(a.VolleyCount)
		d := p.Vec2{X: kingSin(ang), Y: kingCos(ang)}
		pos := a.Center.Add(d.Mul(1.45))
		g46Shield(g46Basis(pos, d), 0, .76+.065*animSin(age*3+float32(i)), 0, .78*rise, life)
		fx.glow(worldPosition(pos, .88), .79, 0x4599ff, .6*life)
	}
}

// A ribbon from the actual sword sweep, followed by a return cut through
// the same lane. The echo stays in the original lane if the hero turns away.
func drawIronCut46(r *Renderer, b g46Frame, a p.Area, age float32) {
	fx := &r.skillLight
	ticks := age * p.TickRate
	echo := ticks - config.IronEchoTicks
	for pass := range 2 {
		time := ticks
		color := uint32(0x4ab7ff)
		if pass == 1 {
			time = echo
			color = 0x93f6ff
		}
		if time <= 0 || time > 12 {
			continue
		}
		head := min(float32(ironTravelTicks), time)
		tail := max(float32(0), time-7)
		section := func(t float32) (point3, point3) {
			u := ironTravel(t)
			if pass == 1 {
				u = 1 - u
			}
			k := ironCutKey(t)
			hand := b.at(-k.weapon.X, k.weapon.Y, u*a.Radius+k.weapon.Z)
			tip := b.at(-k.weapon.X-k.axis.X*1.14, k.weapon.Y+k.axis.Y*1.14, u*a.Radius+k.weapon.Z+k.axis.Z*1.14)
			if pass == 1 {
				hand = b.at(.29, .88, u*a.Radius)
				tip = b.at(.98-.34*kingSin(t*.63), .34+.87*u, u*a.Radius)
			} else if time <= ironTravelTicks {
				if socket, ok := r.effects.sockets46(a); ok {
					tip = rvMix(tip, socket.tip, swingEase(1-(head-t)/1.4))
				}
			}
			return hand, tip
		}
		l, out := section(tail)
		for i := 1; i <= 26; i++ {
			u := float32(i) / 26
			h, tip := section(tail + u*(head-tail))
			fade := u * (1 - swingEase((time-5)/7))
			fx.quad(lightRay, l, h, tip, out, color, .73*fade)
			fx.strip(lightRay, out, tip, .23, .23, color, fade)
			fx.strip(lightRay, out, tip, .037, .037, 0xf5ffff, fade)
			l, out = h, tip
		}
		if time < ironTravelTicks {
			fx.star(out, .62, color, .87)
		}
	}
	for _, q := range a.Path[1:] {
		fraction := min(float32(1), a.Center.Distance(q)/max(float32(.1), a.Radius))
		fx.burst(worldPosition(q, .88), age-.10*fraction, 1.23, 0xffb44a, 12)
	}
	if a.StrongFinal {
		fx.burst(b.at(0, .76, a.Radius), age-.20, 1.74, 0xffac41, 18)
	}
	if echo >= 0 {
		fx.burst(b.at(0, .83, a.Radius*.5), echo/p.TickRate, 1.14, 0x82eaff, 12)
	}
}

func guardian46aVisual(r *Renderer, s p.Snapshot, a p.Area) {
	now := frameTime(s)
	age := max(float32(0), now-float32(a.CastTick)/p.TickRate)
	b := g46Basis(a.Center, a.Direction)
	fx := &r.skillLight
	const ice = 0x40bfff
	const brass = 0xff9525
	switch a.Skill {
	case p.ShieldBash:
		// The shield is carried by the striking hand, never projected onto the victim.
		if joints, ok := r.effects.sockets46(a); ok {
			arm := joints.palm
			tilt := -.34 - .49*(1-joints.weight)
			normal := b.forward.Mul(kingCos(tilt)).Sub(b.right.Mul(kingSin(tilt)))
			center := p.Vec2{X: arm.X, Y: arm.Z}.Add(normal.Mul(.085))
			guard := g46Basis(center, normal)
			size := .88 * swingEase(joints.weight/.84)
			g46Shield(guard, 0, arm.Y, 0, size, min(1, joints.weight*2.7))
			boss := guard.at(0, arm.Y+.08*size, .32*size)
			fx.glow(boss, .52, 0xffc356, g46Fade(age/.27))
		}
		// A short, forward pressure front instead of a travelling second shield.
		u := min(float32(1), age/.31)
		if u < 1 {
			col := uint32(0xffba57)
			if a.StrongFinal {
				col = 0xff6722
			}
			reach := a.Radius
			if len(a.Path) > 0 {
				reach = min(reach, a.Center.Distance(a.Path[0])+.32)
			}
			distance := min(.85, reach) + (reach-min(.85, reach))*(1-(1-u)*(1-u))
			edge := func(i int, h float32) point3 {
				theta := float32(i-10) * .087
				return b.at(kingSin(theta)*distance, h+.20*kingCos(theta*1.6), kingCos(theta)*distance)
			}
			for i := range 20 {
				fade := (1 - u*u) * kingSin(math.Pi*(float32(i)+.5)/20)
				l, r := edge(i, .96), edge(i+1, .96)
				fx.quad(lightRay, edge(i, .23), edge(i+1, .23), r, l, col, .57*fade)
				fx.strip(lightRay, l, r, .16, .16, col, fade)
				fx.strip(lightRay, edge(i, .84), edge(i+1, .84), .044, .044, 0xffefd0, fade)
			}
		}
		for i, q := range a.Path {
			col := uint32(brass)
			if a.StrongFinal {
				col = 0xff6633
			}
			fx.burst(worldPosition(q, 1.1), age-.038, 1.45, col, 19)
			if i == 0 && age < .19 {
				fx.star(worldPosition(q, 1.1), 1.52, col, g46Fade(age/.19))
			}
		}
	case p.IronStep:
		if len(a.Path) == 0 {
			return
		}
		drawIronCut46(r, b, a, age)
	case p.Riposte:
		if a.StrongFinal {
			col := uint32(brass)
			if a.VolleyCount == 0 {
				col = ice
			}
			t := age / .42
			for _, sign := range []float32{-1, 1} {
				fx.strip(lightSpark, b.at(sign*.8, .15, .25), b.at(-sign*.75, 1.85, 3.8), .07, .43, col, 1-t)
			}
			for _, q := range a.Path {
				fx.burst(worldPosition(q, 1), age, 1.77, col, 22)
			}
			return
		}
		col := uint32(brass)
		if age*p.TickRate < config.PerfectParryTicks {
			col = ice
		}
		// A curved guard shows exactly which side is protected.
		for i := range 18 {
			pos := func(i int, h float32) point3 {
				u := float32(i-9) * .14
				return b.at(1.25*kingSin(u), h, 1.25*kingCos(u))
			}
			x, y := pos(i, .08), pos(i+1, .08)
			tx, ty := pos(i, 1.3), pos(i+1, 1.3)
			fx.quad(lightRay, x, tx, ty, y, col, .31)
			fx.strip(lightRay, tx, ty, .085, .085, col, 1)
		}
		for _, sign := range []float32{-1, 1} {
			tip := b.at(sign*.68, 1.99, .96)
			fx.beam(b.at(-sign*.53, .55, .88), tip, .19, col, .94)
			fx.star(tip, .5, col, .85)
		}
		fx.star(b.at(0, 1.19, .99), .86, col, .92)
	case p.ChainGrasp:
		for i := 0; i+1 < len(a.Path); i += 2 {
			from, tip := a.Path[i], a.Path[i+1]
			origin := worldPosition(a.Center, 1.04)
			if joints, ok := r.effects.sockets46(a); ok {
				origin = joints.palm
			}
			g46Chain(fx, origin, tip, age)
			fx.burst(worldPosition(from, .96), age-4.0/p.TickRate, 1.15, brass, 13)
			if a.StrongFinal {
				fx.burst(worldPosition(tip, .9), age-.3, 1.3, 0xff5322, 14)
			}
		}
	case p.Earthsplitter:
		for j, c := range a.Path {
			g46Crest(fx, c, a.Direction, age-float32(config.EruptionDelay(j))/p.TickRate, false)
			if a.StrongFinal {
				g46Crest(fx, c, a.Direction.Mul(-1), age-float32(config.EruptionDelay(len(a.Path)*2-1-j))/p.TickRate, true)
			}
		}
	case p.LastBastion:
		g46Standard(fx, a, age, now)
	}
}
