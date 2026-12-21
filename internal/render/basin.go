package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func surfaceQuad(a, b, c, d point3, col color.RGBA) {
	rl.DrawTriangle3D(a, b, c, col)
	rl.DrawTriangle3D(a, c, d, col)
}

// Sample two drifting wave fields in local basin coordinates. A finite wave
// packet reflects the falling drop, with the rim masking the reflection.
func ichor(x, z, r, t, age float64) color.RGBA {
	d := math.Hypot(x, z+.69)
	ripple := 0.
	if age > 0 && age < 1.6 {
		u := d - age*.91
		ripple = math.Cos(35*u) * math.Exp(-56*u*u) * (1 - age/1.6)
	}
	nx := .07*math.Sin(x*14+z*6+t*1.7) + .043*math.Cos(z*25-x*7-t*.8) + ripple*.16
	nz := .08*math.Cos(z*11-x*5-t*1.1) + .038*math.Sin(x*22+z*17+t*2.3)
	shine := math.Exp(-95*math.Pow(x+.31+nx, 2)-3*math.Pow(z-.16+nz*3, 2)) * (.62 + .23*math.Sin(t*5+z*7))
	glow := math.Pow(.5+.5*math.Sin(t*1.4-x*2+z), 6)
	mask := math.Min(1, (1-r)*4)
	depth := math.Sin(r * math.Pi)
	return color.RGBA{uint8(min(255, 20+mask*(21+depth*27+glow*54+shine*160+ripple*19))), uint8(12 + mask*(6+depth*7+shine*99+ripple*10)), uint8(30 + mask*(32+depth*29+glow*27+shine*68+ripple*22)), 255}
}
func drawBasin(pos protocol.Vec2, t float64, voxel, shadow bool) {
	n, layers := 40, 13
	if voxel {
		n, layers = 10, 4
	}
	at := func(i int, r, h float32) point3 {
		return rl.Vector3Add(worldPosition(pos, h), rl.Vector3Scale(radial(float64(i)*2*math.Pi/float64(n)), r))
	}
	lip := func(i int) float32 {
		i %= n
		if i == 3 || i == n-2 || i == n/2+3 {
			return .776
		}
		if i == n/2 {
			return 1.16
		}
		return .914 + float32(i*11%7)*.009
	}
	for i := 0; i < n; i++ {
		j := i + 1
		light := .5 + .5*math.Cos(float64(i)*2*math.Pi/float64(n)+1.85)
		shade := uint32(float64(i*7%11)+light*33) * 0x010101
		band := func(lo, r, h, s float32, c uint32) {
			surfaceQuad(at(i, r, lo), at(j, r, lo), at(j, s, h), at(i, s, h), rgb(c+shade))
		}
		band(0, 1.19, .12, 1.18, 0x211e26)
		band(.12, 1.18, .21, 1.04, 0x524953)
		band(.21, 1.04, .23, .69, 0x372f38)
		band(.23, .69, .43, .74, 0x1b171e)
		band(.43, .74, .57, .97, 0x292430)
		band(.57, .97, .61, 1.09, 0x635048)
		band(.61, 1.09, .68, 1.1, 0x231e29)
		a, b := at(i, 1.1, lip(i)), at(j, 1.1, lip(j))
		c, d := at(j, .82, lip(j)-.04), at(i, .82, lip(i)-.04)
		surfaceQuad(at(i, 1.1, .68), at(j, 1.1, .68), b, a, rgb(0x413946+shade))
		surfaceQuad(a, b, c, d, rgb(0x5c535d+shade))
		surfaceQuad(d, c, at(j, .82, .62), at(i, .82, .62), rgb(0x312438+shade))
		if shadow {
			continue
		}
		if i%4 == 0 {
			mid := rl.Vector3Lerp(a, b, .5)
			mid.Y = .694
			rl.DrawCylinderEx(a, mid, .016, .026, 4, rgb(0xb88769))
			rl.DrawCylinderEx(mid, b, .026, .016, 4, rgb(0xb88769))
		} else if lip(i) < .8 {
			k := rl.Vector3Lerp(d, b, .52)
			rl.DrawCylinderEx(d, k, .023, .015, 4, ink)
			rl.DrawCylinderEx(k, a, .015, .022, 4, ink)
		}
		if !voxel && i%3 != 0 {
			rl.DrawCylinderEx(at(i, .81, .723), at(j, .81, .723), .012, .004, 4, rgb(0xa08295))
		}
	}
	if shadow {
		return
	}
	age := math.Mod(t, 2.85) - .48
	rl.DrawCylinderEx(at(n/2, .83, 1.08), at(n/2, .69, 1.08), .09, .049, 5, rgb(0x463847))
	if age < 0 {
		h := 1.08 - .37*float32(math.Pow(1+age/.48, 2))
		rl.DrawCylinderEx(worldPosition(pos.Add(protocol.Vec2{Y: -.69}), h), at(n/2, .7, h+.13), .058, .009, 6, rgb(0xe598be))
	}
	for k := 1; k <= layers; k++ {
		r := .822 * float32(k) / float32(layers)
		inner := .822 * float32(k-1) / float32(layers)
		for i := 0; i < n; i++ {
			a, b := at(i, r, .708), at(i+1, r, .708)
			m := rl.Vector3Lerp(a, b, .5)
			col := ichor(float64(m.X-pos.X), float64(m.Z-pos.Y), float64(k)/float64(layers), t, age)
			surfaceQuad(a, b, at(i+1, inner, .708), at(i, inner, .708), col)
		}
	}
}
