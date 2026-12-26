package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	epicFade     = .29
	epicSplit    = .60
	epicReveal   = .65
	legendBreak  = 1.16
	legendFade   = 1.23
	legendSplit  = 1.63
	legendReveal = 2.0
)

type rewardReveal struct {
	live bool
	age  float32 // seconds on the UI clock
}

func revealEase(t float32) float32 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}

// The card becomes selectable when its entire description is readable.
func (r rewardReveal) faceProgress(rarity string) float32 {
	if !r.live {
		return 1
	}
	var start, end float32
	switch rarity {
	case "Legendary":
		start, end = legendFade, legendSplit
	case "Epic":
		start, end = epicFade, epicSplit
	default:
		return 1
	}
	return max(0, min(1, (r.age-start)/(end-start)))
}

// The back dissolves over the icon, title and description in reading order.
func (r rewardReveal) drawOverlay(c rewardCard, rarity string) {
	if !r.live {
		return
	}
	if rarity == "Legendary" {
		livingFrame(c, r.age)
		if r.age >= legendReveal {
			return
		}
	} else if rarity != "Epic" || r.age >= epicReveal {
		return
	}
	left := c.x - c.w/2
	center := rl.NewVector2(float32(c.x), float32(c.y+124))
	base, hint := rgb(0x110e1d), rewardEdge(rarity)
	fadeAt := float32(epicFade)
	if rarity == "Legendary" {
		base, hint = rgb(0x101014), rgb(0xb3abb0)
		fadeAt = legendFade
	}
	rl.BeginScissorMode(left+7, c.y+7, c.w-14, c.h-14)
	defer rl.EndScissorMode()
	u := r.faceProgress(rarity)
	if u < 1 {
		top := rl.Fade(base, 1-revealEase(1.45*u))
		bottom := rl.Fade(base, 1-revealEase(1.45*u-.45))
		rl.DrawRectangleGradientV(left+7, c.y+7, c.w-14, c.h-14, top, bottom)
	}
	if r.age < fadeAt {
		alpha := revealEase((fadeAt - r.age) / .12)
		rewardLine(altarText("Reveal", "Раскрыть"), c.x, c.y+227, c.w-26, 17, rl.Fade(hint, alpha))
	}
	if rarity == "Legendary" {
		if r.age < legendBreak {
			darkSeal(center, r.age)
		} else {
			sealBurst(center, (r.age-legendBreak)/(legendReveal-legendBreak))
		}
	} else {
		// Let the bolt settle into the divider under the cost line.
		settle := revealEase((r.age - .24) / .23)
		center.Y += 22 * settle
		epicArcs(center, float32(c.w)*(1-.432*settle), r.age, 1-revealEase(u*1.12))
	}
}

// The curse deal only uses the emblem effect. Its terms stay visible.
func (r rewardReveal) drawEmblem(c rewardCard, iy int32, rarity string) {
	if !r.live || r.age >= epicReveal {
		return
	}
	t := r.age
	left := c.x - c.w/2
	rl.BeginScissorMode(left+8, c.y+9, c.w-16, iy-c.y+25)
	defer rl.EndScissorMode()
	center := rl.NewVector2(float32(c.x), float32(iy))
	switch rarity {
	case "Epic":
		epicArcs(center, float32(c.w), t, 1)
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

func epicArcs(center rl.Vector2, width, t, opacity float32) {
	u := min(1, t/epicReveal)
	a := 4 * u * (1 - u) * opacity
	rl.DrawCircleGradient(int32(center.X), int32(center.Y), 48, rl.Fade(rgb(0x9141ff), .65*a), rl.Fade(rgb(0x9141ff), 0))
	// A single violet spark stretches into a bolt.
	for _, sign := range []float32{-1, 1} {
		start := center
		for j := 1; j <= 9; j++ {
			f := float32(j) / 9
			wave := math.Sin(float64(j*j)*1.71 + float64(sign*16*t))
			end := rl.NewVector2(center.X+sign*width*.44*f*min(1, .17+u*1.65), center.Y+float32(wave)*9*a)
			rl.DrawLineEx(start, end, 10, rl.Fade(rgb(0x962dff), .23*a))
			rl.DrawLineEx(start, end, 4, rl.Fade(rgb(0xbd76ff), .68*a))
			rl.DrawLineEx(start, end, 1.5, rl.Fade(rgb(0xf6e8ff), a))
			start = end
		}
	}
	rl.DrawPoly(center, 4, 6*a, 0, rl.Fade(white, a))
}

func sealPoint(center rl.Vector2, angle, radius float64) rl.Vector2 {
	s, c := math.Sincos(angle)
	return rl.NewVector2(center.X+float32(c*radius), center.Y+float32(s*radius))
}

// Small travelling highlights stay on the inside of the gold border.
func livingFrame(c rewardCard, t float32) {
	light := rgb(0xffeda4)
	a := min(1, max(0, (t-legendSplit)/(legendReveal-legendSplit)))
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
