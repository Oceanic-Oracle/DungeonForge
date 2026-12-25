package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

// Paths use coordinates relative to the centre of a 40px emblem.
func spellIcon(x, y int32, id protocol.ClassID, index int, c color.RGBA) {
	if draw := expandedIcons[skillIconKey{id, index}]; draw != nil {
		draw(x, y, c)
		return
	}
	p := func(a, b int32) rl.Vector2 { return rl.Vector2{X: float32(x + a), Y: float32(y + b)} }
	stroke := func(coords ...int32) {
		for i := 2; i < len(coords); i += 2 {
			rl.DrawLineEx(p(coords[i-2], coords[i-1]), p(coords[i], coords[i+1]), 3, c)
		}
	}
	ring := func(r float32) { rl.DrawPolyLinesEx(p(0, 0), 24, r, 0, 2, c) }
	if index == 5 {
		switch id {
		case protocol.Guardian:
			stroke(-4, 6, -4, -10, 0, -17, 4, -10, 4, 6)
			stroke(-11, 6, 11, 6)
			stroke(0, 6, 0, 17)
		case protocol.Ranger:
			stroke(-12, -16, 3, -10, 8, 0, 3, 10, -12, 16, -12, -16)
			stroke(-15, 0, 17, 0)
			stroke(11, -5, 17, 0, 11, 5)
		case protocol.Cleric:
			ring(7)
			stroke(-15, 12, -5, 5)
			stroke(-8, 16, 0, 9)
			stroke(8, -7, 15, -14)
			stroke(0, -10, 0, -17)
			stroke(10, 0, 17, 0)
		}
		return
	}
	if index == 4 {
		switch id {
		case protocol.Guardian:
			stroke(-16, 14, 10, -16, 16, -16, 16, -10, -14, 16)
			stroke(-14, -3, 3, 14)
		case protocol.Ranger:
			for _, k := range []int32{-9, 9} {
				rl.DrawPolyLinesEx(p(k, -8), 10, 6, 0, 2, c)
				stroke(k-7, 13, k, -1, k+7, 13)
			}
		case protocol.Cleric:
			ring(9)
			ring(16)
		}
		return
	}
	if index == 3 {
		for _, dx := range []int32{-12, 0, 12} {
			stroke(dx-4, -12, dx+5, 0, dx-4, 12)
		}
		return
	}
	switch id {
	case protocol.Guardian:
		switch index {
		case 0:
			stroke(-15, -12, 0, -17, 15, -12, 12, 6, 0, 17, -12, 6, -15, -12)
			stroke(0, -11, 0, 10)
		case 1:
			for _, k := range []int32{-1, 1} {
				stroke(k*11, -12, k*16, 0, k*11, 12)
				stroke(k*6, -7, k*9, 0, k*6, 7)
			}
			rl.DrawPoly(p(0, 0), 4, 5, 0, c)
		case 2:
			stroke(-15, 14, -15, -15, -9, -15, -9, -7, -3, -7, -3, -15, 3, -15, 3, -7, 9, -7, 9, -15, 15, -15, 15, 14, -15, 14)
			stroke(0, 14, 0, 3)
		}
	case protocol.Ranger:
		switch index {
		case 0:
			stroke(-14, 14, 14, -14)
			stroke(0, -12, 14, -14, 12, 0)
			stroke(-16, 6, -7, -3)
			stroke(-6, 16, 3, 7)
		case 1:
			ring(15)
			stroke(-11, -11, 11, 11)
			stroke(11, -11, -11, 11)
			rl.DrawPolyLinesEx(p(0, 0), 4, 10, 0, 2, c)
		case 2:
			for _, k := range []int32{-1, 0, 1} {
				tx, ty := k*16, int32(-7)
				if k == 0 {
					ty = -17
				}
				stroke(0, 16, tx, ty)
				stroke(tx-6, ty+6+k*4, tx, ty, tx+6, ty+6-k*4)
			}
		}
	case protocol.Cleric:
		switch index {
		case 0:
			ring(17)
			rl.DrawRectangle(x-3, y-11, 6, 22, c)
			rl.DrawRectangle(x-11, y-3, 22, 6, c)
		case 1:
			stroke(0, -18, 4, -4, 15, 0, 4, 4, 0, 18, -4, 4, -15, 0, -4, -4, 0, -18)
			rl.DrawPoly(p(12, -12), 4, 4, 0, c)
		case 2:
			ring(17)
			rl.DrawPolyLinesEx(p(0, 0), 4, 12, 0, 3, c)
			rl.DrawPoly(p(0, 0), 4, 5, 0, c)
		}
	}
}
