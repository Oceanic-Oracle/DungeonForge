package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

var c46Ivory = color.RGBA{255, 242, 193, 255}
var c46Amber = color.RGBA{249, 164, 50, 255}
var c46Bronze = color.RGBA{137, 79, 43, 255}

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
func c46Visual(renderer *Renderer, s p.Snapshot, a p.Area) {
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
	fx := &renderer.skillLight
	hand, attached := renderer.effects.sockets46(a)
	switch a.Skill {
	case p.SunNeedle:
		if len(a.Path) == 0 {
			return
		}
		start := at(a.Center, .24, -.08, 1.19)
		if attached {
			start = hand.tip
		}
		dst := worldPosition(a.Path[0], 1.09)
		power := g46Fade((age - .11) / .34)
		fx.star(start, 1.04, 0xffcb49, power)
		fx.beam(start, dst, .29, 0xffac20, power)
		// Opposing spirals wrap around the central lance.
		for j := range 2 {
			pos := func(k float32) point3 {
				ang := k*math.Pi*3 + float32(j)*math.Pi - age*11
				radius := (.15 + .93*age) * kingSin(k*math.Pi)
				return rvAdd(rvMix(start, dst, k), rvAdd(worldPosition(side.Mul(kingSin(ang)*radius), 0), v3(0, kingCos(ang)*radius, 0)))
			}
			for i := range 22 {
				fx.strip(lightRay, pos(float32(i)/22), pos(float32(i+1)/22), .056, .056, 0xffd25c, power)
			}
		}
		for i, hit := range a.Path[1:] {
			fx.burst(worldPosition(hit, 1.07), age, 1.03+.29*float32(i), 0xffbd3d, 13+4*i)
		}
	case p.CenserSweep:
		angle := age*6.9 - 1.6
		// Smoke follows the actual orbit rather than circling the caster in place.
		censer := func(t float32) point3 {
			theta := angle - t*2.9
			radius := a.Radius * (.62 - .11*t)
			return at(a.Center, kingCos(theta)*radius, kingSin(theta)*radius, .88+.19*kingSin(theta*1.6)+.76*t)
		}
		cen := censer(0)
		grip := at(a.Center, .22, -.13, 1.64)
		if attached {
			grip = hand.palm
		}
		for j := range 3 {
			q := float32(j)*2.0944 + angle
			c46Rod(grip, rvAdd(cen, v3(kingCos(q)*.21, .17, kingSin(q)*.21)), .023, .018, c46A(c46Ivory, fade))
		}
		part := func(h float32) point3 { return rvAdd(cen, v3(0, h, 0)) }
		c46Rod(part(-.25), part(.06), .124, .29, c46A(c46Bronze, fade))
		c46Rod(part(.06), part(.14), .29, .29, c46A(c46Ivory, fade))
		c46Rod(part(.14), part(.33), .27, .064, c46A(c46Amber, fade))
		fx.star(part(.12), .96, 0xffb028, fade)
		for i := range 26 {
			t := float32(i) / 26
			root := censer(t)
			fx.glow(root, .49+.41*t, 0x854dff, .39*(1-t)*fade)
			fx.strip(lightRay, root, censer(t+1.0/26), .11+.17*t, .12+.17*t, 0xffbd4a, fade*(1-t))
			fx.star(rvAdd(root, v3(.23*rvSin(float32(i)*17), .25*rvCos(t*37), 0)), .19, 0xffb738, fade*(1-t))
		}
		fx.floor(lightRipple, a.Center, a.Radius*1.13*animStep(age/.36), age, 0x9964ff, fade)
		for _, q := range a.Path {
			fx.star(worldPosition(q, .92), .69, 0xffbf51, fade)
		}
	case p.PilgrimOil:
		if age < .19 && len(a.Path) > 0 {
			t := age / .19
			start := worldPosition(a.Path[0], 1.12)
			if attached {
				start = hand.palm
			}
			q := rvMix(start, worldPosition(a.Center, .08), t)
			q.Y += .9 * kingSin(t*math.Pi)
			fx.star(q, .55, 0xffba24, fade)
		}
		k := animStep(.18 + age*3.4)
		if a.VolleyCount > 0 {
			k = 1
			t := animStep(age / .54)
			fx.floor(lightRipple, a.Center, a.Radius*t*1.12, age, 0xffc246, 1-t)
		}
		// One irregular pool with an iridescent moving edge.
		rim := func(i int, scale float32) point3 {
			u := float32(i) * math.Pi / 32
			rad := a.Radius * k * scale * (.93 + .055*kingSin(u*7+age) + .033*kingSin(13*u+age*2))
			return at(a.Center, kingCos(u)*rad, kingSin(u)*rad, .051)
		}
		for i := range 64 {
			v, w := rim(i, 1), rim(i+1, 1)
			c46Tri(worldPosition(a.Center, .051), v, w, rvPaint(0x282033, .74*fade))
			col := uint32(0xff9d13)
			if kingSin(float32(i)*.35-age*2) > .15 {
				col = 0x5fffa3
			}
			fx.strip(lightRay, v, w, .086, .086, col, .81*fade)
			if i%2 == 0 {
				fx.glow(rim(i, .79), .61, col, .33*fade)
			}
		}
		fx.floor(lightSeal, a.Center, a.Radius*k*.57, -age*.24, 0xffca53, .93*fade)
		for i := range 20 {
			u := float32(i) * 2.39996
			rad := float32(math.Sqrt(float64(float32(i)/20))) * a.Radius * .83 * k
			offset := p.Vec2{X: kingCos(u) * rad, Y: kingSin(u) * rad}
			q := a.Center.Add(offset)
			fx.star(worldPosition(q, .12+.2*kingSin(age*3+u)), .21, 0xffde6f, fade*(.53+.47*kingCos(age*4+u)))
			if a.VolleyCount > 0 && age < .76 {
				t := (age - .14*rad/a.Radius) / .62
				if t > 0 && t < 1 {
					power := kingSin(math.Pi * t)
					renderer.flames.add(flame{root: worldPosition(q, .08), wind: worldPosition(offset.Mul(.18), 0), width: .78, height: (.92 + .25*kingSin(u*3)) * power, seed: u, alpha: fade * power, palette: sacredFire})
				}
			}
		}
	case p.JudgmentBell:
		impact := age - 16.0/p.TickRate
		drop := animStep(age / (16.0 / p.TickRate))
		height := .18 + 2.42*(1-drop*drop)
		swing := .16 * kingSin(impact*19) * g46Fade(impact/.77)
		if impact < 0 {
			swing = 0
		}
		fx.floor(lightSeal, a.Center, a.Radius, age*.6, 0xff9836, .97*fade)
		fx.floor(lightRipple, a.Center, config.BellCoreRadius*1.13, -age, 0xfffcd3, fade)
		// Flared bronze casting with dark inset panels, a crown and a hot lip.
		vertex := func(h, rad, u float32) point3 {
			return at(a.Center, kingCos(u)*rad+swing*(1-h), kingSin(u)*rad, height+h)
		}
		levels := [...]struct{ h, r float32 }{{0, .79}, {.1, .78}, {.21, .65}, {.32, .56}, {.91, .43}, {1.08, .41}, {1.22, .23}, {1.27, .18}}
		for j := range 20 {
			u, v := float32(j)*math.Pi/10, float32(j+1)*math.Pi/10
			for i := 1; i < len(levels); i++ {
				lo, hi := levels[i-1], levels[i]
				tint := []uint32{0x5e2a16, 0x96471c, 0xce7d25, 0x713421, 0x421f23, 0xffba57, 0xa45621, 0xffc15a}[i]
				if i == 4 && j%5 == 0 {
					tint = 0xb97838
				}
				g46Quad(vertex(lo.h, lo.r, u), vertex(lo.h, lo.r, v), vertex(hi.h, hi.r, v), vertex(hi.h, hi.r, u), rvPaint(tint, fade))
			}
			fx.strip(lightRay, vertex(.065, .8, u), vertex(.065, .8, v), .15, .15, 0xff9a22, fade)
			fx.strip(lightRay, vertex(.96, .44, u), vertex(.96, .44, v), .072, .072, 0xffcf46, fade)
			if j%2 == 0 {
				fx.star(vertex(.56, .54, u), .27, 0xffbd36, fade)
			}
		}
		fx.glow(vertex(.02, 0, 0), 1.4, 0xff922c, .78*fade)
		fx.star(vertex(1.34, 0, 0), .78, 0xffd64b, fade)
		fx.strip(lightSpark, vertex(1.29, 0, 0), vertex(3.43, 0, 0), .61, .14, 0xffad33, .83*fade)
		for beat := range 2 {
			if beat == 1 && !a.StrongFinal {
				break
			}
			t := impact - float32(beat)*20/p.TickRate
			if t < 0 || t > .45 {
				continue
			}
			fx.floor(lightRipple, a.Center, a.Radius*1.2*animStep(t/.4), t, 0xffdf89, 1-t/.45)
			fx.burst(worldPosition(a.Center, .34), t, 2.38, 0xffb636, 24)
		}
	case p.VotiveThread:
		if len(a.Path) == 0 {
			return
		}
		q := a.Path[0]
		c46Rod(worldPosition(q, .04), worldPosition(q, .21), .26, .24, c46A(c46Bronze, fade))
		c46Rod(worldPosition(q, .18), worldPosition(q, .89), .15, .135, c46A(c46Ivory, fade))
		wick := worldPosition(q, 1.08+.06*kingSin(age*16))
		fx.star(wick, .8, 0xffdf77, fade)
		fx.floor(lightSeal, q, .89, age*.37, 0x5affa6, fade)
		left := worldPosition(a.Center, 1.02)
		if attached {
			left = rvMix(left, hand.palm, hand.weight)
		}
		beat := float32(math.Mod(float64(age), .7)) / .7
		taut := a.Center.Distance(q) >= config.TautThreadLength
		tint := uint32(0x33ffb8)
		sag := float32(.37)
		if taut {
			tint = 0xff952d
			sag = .04
		}
		for j := range 3 {
			strand := func(t float32) point3 {
				ang := float32(j)*2.0944 + t*math.Pi*4 - age*6
				rad := .143 * kingSin(t*math.Pi)
				return rvAdd(rvMix(left, wick, t), worldPosition(side.Mul(rad*kingCos(ang)), rad*kingSin(ang)-sag*kingSin(t*math.Pi)))
			}
			for i := range 32 {
				start, end := strand(float32(i)/32), strand(float32(i+1)/32)
				fx.strip(lightRay, start, end, .074, .074, tint, fade*.9)
			}
			if j == 0 {
				fx.star(strand(beat), .66, 0xfffdac, fade)
				fx.star(strand(1-beat), .56, 0x75ffd5, fade)
			}
		}
		if a.VolleyCount > 0 {
			for _, q := range a.Path[1:] {
				fx.burst(worldPosition(q, .86), beat*.7, 1.12, tint, 9)
			}
		}
	case p.SeraphDescent:
		drawSeraph46(fx, a, dir, age, fade)
	}
}
