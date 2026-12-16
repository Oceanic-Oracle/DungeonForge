package render

import (
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func gateArch() rl.Mesh {
	var b sculpture
	for _, side := range []float32{-1, 1} {
		// The deepest fitting on the open leaf reaches 2.285 from center.
		// Set the brick faces back to 2.38 and close the recess at its end.
		const length = gateRecessLength
		b.box(basalt, v3(side*2.35, -.056, -length/2), .72, .1, length)
		b.box(basalt, v3(side*2.57, 1.34, -length/2), .32, 2.68, length)
		for row := 0; row < 8; row++ {
			for j := 0; j < 3; j++ {
				z := -length * (float32(j) + .5) / 3
				tint := uint32(0x42413f) + uint32((row*7+j*3)%9)*0x010101
				b.box(tint, v3(side*2.45, .165+.33*float32(row), z), .14, .316, length/3-.016)
			}
		}
		b.box(slate, v3(side*2.33, 1.33, -length+.083), .78, 2.66, .17)
		b.box(granite, v3(side*2.54, 2.69, -length/2), .44, .15, length)
		pillar(&b, side*2.15, 0)
		for j := 0; j < 3; j++ {
			prev := v3(side*2.15, 2.12, float32(j-1)*.177)
			for k := 1; k <= 12; k++ {
				t := float32(k) / 12
				next := v3(side*2.15*(1-t*t), 2.12+t*1.27, prev.Z)
				b.rod(granite, prev, next, .158, .158, 8)
				prev = next
			}
		}
	}
	b.rod(oldGold, v3(0, 3.012, 0), v3(0, 3.769, 0), .181, 0, 6)
	return b.upload()
}

func burialStandard() rl.Mesh {
	var b sculpture
	b.rod(steel, v3(-.72, 2.47, 0), v3(.72, 2.47, 0), .028, .028, 8)
	for i := -6; i < 6; i++ {
		point := func(k int, lower bool) point3 {
			y := float32(2.44)
			if lower {
				y = .47 + .047*float32(k*k)/3 + .139*float32(k&1)
			}
			return v3(float32(k)*.085, y, .037*float32(math.Sin(float64(k)*1.8)))
		}
		c := uint32(0x501b18)
		if i%2 == 0 {
			c = 0x391719
		}
		b.sheet(c, point(i, false), point(i+1, false), point(i+1, true), point(i, true))
	}
	for _, s := range []float32{-1, 1} {
		b.rod(oldGold, v3(.471*s, 2.42, .05), v3(.471*s, 1.01, .05), .012, .012, 5)
		b.rod(oldGold, v3(0, 1.51, .053), v3(.314*s, 1.97, .053), .023, .012, 6)
		b.rod(oldGold, v3(0, 2.24, .053), v3(.314*s, 1.97, .053), .023, .012, 6)
	}
	b.rod(oldGold, v3(0, .82, .057), v3(0, 2.29, .057), .013, .028, 6)
	return b.upload()
}

func tomb() rl.Mesh {
	var b sculpture
	b.loft(slate, point3{}, 8, section{0, .74, 1.28, 0}, section{.17, .74, 1.28, 0}, section{.23, .57, 1.12, 0}, section{.76, .64, 1.18, 0}, section{.82, .748, 1.24, 0}, section{.92, .68, 1.21, 0}, section{1.035, .52, 1.08, 0})
	b.box(limestone, v3(0, 1.05, 0), .11, .064, 1.78)
	b.box(limestone, v3(0, 1.05, -.341), .84, .064, .11)
	for _, s := range []float32{-1, 1} {
		for j := -2; j <= 2; j++ {
			b.box(granite, v3(s*(.574-.027*float32(j*j)), .492, float32(j)*.317), .085, .526, .102)
		}
	}
	return b.upload()
}

func cryptFont() rl.Mesh {
	var b sculpture
	b.loft(granite, point3{}, 12, section{0, 1.28, 1.28, 0}, section{.16, 1.28, 1.28, 0}, section{.26, 1, 1, 0}, section{.48, .913, .913, 0}, section{.67, 1.12, 1.12, 0}, section{.8, 1.12, 1.12, 0}, section{.84, 1.07, 1.07, 0}, section{.84, .95, .95, 0}, section{.46, .74, .74, 0})
	b.rod(slate, v3(0, .45, 0), v3(0, .47, 0), .75, .75, 12)
	for j := 0; j < 12; j++ {
		u := radial(float64(j) * math.Pi / 6)
		v := radial(float64(j+1) * math.Pi / 6)
		b.quad(oldGold, v3(u.X*1.13, .7, u.Z*1.13), v3(v.X*1.13, .7, v.Z*1.13), v3(v.X*1.13, .75, v.Z*1.13), v3(u.X*1.13, .75, u.Z*1.13))
		b.rod(slate, v3(u.X, .695, u.Z), v3(u.X*1.12, 1.055, u.Z*1.12), .065, 0, 5)
	}
	return b.upload()
}

func debris() rl.Mesh {
	var b sculpture
	rng := rand.New(rand.NewSource(42))
	for j := 0; j < 67; j++ {
		p := v3(rng.Float32()*2-1, 0, rng.Float32()*.654)
		r := .018 + .099*rng.Float32()
		b.rod(granite, p, rl.Vector3Add(p, v3(.035, r*.7, .021)), r, .46*r, 5)
	}
	return b.upload()
}

// Spiked iron seat built into the back wall of the last chamber.
func throne() rl.Mesh {
	var b sculpture
	for i := 0; i < 4; i++ {
		r := float32(i)
		b.box(slate, v3(0, .071+.14*r, 0), 3.9-r*.57, .14, 2.18-r*.32)
		b.box(oldGold, v3(0, .134+.14*r, 0), 3.91-r*.57, .016, 2.19-r*.32)
	}
	b.box(basalt, v3(0, .852, 0), 1.85, .64, 1.08)
	b.box(0x581d1c, v3(0, 1.14, 0), 1.38, .2, 1.029)
	for i := -6; i <= 6; i++ {
		x := float32(i) * .146
		h := 4.88 - abs32(x)*1.8 - float32(i&1)*.52
		b.rod(steel, v3(x, .46, .39), v3(1.71*x, h, .67), .133, .017, 6)
		b.rod(oldGold, v3(x, 1.17, .23), v3(1.68*x, h-.52, .556), .025, .007, 6)
	}
	for _, s := range []float32{-1, 1} {
		b.box(granite, v3(s*.864, 1.354, 0), .24, .532, 1.12)
		b.rod(oldGold, v3(s*.864, 1.411, -.42), v3(s*.864, 1.99, -.42), .149, 0, 6)
	}
	return b.upload()
}

func cage() rl.Mesh {
	var b sculpture
	for i := 0; i < 10; i++ {
		u := radial(float64(i) * math.Pi / 5)
		a := v3(.382*u.X, .26, .382*u.Z)
		d := v3(.33*u.X, 1.688, .33*u.Z)
		b.rod(steel, a, d, .023, .023, 6)
		b.rod(steel, d, v3(0, 2.113, 0), .023, .024, 6)
	}
	b.rod(slate, v3(0, .2, 0), v3(0, .275, 0), .42, .419, 10)
	for _, h := range []float32{.362, 1.097, 1.648} {
		for i := 0; i < 10; i++ {
			point := func(j int) point3 {
				u := radial(float64(j) * math.Pi / 5)
				w := .41 - h*.035
				return v3(w*u.X, h, w*u.Z)
			}
			b.rod(oldGold, point(i), point(i+1), .033, .033, 6)
		}
	}
	for j := 0; j < 7; j++ {
		for i := 0; i < 8; i++ {
			point := func(k int) point3 {
				u := radial(float64(k) * math.Pi / 4)
				p := v3(.051*u.X, 2.145+.102*float32(j)+.081*u.Z, 0)
				if j%2 == 0 {
					p.X, p.Z = p.Z, p.X
				}
				return p
			}
			b.rod(steel, point(i), point(i+1), .013, .013, 5)
		}
	}
	return b.upload()
}
