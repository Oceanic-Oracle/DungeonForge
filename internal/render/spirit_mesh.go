package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const (
	shroud = iota
	cowl
	spiritMask
	spiritEyes
	spiritSleeve
	spiritArm
	spiritFingers
	veilFold
	veilFray
	spiritPieces
)

// An open, pointed hood and layers of torn funeral silk. The lower panels
// are separate so their tips can lag behind turns and the rise of the body.
func carveSpirit(voxel bool) []carving {
	parts := make([]carving, spiritPieces)
	for i := range parts {
		parts[i].voxel = voxel
	}
	const (
		shadow = 0x10182b
		lining = 0x183048
		cloth  = 0x214960
		fold   = 0x357582
		seam   = 0x71b5b1
		silver = 0x9ac1bf
		brass  = 0xba9561
		gold   = 0xf4d085
		frost  = 0x8ffafa
		hand   = 0x8ad5cf
	)
	b := &parts[shroud]
	b.form(lining, point3{}, section{-.41, .235, .16, -.052}, section{-.23, .139, .132, 0}, section{-.035, .242, .169, 0}, section{.076, .292, .148, 0}, section{.14, .137, .11, 0})
	// Pleated shoulder cape, dark inset between each pair of raised seams.
	for i := range 18 {
		pt := func(j int, r, height, forward float32) point3 {
			d := radial(float64(j) * math.Pi / 18)
			if j%2 == 1 {
				r *= .89
			}
			return v3(d.X*r, height, d.Z*r*.68+forward)
		}
		for j := 2 * i; j < 2*i+2; j++ {
			edge := uint32(cloth)
			if j%2 == 0 {
				edge = fold
			}
			a, d := pt(j, .176, .17, 0), pt(j+1, .176, .17, 0)
			f, g := pt(j, .383, .057, 0), pt(j+1, .383, .057, 0)
			length := func(k int) float32 { return -.176 - .054*float32(k%2) - .08*(1-radial(float64(k)*math.Pi/18).Z) }
			b.sheet(edge, a, d, g, f)
			b.sheet(edge, f, g, pt(j+1, .414, length(j+1), -.045), pt(j, .414, length(j), -.045))
		}
	}
	for _, k := range []float32{-1, 1} {
		b.spine(brass, .016, v3(k*.293, .093, .092), v3(k*.192, .043, .236), v3(k*.033, -.079, .268))
		b.spine(silver, .011, v3(k*.22, -.008, .223), v3(k*.114, -.143, .24), v3(0, -.183, .222))
		b.rod(gold, v3(0, -.09, .291), v3(.079*k, -.045, .262), .021, .011, 4)
	}
	b.rod(brass, v3(0, -.033, .282), v3(0, -.229, .234), .056, .002, 5)
	parts[spiritEyes].rod(frost, v3(0, -.042, .305), v3(0, -.155, .287), .032, .003, 5)

	b = &parts[cowl]
	b.form(shadow, point3{}, section{.074, .159, .089, .057}, section{.253, .203, .146, .069}, section{.46, .138, .114, .044}, section{.56, .04, .05, -.015})
	// Fold the cloth around an actual open front, with an overhanging brow.
	sides := 20
	if voxel {
		sides = 10
	}
	for i := range sides {
		edge := func(n, j int) point3 {
			t := float64(n) / float64(sides)
			r := []float32{.311, .256, .242, .175, .064, .008}[j]
			if n%2 == 1 {
				r *= .92
			}
			a := []float64{.76, .71, .62, .48, .12, 0}[j]
			d := radial(a + (2*math.Pi-2*a)*t)
			y := []float32{.017, .143, .352, .503, .596, .588}[j]
			z := []float32{-.038, 0, .026, -.008, -.14, -.329}[j]
			if j == 0 {
				y -= .182 * float32(n%2)
			}
			return v3(d.X*r, y, z+d.Z*r)
		}
		for j := range 5 {
			color := uint32(cloth)
			if i%2 == 0 {
				color = fold
			}
			if j == 0 {
				color = lining
			}
			b.sheet(color, edge(i, j), edge(i+1, j), edge(i+1, j+1), edge(i, j+1))
		}
	}
	for _, k := range []float32{-1, 1} {
		ridge := []point3{v3(k*.248, -.07, .15), v3(k*.187, .142, .209), v3(k*.174, .352, .241), v3(k*.089, .506, .177), v3(0, .558, .088)}
		b.spine(seam, .026, ridge...)
		b.spine(brass, .019, v3(k*.24, .326, .065), v3(k*.17, .411, .213), v3(0, .447, .232))
		b.rod(brass, v3(.195*k, .377, .13), v3(.279*k, .65, -.04), .037, .003, 5)
		b.rod(gold, v3(.232*k, .38, .098), v3(.326*k, .503, -.011), .023, .002, 5)
		b.rod(brass, v3(.221*k, .32, .115), v3(.242*k, .072, .126), .011, .006, 5)
		b.rod(gold, v3(.242*k, .079, .126), v3(.242*k, -.027, .126), .021, .001, 5)
	}
	b.rod(gold, v3(0, .46, .237), v3(0, .334, .254), .042, .001, 5)
	b = &parts[spiritMask]
	b.form(0x132134, v3(0, 0, .17), section{.097, .064, .048, 0}, section{.228, .135, .07, .006}, section{.329, .148, .055, .009}, section{.427, .065, .043, 0})
	for _, k := range []float32{-1, 1} {
		b.rod(silver, v3(.116*k, .235, .233), v3(.05*k, .126, .234), .018, .003, 4)
		parts[spiritEyes].rod(0x6dffff, v3(.047*k, .27, .251), v3(.09*k, .282, .237), .006, .016, 6)
		parts[spiritEyes].rod(0x51e9eb, v3(.079*k, .278, .247), v3(.065*k, .156, .239), .012, .001, 4)
	}
	b = &parts[spiritSleeve]
	b.form(cloth, point3{}, section{-.07, .122, .125, 0}, section{.25, .126, .129, 0}, section{.69, .097, .097, 0}, section{.95, .162, .169, 0})
	b.form(fold, point3{}, section{.76, .114, .115, 0}, section{.86, .151, .148, 0})
	b.form(brass, point3{}, section{.878, .148, .149, 0}, section{.908, .154, .155, 0})
	b = &parts[spiritArm]
	b.form(0x478991, point3{}, section{-.085, .066, .07, 0}, section{.156, .084, .085, 0}, section{.68, .041, .045, 0}, section{1, .047, .046, 0})
	for _, k := range []float32{-1, 1} {
		b.rod(hand, v3(k*.047, .07, .03), v3(k*.028, .995, .026), .025, .013, 5)
	}
	b.form(brass, point3{}, section{.71, .062, .064, 0}, section{.83, .051, .056, 0})
	b = &parts[spiritFingers]
	b.form(hand, point3{}, section{-.04, .087, .07, .07}, section{.02, .083, .086, .057}, section{.05, .043, .038, .06})
	for j := -2; j <= 2; j++ {
		x := .044 * float32(j)
		mid := v3(x*1.6, .02, .236-7*x*x)
		b.rod(hand, v3(x*.74, .012, .077), mid, .021, .015, 5)
		joint := v3(x*1.78, -.032, mid.Z+.081)
		b.rod(hand, mid, joint, .016, .012, 5)
		b.rod(frost, joint, v3(1.55*x, -.128, mid.Z+.111), .012, .002, 5)
	}
	// Each panel has an irregular saw-toothed tip and a highlight along the fold.
	for i := range 2 {
		b = &parts[veilFold+i]
		width := .14 - .038*float32(i)
		for _, k := range []float32{-1, 1} {
			a, m, n := v3(0, 0, .036), v3(0, -.36, .053), v3(0, -.68, .018)
			tip := v3(.082, -1, -.143)
			d, f, g := v3(width*k, 0, 0), v3(width*1.11*k, -.392, .023), v3(width*k*.69, -.66+.134*k, -.016)
			c := uint32(cloth)
			if k < 0 {
				c = lining
			}
			b.sheet(c, a, d, f, m)
			b.sheet(fold, m, f, g, n)
			if i == 0 {
				b.spine(0x548984, .008, d, f, g)
			}
			b.sheet(seam, n, g, rl.Vector3Lerp(tip, g, .14), tip)
			b.rod(frost, n, tip, .008, .001, 4)
		}
	}
	return parts
}
