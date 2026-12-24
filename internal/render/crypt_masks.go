package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	voidBlack  = 0x0b0c0d
	soot       = 0x1b1b1a
	steel      = 0x51575a
	brightEdge = 0xa2a39b
	bronze     = 0x956738
	gilded     = 0xc19a59
	rawhide    = 0x4c3021
	ivory      = 0xb9a582
	ash        = 0x796c59
)

type costume struct {
	dead, heavy, priest bool
	cloth, plate, trim  uint32
}

var orders = map[string]costume{
	"guardian":         {false, true, false, 0x263e50, 0x626e76, 0xb59560},
	"ranger":           {false, false, false, 0x304439, 0x383836, 0x926a42},
	"cleric":           {false, false, true, 0xb7aa8d, 0x514b44, 0xd4a551},
	"skeleton_warrior": {true, true, false, 0x511917, 0x433935, 0xa36c44},
	"skeleton_archer":  {true, false, false, 0x383932, 0x302a27, 0x785339},
	"skeleton_cleric":  {true, false, true, 0x302432, 0x463d34, 0xb88947},
}

func (o costume) mask() rl.Mesh {
	return o.headMesh(nil)
}

func (o costume) headMesh(helmet func(*sculpture)) rl.Mesh {
	var b sculpture
	zero := point3{}
	b.loft(soot, zero, 10, section{-.245, .085, .089, -.025}, section{-.07, .072, .077, 0}, section{.04, .073, .08, 0})
	b.loft(voidBlack, zero, 12, section{-.131, .062, .073, .015}, section{.028, .116, .113, 0}, section{.121, .086, .093, 0})
	if o.dead {
		// Zygomatic arches and separate maxilla leave the eye and nasal cavities open.
		b.loft(ivory, zero, 12, section{.008, .109, .115, .008}, section{.077, .116, .12, 0}, section{.127, .075, .09, -.01}, section{.145, .025, .032, -.01})
		b.loft(ash, zero, 10, section{-.152, .045, .045, .068}, section{-.129, .065, .067, .053}, section{-.108, .061, .061, .051})
		for i := -4; i <= 4; i++ {
			x := float32(i) * .012
			b.box(ivory, v3(x, -.099, .127-5*x*x), .009, .033-.003*float32(i&1), .018)
		}
		for _, s := range []float32{-1, 1} {
			b.rod(ash, v3(.096*s, -.02, .04), v3(.049*s, -.136, .064), .023, .014, 6)
			b.rod(ivory, v3(.09*s, -.037, .076), v3(.035*s, -.063, .107), .031, .016, 6)
			b.rod(ivory, v3(.041*s, -.056, .107), v3(.016*s, -.084, .119), .022, .023, 7)
			b.rod(ivory, v3(.085*s, .043, .09), v3(.006*s, .005, .126), .023, .015, 7)
			b.rod(0xff490d, v3(.028*s, -.012, .115), v3(.06*s, -.003, .104), .009, .006, 6)
		}
	} else {
		// Narrow visor with a ridged bevor and recessed breathing slots.
		b.loft(o.plate, zero, 10, section{-.156, .053, .065, .069}, section{-.078, .109, .137, .018}, section{-.022, .115, .133, .008})
		b.loft(o.plate, zero, 12, section{.011, .126, .148, 0}, section{.096, .113, .132, -.01}, section{.155, .048, .077, -.02}, section{.17, .012, .02, -.02})
		for _, s := range []float32{-1, 1} {
			for j := 1; j <= 4; j++ {
				x := float32(j) * .017 * s
				b.rod(voidBlack, v3(x, -.05, .153-abs32(x)*.39), v3(x*.82, -.116, .146-abs32(x)*.4), .004, .003, 5)
			}
			b.rod(o.trim, v3(.113*s, .038, .06), v3(0, .005, .151), .011, .009, 5)
		}
		b.rod(o.trim, v3(0, .121, .113), v3(0, -.139, .145), .012, .007, 5)
	}
	if helmet != nil {
		helmet(&b)
	} else if o.heavy {
		b.loft(o.plate, zero, 12, section{.032, .138, .146, -.01}, section{.124, .126, .138, -.017}, section{.179, .055, .076, -.023}, section{.194, .01, .025, -.03})
		b.loft(o.trim, zero, 12, section{.032, .142, .15, -.01}, section{.05, .142, .15, -.01})
		for _, s := range []float32{-1, 1} {
			b.rod(o.plate, v3(s*.121, .048, 0), v3(s*.118, -.138, -.008), .055, .035, 6)
			if o.dead {
				a, d, e := v3(s*.098, .077, 0), v3(s*.225, .135, -.045), v3(s*.259, .253, -.115)
				b.rod(ash, a, d, .067, .043, 9)
				b.rod(ivory, d, e, .043, .022, 9)
				b.rod(ash, e, v3(s*.219, .345, -.173), .022, 0, 8)
				b.rod(o.trim, a, v3(s*.161, .106, -.025), .073, .065, 10)
			} else {
				b.rod(o.trim, v3(s*.12, .067, -.02), v3(s*.18, .25, -.13), .04, 0, 5)
			}
		}
		if !o.dead {
			b.rod(0x592523, v3(0, .166, .064), v3(0, .263, -.182), .052, .035, 9)
		}
	} else {
		// Deep open cowl, with the rim extending in front of the face.
		for i := -8; i < 8; i++ {
			point := func(k, j int) point3 {
				u := radial(float64(k) * math.Pi / 11)
				y := []float32{-.204, -.035, .112, .178, .207}[j]
				w := []float32{.214, .157, .15, .103, .015}[j]
				z := []float32{-.052, -.026, -.024, -.045, -.084}[j]
				return v3(w*u.X, y, z-w*u.Z*1.41)
			}
			for j := 0; j < 4; j++ {
				a, d, e, f := point(i, j), point(i+1, j), point(i+1, j+1), point(i, j+1)
				b.sheet(o.cloth, a, d, e, f)
				if i == -8 {
					b.rod(o.trim, a, f, .006, .006, 4)
				}
				if i == 7 {
					b.rod(o.trim, d, e, .006, .006, 4)
				}
			}
		}
		b.sheet(o.cloth, v3(-.115, .112, .113), v3(0, .05, .19), v3(.115, .112, .113), v3(0, .197, -.05))
		if o.priest {
			for i := -3; i <= 3; i++ {
				u := radial(float64(i) * .58)
				h := .28 + .09*float32((i+4)%2)
				b.rod(o.trim, v3(u.X*.154, .067, u.Z*.161), v3(u.X*.217, h, u.Z*.153-.046), .032, 0, 5)
			}
			b.loft(o.trim, zero, 14, section{.077, .164, .17, -.014}, section{.101, .17, .176, -.014})
		}
	}
	return b.upload()
}
func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
