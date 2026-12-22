package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// Static illustration in local coordinates, anchored to the right-hand half.
// Keep all geometry available before either renderer has loaded its assets.
func backdrop(w, h int32) {
	rl.ClearBackground(rgb(0x10151c))
	s := min(float32(h)/640, float32(w)/1010)
	cx, cy := float32(w)*.743, float32(h)*.51
	at := func(x, y float32) rl.Vector2 { return rl.Vector2{X: cx + x*s, Y: cy + y*s} }
	glow := func(x, y, r float32, c int, a float32) {
		v := at(x, y)
		rl.DrawCircleGradient(int32(v.X), int32(v.Y), s*r, rl.Fade(rgb(uint32(c)), a), rl.Fade(rgb(uint32(c)), 0))
	}
	line := func(x, y, u, v, t float32, c int) { rl.DrawLineEx(at(x, y), at(u, v), s*t, rgb(uint32(c))) }
	// Convex facets, with winding chosen for raylib.
	facet := func(c int, xy ...float32) {
		a, b := at(xy[0], xy[1]), at(xy[2], xy[3])
		for i := 4; i < len(xy); i += 2 {
			d := at(xy[i], xy[i+1])
			if (b.X-a.X)*(d.Y-a.Y) > (b.Y-a.Y)*(d.X-a.X) {
				rl.DrawTriangle(a, d, b, rgb(uint32(c)))
			} else {
				rl.DrawTriangle(a, b, d, rgb(uint32(c)))
			}
			b = d
		}
	}
	glow(0, -40, 470, 0x405066, .7)
	for side := float32(-1); side <= 1; side += 2 {
		for j := 0; j < 9; j++ {
			y := float32(j*52) - 108
			line(side*205, y, side*205, y+49, 78, 0x272d37)
			line(side*165, y, side*165, y+49, 4, 0x795442)
		}
	}
	for j := 0; j < 19; j++ {
		a, b := float64(j)*math.Pi/19, float64(j+1)*math.Pi/19-.012
		px := func(t float64, r float32) float32 { return float32(math.Cos(t)) * r }
		py := func(t float64, r float32) float32 { return -108 - float32(math.Sin(t))*r }
		r := float32(242 - j%3*4)
		if j == 9 {
			r = 264
		}
		facet([]int{0x323640, 0x292f39, 0x252a34}[j%3], px(a, 165), py(a, 165), px(a, r), py(a, r), px(b, r), py(b, r), px(b, 165), py(b, 165))
		line(px(a, 165), py(a, 165), px(b, 165), py(b, 165), 5, 0xa36b49)
	}
	for _, x := range []float32{-129, 113, 142} {
		for j := 0; j < 22; j++ {
			y := float32(j*17) - 345
			rl.DrawEllipseLines(int32(at(x, y).X), int32(at(x, y).Y), s*float32(4+j%2*4), s*12, rgb(0x101218))
		}
	}
	glow(-15, 62, 307, 0xf37623, .68)
	glow(-30, 84, 148, 0xffac38, 1)
	for j := 0; j < 39; j++ {
		x := float32(j*71%300) - 150
		y := float32(j*127%90) - 42
		facet(0xf89a39, x, 88, x+12, y, x+18, 57, x+21, 88)
	}
	glow(-40, 67, 113, 0xffe182, 1)
	// Pedestal, flared foot, waist and tapered horn.
	facet(0x101319, -135, 190, 126, 190, 162, 440, -175, 440)
	for j := 0; j < 9; j++ {
		x := float32(j*29) - 127
		line(x, 193, x*1.14, 375, 3, 0x302529)
	}
	line(-143, 237, 134, 237, 21, 0x20232b)
	for x := float32(-115); x < 135; x += 47 {
		v := at(x, 237)
		rl.DrawCircleV(v, 4*s, rgb(0x685044))
	}
	facet(0x191a21, -126, 191, -59, 148, 62, 148, 112, 191, 112, 205, -126, 205)
	facet(0x55403a, -126, 191, -59, 148, -37, 148, -91, 191)
	facet(0x171820, -100, 95, 101, 95, 48, 150, -51, 150)
	facet(0x25252b, -59, 115, 66, 115, 58, 162, -60, 162)
	facet(0x141820, -194, 56, 131, 56, 131, 106, -108, 106, -151, 90)
	facet(0x6a4637, -194, 56, -105, 56, -104, 87, -154, 80)
	facet(0x352d30, -106, 56, 132, 56, 132, 75, -106, 75)
	line(-194, 55, 132, 55, 5, 0xffbd63)
	line(-108, 68, 132, 68, 2, 0xa65c34)
	// Hot blade balanced on the face, crossguard and wrapped grip.
	glow(24, 16, 134, 0xff7020, .95)
	facet(0xff982f, -115, 52, -82, 29, 79, -19, 88, 10, -78, 54)
	facet(0xfff5ac, -115, 52, -82, 29, 79, -19, 84, -6)
	line(-112, 52, 84, -6, 3, 0xffd973)
	line(84, -6, 182, -36, 18, 0x151820)
	for j := 0; j < 7; j++ {
		x := float32(j*9) + 107
		y := -13 - (x-107)*.31
		line(x-4, y-8, x+4, y+8, 3, 0x805034)
	}
	line(66, -54, 100, 42, 12, 0x2a2021)
	line(61, -54, 95, 42, 3, 0xf6af53)
	rl.DrawPoly(at(84, -6), 4, 17*s, 28, rgb(0x93603c))
	rl.DrawPoly(at(84, -6), 4, 10*s, 28, rgb(0xffda73))
	rl.DrawPoly(at(182, -36), 6, 16*s, 18, rgb(0xa67247))
	for j := 1; j < 102; j++ {
		x, y := float32(j*j*67%401)-204, float32(j*73%354)-242
		line(x, y, x+1, y-float32(j%6), float32(1+j%2), []int{0xffbc53, 0xa86534, 0xffde96}[j%3])
	}
	rl.DrawRectangleGradientH(0, 0, w*2/3, h, rgb(0x0b1017), rl.Fade(ink, 0))
	rl.DrawRectangleGradientV(0, h*3/4, w, h/4+1, rl.Fade(ink, 0), rgb(0x0b1017))
	rl.DrawRectangleLines(12, 12, w-24, h-24, rl.Fade(uiBronze, .52))
}
