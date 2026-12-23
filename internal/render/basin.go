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
	d := math.Hypot(math.Abs(x)-.54, z+.34)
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
	return color.RGBA{uint8(min(255, 85+mask*(63+depth*42+glow*63+shine*160+ripple*46))), uint8(4 + mask*(4+depth*7+shine*99+ripple*10)), uint8(21 + mask*(14+depth*12+glow*18+shine*86+ripple*16)), 255}
}

func drawIchor(pos protocol.Vec2, t float64, voxel bool) {
	n, layers := 36, 10
	if voxel {
		n, layers = 12, 4
	}
	age := math.Mod(t, 2.85) - .48
	at := func(i, k int) point3 {
		return rl.Vector3Add(worldPosition(pos, .81), rl.Vector3Scale(radial(float64(i)*2*math.Pi/float64(n)), .85*float32(k)/float32(layers)))
	}
	for k := 1; k <= layers; k++ {
		for i := 0; i < n; i++ {
			a, b := at(i, k), at(i+1, k)
			m := rl.Vector3Lerp(a, b, .5)
			col := ichor(float64(m.X-pos.X), float64(m.Z-pos.Y), float64(k-1)/float64(layers), t, age)
			surfaceQuad(a, b, at(i+1, k-1), at(i, k-1), col)
		}
	}
	for _, sign := range []float32{-1, 1} {
		mouth := worldPosition(pos.Add(protocol.Vec2{X: sign * .54, Y: -.34}), 1.47)
		rl.DrawCylinderEx(mouth, rl.Vector3Add(mouth, v3(0, -.12, 0)), .057, .022, 6, rgb(0xb20d33))
		if age < 0 {
			tip := rl.Vector3Add(mouth, v3(0, -.12-.54*float32(math.Pow(1+age/.48, 2)), 0))
			rl.DrawCylinderEx(tip, rl.Vector3Add(tip, v3(0, .13, 0)), .054, .009, 6, rgb(0xff3455))
		}
	}
}
