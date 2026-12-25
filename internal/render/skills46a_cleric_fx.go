package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

var c46Ivory = color.RGBA{255, 242, 193, 255}
var c46Amber = color.RGBA{249, 164, 50, 255}
var c46Bronze = color.RGBA{137, 79, 43, 255}
var c46Jade = color.RGBA{103, 223, 174, 255}
var c46Indigo = color.RGBA{111, 123, 238, 255}

func c46A(c color.RGBA, opacity float32) color.RGBA {
	c.A = uint8(255 * min(float32(1), max(float32(0), opacity)))
	return c
}
func c46Tri(a, b, c point3, t color.RGBA) {
	rl.DrawTriangle3D(a, b, c, t)
	rl.DrawTriangle3D(a, c, b, t)
}
func c46Rod(a, b point3, r, s float32, c color.RGBA) {
	if a != b && r+s > .00001 && c.A > 0 {
		rl.DrawCylinderEx(a, b, r, s, 6, c)
	}
}
func c46Mix(a, b point3, t float32) point3 {
	return v3(a.X+(b.X-a.X)*t, a.Y+(b.Y-a.Y)*t, a.Z+(b.Z-a.Z)*t)
}
func c46Spark(q p.Vec2, h, r, t float32, clr color.RGBA) {
	for i := 0; i < 5; i++ {
		u := float32(i) * 2.39996
		dir := p.Vec2{X: kingCos(u), Y: kingSin(u)}
		o := q.Add(dir.Mul(r * t))
		q2 := o.Add(dir.Mul(r * .24))
		y := h + (0.22+float32(i%3)*.10)*kingSin(t*math.Pi)
		c46Rod(worldPosition(o, y), worldPosition(q2, y+.06), .035*(1-t), .004, clr)
	}
}
func c46Visual(_ *Renderer, s p.Snapshot, a p.Area) {
	age := max(float32(0), frameTime(s)-float32(a.CastTick)/p.TickRate)
	life := max(float32(.05), a.Until-float32(a.CastTick)/p.TickRate)
	fade := min(float32(1), max(float32(0), (life-age)*5))
	if fade <= 0 {
		return
	}
	dir := a.Direction.Normalize()
	if dir == (p.Vec2{}) {
		dir.Y = 1
	}
	side := dir.Perp()
	at := func(pos p.Vec2, fwd, lateral, h float32) point3 {
		return worldPosition(pos.Add(dir.Mul(fwd)).Add(side.Mul(lateral)), h)
	}
	switch a.Skill {
	case p.SunNeedle:
		if len(a.Path) == 0 {
			return
		}
		u := min(1, age/.1)
		end := a.Center.Add(a.Path[0].Sub(a.Center).Mul(u))
		from := at(a.Center, .38, -.16, 1.14)
		to := worldPosition(end, 1.05)
		w := fade * (1 - min(float32(1), age/life)*.88)
		c46Rod(from, to, .105*w, .024*w, c46A(c46Amber, .33*fade))
		c46Rod(from, to, .045*w, .014*w, c46A(c46Ivory, fade))
		// Pencil-thin streak with two twisting filaments folding into the shaft.
		for _, sign := range []float32{-1, 1} {
			last := from
			for j := 1; j <= 6; j++ {
				k := float32(j) / 6
				q := c46Mix(from, to, k)
				osc := sign * .17 * kingSin(k*math.Pi) * w
				q.X += side.X * osc
				q.Z += side.Y * osc
				q.Y += osc * .7 * kingCos(k*4+age*10)
				c46Rod(last, q, .02*w, .013*w, c46A(c46Amber, .79*fade))
				last = q
			}
		}
		for _, hit := range a.Path[1:] {
			c46Spark(hit, .98, .85, min(float32(.99), age/life), c46A(c46Ivory, fade))
		}
	case p.CenserSweep:
		// Swinging brass thurible: dark structural bowl, perforated gold roof,
		// three fine chains and a spiral of blue incense behind the swing.
		angle := age*7 - 1.6
		cen := a.Center.Add(dir.Mul(kingCos(angle) * .95)).Add(side.Mul(kingSin(angle) * .95))
		base := float32(.78) + .10*kingSin(angle*1.6)
		top := at(a.Center, .25, -.2, 1.58)
		for i := 0; i < 3; i++ {
			ang := float32(i)*2.0944 + angle
			edge := cen.Add(p.Vec2{X: kingCos(ang) * .2, Y: kingSin(ang) * .2})
			c46Rod(top, worldPosition(edge, base+.14), .018, .018, c46A(c46Ivory, fade))
		}
		c46Rod(worldPosition(cen, base-.17), worldPosition(cen, base+.06), .09, .24, c46A(c46Bronze, fade))
		c46Rod(worldPosition(cen, base+.05), worldPosition(cen, base+.12), .25, .25, c46A(c46Amber, fade))
		c46Rod(worldPosition(cen, base+.12), worldPosition(cen, base+.26), .23, .07, c46A(c46Bronze, fade))
		for j := 0; j < 13; j++ {
			k := float32(j) / 13
			u := angle - k*1.8
			q := a.Center.Add(dir.Mul(kingCos(u) * (.95 + .16*k))).Add(side.Mul(kingSin(u) * (.95 + .16*k)))
			rl.DrawSphereEx(worldPosition(q, base+.2+.65*k+.06*kingSin(k*12+age*8)), .07+.10*k, 4, 5, c46A(c46Indigo, (1-k)*.38*fade))
		}
		for _, q := range a.Path {
			c46Spark(q, 1, .65, min(float32(.97), age/life), c46A(c46Amber, fade))
		}
	case p.PilgrimOil:
		// Broken amber ampoule, small irregular translucent puddles rather than
		// a radial decal; the first quarter second traces the actual throw.
		if age < .19 && len(a.Path) > 0 {
			t := age / .19
			q := a.Path[0].Add(a.Center.Sub(a.Path[0]).Mul(t))
			rl.DrawSphereEx(worldPosition(q, 1.12*(1-t)+.9*kingSin(t*math.Pi)), .13, 5, 6, c46Amber)
		}
		k := min(float32(1), .18+age*3.4)
		for i := 0; i < 20; i++ {
			u := float32(i) * 2.39996
			rad := float32(math.Sqrt(float64(float32(i)/20))) * a.Radius * .83 * k
			offset := p.Vec2{X: kingCos(u) * rad, Y: kingSin(u) * rad}
			q := a.Center.Add(offset)
			r := (.36 + .14*kingSin(float32(i)*3.2)) * k
			ell := func(j int) point3 {
				jv := float32(j) * 2 * math.Pi / 7
				return at(q, kingCos(jv)*r*(1.12+.1*kingSin(float32(i))), kingSin(jv)*r*.83, .043+.002*float32(i%3))
			}
			for j := 0; j < 7; j++ {
				c46Tri(worldPosition(q, .047), ell(j), ell(j+1), c46A(c46Bronze, .63*fade))
			}
			if i%2 == 0 {
				y := float32(.076) + .013*kingSin(age*4+u)
				c46Rod(at(q, -r*.32, 0, y), at(q, r*.32, r*.12, y), .016, .005, c46A(c46Jade, (.56+.2*kingSin(age*2+u))*fade))
			}
		}
		for i := 0; i < 5; i++ {
			u := float32(i) * 1.6
			q := a.Center.Add(p.Vec2{X: kingCos(u) * .33, Y: kingSin(u) * .33})
			c46Tri(at(q, -.10, .04, .06), at(q, .13, .06, .10), at(q, .01, -.05, .19), c46A(c46Amber, .85*fade))
		}
	case p.JudgmentBell:
		height := .26 + max(float32(0), 1-age/.53)*1.55
		if age > .53 {
			height += .09 * float32(math.Abs(float64(kingSin((age-.53)*11))))
		}
		wobble := float32(0)
		if age > .53 {
			wobble = kingSin((age-.53)*24) * .16 * fade
		}
		// Each profile segment has a different finish. Slight sixfold fluting
		// gives the bell a readable scalloped silhouette instead of a cylinder.
		levels := [...]struct{ h, r float32 }{{0, .64}, {.09, .68}, {.19, .55}, {.42, .42}, {.74, .35}, {.83, .24}}
		for li := 1; li < len(levels); li++ {
			low, hi := levels[li-1], levels[li]
			vertex := func(h, r float32, j int) point3 {
				u := float32(j) * 2 * math.Pi / 12
				return at(a.Center, .10*wobble+h*wobble+kingCos(u)*r, kingSin(u)*r, height+h)
			}
			for j := 0; j < 12; j++ {
				v1, v2, v3, v4 := vertex(low.h, low.r, j), vertex(low.h, low.r, j+1), vertex(hi.h, hi.r, j+1), vertex(hi.h, hi.r, j)
				c := c46Bronze
				if li == 1 || li == 4 || j%4 == 0 {
					c = c46Amber
				}
				c46Tri(v1, v2, v3, c46A(c, .95*fade))
				c46Tri(v1, v3, v4, c46A(c, .95*fade))
			}
		}
		c46Rod(at(a.Center, 0, 0, height-.09), at(a.Center, 0, 0, height+.43), .12, .04, c46A(c46Ivory, fade))
		for _, t0 := range []float32{.53, 1.2} {
			if t0 > 1 && !a.StrongFinal {
				continue
			}
			u := (age - t0) / .38
			if u < 0 || u >= 1 {
				continue
			}
			for j := 0; j < 10; j++ {
				ang := float32(j) * 2.39996
				q := a.Center.Add(p.Vec2{X: kingCos(ang), Y: kingSin(ang)}.Mul((.3 + u*.85) * a.Radius))
				y := .09 + .28*kingSin(u*math.Pi)
				c46Rod(worldPosition(q, y), worldPosition(q.Add(dir.Mul(.12)), y+.16), .066*(1-u), .018, c46A(c46Amber, 1-u))
			}
		}
	case p.VotiveThread:
		if len(a.Path) == 0 {
			return
		}
		q := a.Path[0]
		c46Rod(worldPosition(q, .04), worldPosition(q, .15), .19, .18, c46A(c46Bronze, fade))
		c46Rod(worldPosition(q, .12), worldPosition(q, .57), .107, .10, c46A(c46Ivory, fade))
		c46Rod(worldPosition(q, .57), worldPosition(q, .84+.04*kingSin(age*16)), .086, .002, c46A(c46Amber, fade))
		left, right := worldPosition(a.Center, 1.04), worldPosition(q, .72)
		prev := left
		beat := float32(math.Mod(float64(age), .7)) / .7
		for i := 1; i <= 16; i++ {
			k := float32(i) / 16
			v := c46Mix(left, right, k)
			v.Y -= .22 * kingSin(k*math.Pi)
			v.Y += .04 * kingSin(k*10-age*7) * kingSin(k*math.Pi)
			c46Rod(prev, v, .021, .021, c46A(c46Ivory, .93*fade))
			if abs32(k-beat) < .12 {
				c46Rod(prev, v, .057, .041, c46A(c46Jade, .86*fade))
			}
			prev = v
		}
		if a.VolleyCount > 0 && beat < .45 {
			for _, q := range a.Path[1:] {
				c46Spark(q, .8, .55, beat/.45, c46A(c46Jade, fade))
			}
		}
	case p.SeraphDescent:
		// Folded primary feathers open one wing at a time; each has a gilded
		// spine, shaded underside and pale cutting edge, never a flat damage disk.
		t := min(float32(1), age/.32)
		for j, sign := range []float32{-1, 1} {
			strike := float32(j+1) * .4
			angle := float32(0)
			if age >= strike {
				angle = kingSin(min(float32(1), (age-strike)/.30) * math.Pi)
			}
			wingFade := min(float32(1), max(float32(0), (1.6-age)*2)) * fade
			for i := 0; i < 7; i++ {
				k := float32(i) / 6
				root := at(a.Center, -.18-(1-k)*.4, sign*(.1+k*.63), 1.85+.35*k-angle*.55)
				bend := at(a.Center, -.3-.6*k, sign*(.45+(a.Radius*.64)*k*t), 2.02+.65*k-angle*.94)
				tip := at(a.Center, -.88-1.08*k, sign*(.95+(a.Radius-.95)*k*t), 1.25+.64*k-angle*1.14)
				width := .12 + .10*k
				front := bend
				front.X += dir.X * width
				front.Z += dir.Y * width
				back := bend
				back.X -= dir.X * width
				back.Z -= dir.Y * width
				c46Tri(root, front, tip, c46A(c46Ivory, wingFade))
				c46Tri(root, tip, back, c46A(c46Amber, wingFade))
				c46Rod(root, bend, .029, .015, c46A(c46Bronze, wingFade))
			}
		}
		u := min(float32(1), max(float32(0), (age-.80)/.40))
		hp := .16 + 3*(1-u)
		c46Rod(at(a.Center, 0, 0, hp+1.9), at(a.Center, 0, 0, hp+.45), .043, .044, c46A(c46Amber, fade))
		c46Rod(at(a.Center, 0, 0, hp+.52), at(a.Center, 0, 0, hp), .13, .002, c46A(c46Ivory, fade))
		if age >= 1.2 {
			q := min(float32(1), (age-1.2)/.64)
			c46Spark(a.Center, .16, 2.1, q, c46A(c46Ivory, 1-q))
			for _, hit := range a.Path {
				c46Spark(hit, .73, .60, q, c46A(c46Amber, 1-q))
			}
		}
	}
}
