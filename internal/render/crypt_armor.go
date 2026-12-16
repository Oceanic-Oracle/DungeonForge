package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (o costume) cuirass() rl.Mesh {
	var b sculpture
	z := point3{}
	b.loft(soot, z, 12, section{-.52, .158, .121, 0}, section{-.31, .14, .12, 0}, section{-.12, .213, .14, 0}, section{.028, .19, .118, 0}, section{.085, .106, .091, 0})
	if o.dead && !o.heavy {
		for i := 0; i < 6; i++ {
			y := float32(i)*.055 - .315
			w := .152 + .01*float32(i)
			for _, s := range []float32{-1, 1} {
				b.rod(ash, v3(w*s, y, 0), v3(w*.65*s, y-.012, .121), .019, .016, 7)
				b.rod(ivory, v3(w*.65*s, y-.012, .121), v3(0, y+.024, .15), .017, .012, 6)
			}
		}
		b.rod(ivory, v3(0, -.045, .158), v3(0, -.29, .138), .033, .013, 6)
	} else {
		for i := 0; i < 4; i++ {
			y := float32(i)*.054 - .402
			w := .156 + float32(i)*.009
			b.loft(o.plate, z, 12, section{y, w + .007, .15, 0}, section{y + .03, w, .144, 0}, section{y + .065, w, .14, 0})
		}
		b.loft(o.plate, z, 10, section{-.252, .176, .147, 0}, section{-.18, .225, .165, .009}, section{-.083, .257, .185, .003}, section{.012, .226, .138, 0}, section{.063, .13, .115, 0})
		for _, s := range []float32{-1, 1} {
			b.rod(o.trim, v3(.195*s, -.102, .106), v3(0, -.23, .161), .013, .008, 5)
			b.rod(steel, v3(.188*s, -.04, .126), v3(0, -.116, .201), .011, .016, 5)
		}
	}
	// Leather harness, brass clasp, segmented gorget.
	b.rod(rawhide, v3(-.174, .025, .104), v3(.134, -.368, .118), .034, .026, 6)
	b.rod(o.trim, v3(0, -.107, .145), v3(0, -.107, .21), .056, .042, 8)
	b.rod(soot, v3(0, -.107, .21), v3(0, -.107, .22), .031, .028, 8)
	b.box(o.trim, v3(0, -.11, .224), .011, .051, .01)
	for i := 0; i < 3; i++ {
		y := float32(i)*.039 - .04
		w := .265 - .028*float32(i)
		b.loft(o.cloth, z, 12, section{y, w, .178, 0}, section{y + .03, w - .016, .169, 0}, section{y + .066, w - .05, .14, -.024})
	}
	if !o.heavy && !o.priest {
		b.rod(rawhide, v3(.029, -.32, -.164), v3(.232, .105, -.145), .069, .086, 10)
		for j := 0; j < 6; j++ {
			x := .177 + float32(j)*.022
			b.rod(ash, v3(x, .097, -.15), v3(x+.079, .328-float32(j%3)*.035, -.2), .009, .012, 5)
		}
	}
	// Individually cut cloak panels with a torn hem.
	for i := -6; i < 6; i++ {
		at := func(j int, bottom bool) point3 {
			x := float32(j) / 6
			if !bottom {
				return v3(x*.22, .035, -.142+.052*x*x)
			}
			h := .92 + .094*float32(math.Sin(float64(j)*21))
			if o.priest {
				h += .21
			}
			return v3(x*.39, -h, -.35+.072*x*x+.033*float32(j&1))
		}
		c := o.cloth
		if i%2 == 0 {
			c = (c & 0xfefefe) >> 1
		}
		b.sheet(c, at(i, false), at(i+1, false), at(i+1, true), at(i, true))
		if i == -6 || i == 5 {
			b.rod(o.trim, at(i, false), at(i, true), .012, .005, 4)
		}
	}
	return b.upload()
}

func (o costume) belt() rl.Mesh {
	var b sculpture
	z := point3{}
	b.loft(o.cloth, z, 12, section{-.19, .205, .152, 0}, section{-.08, .19, .153, 0}, section{.108, .158, .124, 0})
	b.loft(rawhide, z, 12, section{.021, .193, .163, 0}, section{.103, .183, .154, 0})
	b.box(o.trim, v3(0, .065, .166), .108, .086, .026)
	b.box(soot, v3(0, .065, .183), .076, .054, .013)
	for i := 0; i < 14; i++ {
		point := func(j int, lower bool) point3 {
			u := radial((float64(j) - .5) * math.Pi / 7)
			if !lower {
				return v3(.19*u.X, .019, .157*u.Z)
			}
			y := -.26 - .056*float32(j&1)
			if o.priest {
				y -= .36
			}
			return v3(.27*u.X, y, .233*u.Z)
		}
		c := o.plate
		if o.priest || i == 0 || i == 13 {
			c = o.cloth
		}
		b.sheet(c, point(i, false), point(i+1, false), point(i+1, true), point(i, true))
		b.rod(o.trim, point(i, false), point(i, true), .007, .004, 5)
	}
	return b.upload()
}

func (o costume) mantle() rl.Mesh {
	var b sculpture
	z := point3{}
	w := float32(.14)
	if o.heavy {
		w = .198
	}
	if o.priest {
		w = .158
	}
	for i := 0; i < 3; i++ {
		y := float32(i)*.058 - .114
		r := w - .013*float32(i)
		b.loft(o.trim, z, 10, section{y, r, r * .94, 0}, section{y + .014, r, r * .94, 0})
		b.loft(o.plate, z, 10, section{y + .014, r, r * .94, 0}, section{y + .061, r * .91, r * .84, 0}, section{y + .111, r * .56, r * .56, 0}, section{y + .128, 0, 0, 0})
	}
	if o.dead || o.heavy {
		for j := 0; j < 7; j++ {
			u := radial(float64(j) * 2 * math.Pi / 7)
			h := float32(.16)
			if o.dead && o.heavy {
				h = .22
			}
			b.rod(o.trim, v3(u.X*w*.58, .068, u.Z*w*.58), v3(u.X*w*1.14, h+.028*float32(j%2), u.Z*w*1.14), .036, 0, 6)
		}
	}
	return b.upload()
}

// Limb sections extend along +Y from one animated joint to the next.
func (o costume) limb(leg, lower bool) rl.Mesh {
	var b sculpture
	width := float32(.076)
	if leg {
		width = .098
	}
	c := uint32(rawhide)
	if o.dead {
		c = ash
		width *= .78
	}
	b.rod(c, v3(0, -.09, 0), v3(0, 1.08, 0), width, width*.74, 10)
	if lower || !o.dead || o.heavy {
		b.rod(o.plate, v3(0, .18, 0), v3(0, .86, 0), width*1.23, width*.92, 9)
		for _, y := range []float32{.16, .33, .79, .89} {
			r := width * (1.34 - y*.39)
			b.rod(o.trim, v3(0, y, 0), v3(0, y+.044, 0), r, r, 10)
		}
	} else {
		b.rod(ivory, v3(.056, .05, 0), v3(.045, .94, 0), .017, .02, 6)
	}
	b.rod(steel, v3(0, -.09, 0), v3(0, .12, 0), width, width*1.1, 10)
	return b.upload()
}

func (o costume) extremity(boot bool) rl.Mesh {
	var b sculpture
	if boot {
		b.loft(soot, point3{}, 10, section{0, .085, .157, .056}, section{.043, .089, .159, .056}, section{.1, .084, .144, .053}, section{.198, .076, .085, 0})
		for i := 0; i < 3; i++ {
			z := float32(i)*.042 + .091
			b.rod(o.plate, v3(-.081, .1-float32(i)*.012, z), v3(.081, .1-float32(i)*.012, z), .035, .035, 7)
		}
	} else {
		b.loft(rawhide, point3{}, 8, section{-.079, .06, .053, 0}, section{.009, .08, .07, 0}, section{.088, .057, .063, 0})
		for i := 0; i < 4; i++ {
			y := float32(i)*.027 - .057
			b.rod(o.plate, v3(0, y, 0), v3(0, y+.023, 0), .076, .073, 8)
		}
	}
	return b.upload()
}
