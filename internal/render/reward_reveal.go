package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	epicReveal   = .65
	legendReveal = 1.15
)

type rewardReveal struct {
	live bool
	age  float32 // seconds on the UI clock
}

// Only the emblem is veiled. The key, name, cost and rules are drawn
// separately, and the card's hit area never depends on the reveal.
func (r rewardReveal) draw(c rewardCard, iy int32, rarity string) {
	if !r.live {
		return
	}
	t := r.age
	if rarity == "Legendary" {
		livingFrame(c, t)
	} else if t >= epicReveal {
		return
	}
	left := c.x - c.w/2
	rl.BeginScissorMode(left+8, c.y+9, c.w-16, iy-c.y+25)
	defer rl.EndScissorMode()
	center := rl.NewVector2(float32(c.x), float32(iy))
	switch rarity {
	case "Legendary":
		if t < legendReveal {
			goldenSeal(center, t)
		}
	case "Epic":
		epicArcs(center, float32(c.w), t)
	case "Rare":
		u := min(1, t/.53)
		x := float32(left-30) + u*float32(c.w+60)
		for j := -4; j <= 4; j++ {
			px := x + float32(j*6)
			a := .34 / (1 + float32(j*j)*.4)
			rl.DrawLineEx(rl.NewVector2(px+17, center.Y-48), rl.NewVector2(px-17, center.Y+38), 7, rl.Fade(rgb(0x74ccff), a))
		}
	default:
		if t < .32 {
			rl.DrawCircleV(center, 26, rl.Fade(ink, 1-t/.32))
		}
	}
}

func epicArcs(center rl.Vector2, width, t float32) {
	u := min(1, t/epicReveal)
	a := 4 * u * (1 - u)
	violet := rewardEdge("Epic")
	rl.DrawCircleV(center, 23, rl.Fade(ink, (1-u)*(1-u)))
	rl.DrawPolyLinesEx(center, 8, 21+u*11, 45*u, 2, rl.Fade(violet, a))
	for _, sign := range []float32{-1, 1} {
		start := rl.NewVector2(center.X+sign*21, center.Y)
		for j := 1; j <= 8; j++ {
			f := float32(j) / 8
			end := rl.NewVector2(center.X+sign*(21+(width*.46-21)*f), center.Y)
			phase := float64(j*j)*1.71 + float64(sign*19*t)
			end.Y += float32(12*math.Sin(phase)+5*math.Sin(phase*1.7)) - f*6
			rl.DrawLineEx(start, end, 6, rl.Fade(rgb(0x962dff), .46*a))
			rl.DrawLineEx(start, end, 1.8, rl.Fade(rgb(0xedd4ff), a))
			if j%3 == 0 {
				branch := rl.NewVector2(end.X+sign*13, end.Y-16)
				rl.DrawLineEx(end, branch, 1.6, rl.Fade(violet, a))
				rl.DrawPoly(branch, 4, 3, 0, rl.Fade(white, a))
			}
			start = end
		}
	}
}

func sealPoint(center rl.Vector2, angle, radius float64) rl.Vector2 {
	s, c := math.Sincos(angle)
	return rl.NewVector2(center.X+float32(c*radius), center.Y+float32(s*radius))
}

func goldenSeal(center rl.Vector2, t float32) {
	gilt, light := rgb(0xffb93c), rgb(0xffedab)
	// Cracks propagate from the central gem before the seal breaks apart.
	const split = .55
	if t < split {
		rl.DrawPoly(center, 12, 31, 15, gilt)
		rl.DrawPoly(center, 12, 28, 15, rgb(0x824013))
		rl.DrawPolyLinesEx(center, 12, 24, 15, 2, light)
		for i := range 12 {
			a := float64(i) * math.Pi / 6
			rl.DrawLineEx(sealPoint(center, a, 15), sealPoint(center, a, 22), 2, gilt)
		}
		rl.DrawPoly(center, 4, 16, 0, light)
		rl.DrawPoly(center, 4, 10, 0, rgb(0xb56319))
		rl.DrawPoly(center, 4, 6, 0, gilt)
		for i := range 5 {
			a := float64(i)*2*math.Pi/5 + .32
			u := min(1, max(0, (t-.23-float32(i)*.02)/.23))
			prev := center
			for j := 1; j <= 4; j++ {
				offset := float64(j%2) * .38
				q := sealPoint(center, a+offset, float64(u)*float64(j)*8)
				rl.DrawLineEx(prev, q, 3, ink)
				rl.DrawLineEx(prev, q, 1, rl.Fade(light, u))
				prev = q
			}
		}
		return
	}
	u := (t - split) / (legendReveal - split)
	a := 1 - u
	for i := range 24 {
		angle := float64(i) * math.Pi / 12
		// Expand into an oval so that even the vertical rays taper off
		// before the key and the title. Leave room for rotating fragments.
		s, c := math.Sincos(angle)
		length := float64(u) * (1 - .16*float64(i%3))
		root := sealPoint(center, angle, 22)
		tip := rl.NewVector2(center.X+float32(c*(24+80*length)), center.Y+float32(s*(24+8*length)))
		rl.DrawLineEx(root, tip, 5, rl.Fade(gilt, .32*a))
		rl.DrawLineEx(root, tip, 1.5, rl.Fade(light, a))
		if i%2 == 0 {
			rl.DrawPoly(tip, 3, 9*a, 360*u+float32(i)*23, rl.Fade(gilt, a))
			rl.DrawPoly(tip, 3, 5*a, 360*u+float32(i)*23, rl.Fade(light, a))
		}
	}
}

// Small travelling highlights stay on the inside of the gold border.
func livingFrame(c rewardCard, t float32) {
	light := rgb(0xffeda4)
	a := min(1, max(0, (t-.65)/(legendReveal-.65)))
	for _, sign := range []int32{-1, 1} {
		x := c.x + sign*(c.w/2-5)
		for _, bottom := range []bool{false, true} {
			y, dy := c.y+5, int32(1)
			if bottom {
				y, dy = c.y+c.h-6, -1
			}
			rl.DrawLine(x, y, x-sign*31, y, rl.Fade(light, a))
			rl.DrawLine(x, y, x, y+dy*31, rl.Fade(light, a))
			rl.DrawPoly(rl.NewVector2(float32(x-sign*5), float32(y+dy*5)), 4, 4, 0, rl.Fade(light, a))
		}
		u := .5 + .39*float32(math.Sin(float64(t*2.6)))*float32(sign)
		mid := float32(c.y) + u*float32(c.h)
		for j := -4; j <= 4; j++ {
			y := mid + float32(j*5)
			rl.DrawRectangle(x-2, int32(y)-2, 5, 5, rl.Fade(light, a*(1-float32(j*j)/19)))
		}
		rl.DrawPoly(rl.NewVector2(float32(x), mid), 4, 4, 0, rl.Fade(white, a))
	}
}
