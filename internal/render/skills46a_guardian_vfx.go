package render

import (
	"image/color"
	"math"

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
func g46Shield(b g46Frame, centerX, y, z, size, alpha float32) {
	// Pitched kite face: alternating steel facets across a proud central boss,
	// bevels in warm brass and two rivets instead of an abstract blue disk.
	points := [6][2]float32{{0, .65}, {.44, .44}, {.43, -.04}, {.26, -.38}, {0, -.63}, {-.42, -.08}}
	left := b.at(centerX-.44*size, y+.44*size, z)
	pole := b.at(centerX, y+.10*size, z+.18*size)
	prev := left
	for i, v := range points {
		next := b.at(centerX+v[0]*size, y+v[1]*size, z)
		col := uint32(0x527883)
		if i%2 == 0 {
			col = 0x304b59
		}
		g46Face(prev, next, pole, g46Color(col, alpha))
		g46Rod(prev, next, .027*size, .027*size, g46Color(0xe5b568, alpha))
		prev = next
	}
	g46Face(prev, left, pole, g46Color(0x628691, alpha))
	g46Rod(prev, left, .027*size, .027*size, g46Color(0xe5b568, alpha))
	rl.DrawSphereEx(pole, .085*size, 4, 6, g46Color(0xffe6aa, alpha))
	for _, side := range []float32{-1, 1} {
		rl.DrawSphereEx(b.at(centerX+side*.31*size, y+.28*size, z+.065*size), .035*size, 3, 5, g46Color(0xffdb9f, alpha))
	}
}
func g46Sparks(at p.Vec2, y, age, scale float32, seed uint64) {
	if age < 0 || age > .43 {
		return
	}
	q := age / .43
	for i := 0; i < 8; i++ {
		a := float32(i)*2.39996 + float32(seed%37)*.31
		dir := p.Vec2{X: kingCos(a), Y: kingSin(a)}
		r := (.36 + float32((i*3)%7)*.12) * scale * q
		h := y + scale*((.65+.08*float32(i%3))*q-1.10*q*q)
		tip := worldPosition(at.Add(dir.Mul(r)), max(float32(.045), h))
		tail := worldPosition(at.Add(dir.Mul(max(float32(0), r-.17*(1-q)))), max(float32(.04), h-.05+q*.07))
		g46Rod(tail, tip, .024*(1-q), .004, g46Color(0xffc460, 1-q))
	}
}
func g46SwordSweep(b g46Frame, age, width, y float32) {
	if age < 0 || age > .32 {
		return
	}
	t := min(float32(1), age/.23)
	fade := g46Fade(max(0, age-.16) / .16)
	for i := 0; i < 9; i++ {
		u := max(float32(0), t-.36) + min(t, float32(.36))*float32(i)/9
		v := max(float32(0), t-.36) + min(t, float32(.36))*float32(i+1)/9
		path := func(k, r float32) point3 {
			angle := -1.24 + 2.55*k
			return b.at(kingSin(angle)*r, y+.38*k, kingCos(angle)*r)
		}
		alpha := fade * float32(i+1) / 10
		g46Quad(path(u, width*.73), path(u, width), path(v, width), path(v, width*.73), g46Color(0x80afa9, alpha*.52))
		g46Rod(path(u, width), path(v, width), .014, .017, g46Color(0xffe2ac, alpha))
	}
}
func g46Chain(from, to p.Vec2, age float32) {
	if age < 0 || age > .63 {
		return
	}
	b := g46Basis(from, to.Sub(from))
	length := to.Distance(from)
	if length < .1 {
		return
	}
	// Throw, pull taut, recover. Alternate edge-on/square links to show twist.
	extent := length * animStep(age/.14) * g46Fade(max(0, age-.40)/.23)
	n := min(17, max(2, int(extent/.34)))
	fade := g46Fade(max(0, age-.43) / .2)
	for i := 0; i < n; i++ {
		t := (float32(i) + .5) / float32(n)
		z := t * extent
		h := 1.04 - .33*animSin(t*math.Pi)*(1-.68*animStep(age/.18))
		w, up := float32(.095), float32(.032)
		if i%2 != 0 {
			w, up = .027, .097
		}
		dz := extent / float32(n) * .53
		q := [4]point3{b.at(0, h, z-dz), b.at(w, h+up, z), b.at(0, h, z+dz), b.at(-w, h-up, z)}
		for j := 0; j < 4; j++ {
			col := uint32(0x607d8b)
			if j < 2 {
				col = 0xd6bc85
			}
			g46Rod(q[j], q[(j+1)%4], .027, .023, g46Color(col, fade))
		}
	}
	tip := b.at(0, 1.05, extent+.18)
	for _, side := range []float32{-1, 1} {
		g46Face(tip, b.at(side*.20, .98, extent-.22), b.at(0, 1.01, extent-.08), g46Color(0xf5c780, fade))
	}
}
func g46Crest(c p.Vec2, d p.Vec2, t float32, back bool) {
	if t < 0 || t > .46 {
		return
	}
	rise := animStep(t/.095) * g46Fade(max(0, t-.11)/.35)
	b := g46Basis(c, d)
	glow := uint32(0xe3aa52)
	if back {
		glow = 0x77c8ca
	}
	// Tilted asymmetric slabs hinge up along the fissure; a beveled cut face
	// and a short molten seam read from the overhead camera.
	for j := 0; j < 3; j++ {
		side := float32(1)
		if j%2 == 0 {
			side = -1
		}
		off := float32(j-1) * .52
		w := .38 + .09*float32(j%2)
		a := b.at(off-w*.6, .035, -.44)
		bb := b.at(off+w*.6, .035, -.50)
		c1 := b.at(off+w, .08+.58*rise, .25)
		c2 := b.at(off-w*.6+side*.1, .08+.79*rise, .39)
		g46Quad(a, bb, c1, c2, g46Color(0x64716e, rise))
		feet := b.at(off, .032, .52)
		g46Face(c1, c2, feet, g46Color(0x41494b, rise))
		g46Face(bb, c1, feet, g46Color(0x4d5656, rise))
		g46Rod(c1, c2, .028, .012, g46Color(glow, rise))
		if j != 1 {
			g46Sparks(c.Add(b.right.Mul(off)), .2, t, .46, uint64(j+1))
		}
	}
}
func g46Standard(a p.Area, age, now float32) {
	b := g46Basis(a.Center, a.Direction)
	life := min(float32(1), max(float32(0), (a.Until-now)/.25))
	rise := animStep(age / .19)
	if a.StrongFinal {
		for i := 0; i < 9; i++ {
			angle := float32(i) * 2.40
			v := p.Vec2{X: kingSin(angle), Y: kingCos(angle)}
			q := min(float32(1), age/.58)
			b2 := g46Basis(a.Center.Add(v.Mul(q*(.7+float32(i%3)*.52))), v)
			h := .4 + 1.6*animSin(q*math.Pi)
			g46Face(b2.at(-.10, h, 0), b2.at(.12, h+.18, .05), b2.at(.02, h+.36, .21), g46Color(0xe4b773, life))
		}
		g46Sparks(a.Center, 1.45, age, 1.4, a.CastTick)
		return
	}
	base := b.at(0, .05, 0)
	height := 2.05 * rise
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
		return b.at(.025+t*.94, height-.09-hem*(.77-notch)-.075*t, wave)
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
		ang := age*.58 + float32(i)*2*math.Pi/float32(a.VolleyCount)
		d := p.Vec2{X: kingSin(ang), Y: kingCos(ang)}
		pos := a.Center.Add(d.Mul(1.0))
		g46Shield(g46Basis(pos, d), 0, .76+.065*animSin(age*3+float32(i)), 0, .51*rise, life)
	}
}
func guardian46aVisual(r *Renderer, s p.Snapshot, a p.Area) {
	now := frameTime(s)
	age := max(float32(0), now-float32(a.CastTick)/p.TickRate)
	b := g46Basis(a.Center, a.Direction)
	switch a.Skill {
	case p.ShieldBash:
		fade := g46Fade(max(0, age-.14) / .39)
		z := .41 + 1.02*animStep(age/.115)
		g46Shield(b, 0, 1.1, z, .91*fade, fade)
		for _, q := range a.Path {
			g46Sparks(q, 1.0, age, 1, a.CastTick)
		}
	case p.IronStep:
		if len(a.Path) == 0 {
			return
		}
		end := a.Path[0]
		length := a.Center.Distance(end)
		for i := 0; i < 3; i++ {
			x := float32(i-1) * .23
			fade := g46Fade(age / .36)
			u := animStep(age / .13)
			g46Rod(b.at(x, .28+.13*float32(i), max(0, length*u-length*.72*fade)), b.at(x, .24+.13*float32(i), length*u), .023*fade, .009, g46Color(0xc0e1cf, .76*fade))
		}
		g46SwordSweep(g46Basis(end, a.Direction), age, 1.36, .63)
		if a.StrongFinal {
			g46SwordSweep(g46Basis(end, a.Direction.Mul(-1)), age-.2, 1.73, .72)
		}
		for _, q := range a.Path[1:] {
			g46Sparks(q, .84, age, .75, a.CastTick)
		}
	case p.Riposte:
		if a.StrongFinal {
			g46SwordSweep(b, age, 2.1, 1)
			for _, q := range a.Path {
				g46Sparks(q, 1.07, age, 1.05, a.CastTick)
			}
			return
		}
		glow := .72 + .1*animSin(age*9)
		g46Shield(b, -.28, 1.2, .52, .62, glow)
		start, tip := b.at(.31, .77, .32), b.at(-.10, 1.84, .77)
		g46Rod(start, tip, .065, .001, g46Color(0xeaf0da, glow))
		g46Rod(b.at(.12, .91, .39), b.at(.45, .99, .43), .034, .032, g46Color(0xf2bc68, glow))
	case p.ChainGrasp:
		for i := 0; i+1 < len(a.Path); i += 2 {
			from, tip := a.Path[i], a.Path[i+1]
			g46Chain(a.Center, tip, age)
			g46Sparks(from, .95, age-4.0/p.TickRate, .76, a.CastTick)
		}
	case p.Earthsplitter:
		for j, c := range a.Path {
			g46Crest(c, a.Direction, age-float32(4+5*j)/p.TickRate, false)
			if a.StrongFinal {
				g46Crest(c, a.Direction.Mul(-1), age-float32(4+5*(len(a.Path)*2-1-j))/p.TickRate, true)
			}
		}
	case p.LastBastion:
		g46Standard(a, age, now)
	}
}
