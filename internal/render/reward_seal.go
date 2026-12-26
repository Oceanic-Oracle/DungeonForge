package render

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// A warped Voronoi diagram cuts the wax. Each pixel belongs to exactly
// one piece. The gap to its second closest site drives the molten seam.
const sealSize = 320 // two samples per screen pixel

var sealSites = [...]rl.Vector2{
	{X: -44, Y: -41}, {X: -18, Y: -57}, {X: 12, Y: -42}, {X: 50, Y: -31},
	{X: -57, Y: -8}, {X: -18, Y: -11}, {X: 6, Y: 13}, {X: 49, Y: 4},
	{X: -45, Y: 29}, {X: -23, Y: 52}, {X: 15, Y: 56}, {X: 48, Y: 43},
}

type sealPixel struct {
	wax         color.RGBA
	heat, start float32
}

type sealArt struct {
	face, pieces rl.Texture2D
	wax          []sealPixel
	frame        []color.RGBA
	age          float32
}

var seal sealArt

func (s *sealArt) close() {
	if s.face.ID != 0 {
		rl.UnloadTexture(s.face)
	}
	if s.pieces.ID != 0 {
		rl.UnloadTexture(s.pieces)
	}
	*s = sealArt{}
}

// Embossed black wax. Work in card pixels, with the origin at the rune.
func waxAt(x, y float64) color.RGBA {
	r := math.Hypot(x, y)
	if r > 77 {
		return rl.Blank
	}
	a := math.Atan2(y, x)
	lip := 71 + 2.4*math.Sin(5*a) + 1.6*math.Cos(9*a) + 1.2*math.Sin(13*a) - r
	if lip < 0 {
		return rl.Blank
	}
	light := -math.Sin(a + .45)
	v := 26.0 + light*4
	switch {
	case lip < 1.6:
		v = 9
	case lip < 4:
		v = 42 + light*25
	case r > 60:
		v = 33 + light*6
	case r > 58:
		v = 41 - light*20
	case r > 54:
		v = 10
	default:
		// Inset diamond, central stroke and the two pairs of barbs.
		ax, ay := math.Abs(x), math.Abs(y)
		d := min(math.Abs(ax+ay-32)*.707-2, max(ax-2.5, ay-42), max(ax-20, math.Abs(ay-4-.9*ax)*.74-2))
		if d < 0 {
			v = 10
		} else if d < 1.6 {
			v = 48
		}
	}
	// Very fine grain keeps the surface matte even under the flare.
	v += 2 * math.Sin(x*103+y*17) * math.Cos(y*49-x*72)
	return color.RGBA{R: uint8(v), G: uint8(v), B: uint8(v + 6), A: 255}
}

func waxFracture(x, y float64) (int, float32, float32) {
	// Distort both axes at several scales so cracks kink and taper
	// without changing shape from one frame to the next.
	u := x + 5*math.Sin(y*.17+x*.07) + 1.6*math.Sin(y*.59-x*.35) + .6*math.Cos(y*1.8+x*.7)
	v := y + 4*math.Cos(x*.21-y*.08) + 1.4*math.Cos(x*.72+y*.22) + .5*math.Sin(x*2.2-y*.7)
	best, next, idx := 1e6, 1e6, 0
	for i, site := range sealSites {
		dx, dy := u-float64(site.X), v-float64(site.Y)
		d := dx*dx + dy*dy
		if d < best {
			next, best, idx = best, d, i
		} else if d < next {
			next = d
		}
	}
	gap := (math.Sqrt(next) - math.Sqrt(best)) * (.85 + .22*math.Sin(x*.13+y*.22))
	heat := .82*math.Exp(-gap*gap*.44) + .46*math.Exp(-gap*.18)
	// Impact at the upper-left rim, followed by a second front from below.
	start := min(.18+math.Hypot(x+56, y+42)*.0076, .65+math.Hypot(x-34, y-63)*.0053)
	return idx, float32(heat), float32(start)
}

func (px sealPixel) lit(power float32) color.RGBA {
	c := px.wax
	h := px.heat * power
	c.R = uint8(min(255, float32(c.R)+h*310))
	c.G = uint8(min(255, float32(c.G)+h*h*171))
	c.B = uint8(min(255, float32(c.B)+h*h*h*65))
	return c
}

func (s *sealArt) prepare() {
	if s.face.ID != 0 {
		return
	}
	s.age = -1
	s.wax = make([]sealPixel, sealSize*sealSize)
	s.frame = make([]color.RGBA, len(s.wax))
	// The atlas contains only the pixels of the individual shards.
	atlas := make([]byte, 4*len(sealSites)*len(s.wax))
	for i := range s.wax {
		col, row := i%sealSize, i/sealSize
		x, y := (float64(col)+.5-sealSize/2)*.5, (float64(row)+.5-sealSize/2)*.5
		wax := waxAt(x, y)
		if wax.A == 0 {
			continue
		}
		id, heat, start := waxFracture(x, y)
		px := sealPixel{wax, heat, start}
		s.wax[i] = px
		c := px.lit(1.3)
		k := 4 * ((id/4*sealSize+row)*sealSize*4 + id%4*sealSize + col)
		atlas[k], atlas[k+1], atlas[k+2], atlas[k+3] = c.R, c.G, c.B, 255
	}
	s.pieces = rl.LoadTextureFromImage(rl.NewImage(atlas, sealSize*4, sealSize*3, 1, rl.UncompressedR8g8b8a8))
	img := rl.GenImageColor(sealSize, sealSize, rl.Blank)
	s.face = rl.LoadTextureFromImage(img)
	rl.UnloadImage(img)
	rl.SetTextureFilter(s.face, rl.FilterBilinear)
	rl.SetTextureFilter(s.pieces, rl.FilterBilinear)
}

func darkSeal(center rl.Vector2, t float32) {
	seal.prepare()
	// Simultaneous legendary cards share one update per UI frame.
	if t != seal.age {
		seal.age = t
		charge := max(0, (t-.91)/.25)
		for i, px := range seal.wax {
			if px.wax.A == 0 {
				continue
			}
			u := max(0, min(1, (t-px.start)*11))
			power := u * (.87 + .65*charge*charge + 1.6*(1-u))
			seal.frame[i] = px.lit(power)
		}
		rl.UpdateTexture(seal.face, seal.frame)
	}
	rl.DrawCircleV(rl.NewVector2(center.X, center.Y+5), 74, rgb(0x070709))
	rl.DrawTextureEx(seal.face, rl.NewVector2(center.X-80, center.Y-80), 0, .5, white)
}

// The first quarter-second is still on the dark card. Show light through
// the widening gaps, then let the actual reward appear between the pieces.
func sealBurst(center rl.Vector2, u float32) {
	seal.prepare()
	flash := max(0, 1-u*2.85)
	if flash > 0 {
		// Feather the hot core into the card. A few uneven shafts of
		// light slip between moving pieces while the center is exposed.
		glow := func(radius float32, tint uint32, strength float32) {
			rl.DrawCircleGradient(int32(center.X), int32(center.Y), radius, rl.Fade(rgb(tint), strength), rl.Fade(rgb(tint), 0))
		}
		glow(103+u*120, 0xff7921, flash)
		for i := range 19 {
			a := float64(i)*2.39996 + .08*math.Sin(float64(i*4))
			spread := .018 + .016*float64(i%5)
			length := float64(44+i*39%67) + float64(u)*88
			rl.DrawTriangle(center, sealPoint(center, a+spread, length), sealPoint(center, a-spread, length), rl.Fade(rgb(0xffcb60), .19*flash))
		}
		glow(87, 0xffb335, flash)
		glow(80*flash, 0xfff5aa, min(1, flash*2))
		glow(44*flash, 0xfffdec, min(1, flash*3))
	}
	for i, site := range sealSites {
		// Different mass, spin and initial delay. Pivot around this
		// piece's site so the engraving travels with the broken wax.
		p := max(0, u-float32(i%3)*.016)
		dist := float32(math.Hypot(float64(site.X), float64(site.Y)))
		speed := float32(194 + (i*47)%110)
		travel := speed * p * (1 - .38*p)
		x := center.X + site.X*(1+travel/dist)
		y := center.Y + site.Y*(1+travel/dist) - 36*p + 135*p*p
		spin := p * float32((i*137)%540-270)
		size := 1 - .45*p
		w := size * (.35 + .65*float32(math.Abs(math.Cos(float64(p)*float64(3+i%6)))))
		src := rl.NewRectangle(float32(i%4*sealSize), float32(i/4*sealSize), sealSize, sealSize)
		dest := rl.NewRectangle(x, y, 160*w, 160*size)
		pivot := rl.NewVector2((80+site.X)*w, (80+site.Y)*size)
		alpha := 1 - revealEase((p-.20)/.25)
		if alpha > 0 {
			rl.DrawTexturePro(seal.pieces, src, dest, pivot, spin, rl.Fade(white, alpha))
		}
	}
	// Flecks of hot wax shoot through the gaps and cool as they fall.
	for i := range 58 {
		a := float64(i) * 2.39996
		p := max(0, u-.024*float32(i%7))
		if p == 0 {
			continue
		}
		s := float64(p)
		r := float64(i%13)*3 + s*float64(80+i*31%240)
		tip := sealPoint(center, a, r)
		tip.Y += float32(131*s*s - 52*s)
		tail := sealPoint(tip, a+math.Pi, float64(1-p)*float64(2+i%8))
		tail.Y -= p * 5
		alpha := (1 - p) * (1 - u)
		rl.DrawLineEx(tail, tip, 3, rl.Fade(rgb(0xff8024), .54*alpha))
		rl.DrawLineEx(tail, tip, 1, rl.Fade(rgb(0xffed94), alpha))
		rl.DrawCircleV(tip, 1.3, rl.Fade(white, alpha))
	}
}
