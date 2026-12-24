package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const (
	spearCloth  = 0x126367
	spearPlate  = 0x45596b
	spearTrim   = 0xd59c4f
	spearSilver = 0xdde8e5
	spearPlume  = 0xa92e21
)

func spearMeshes(voxel bool) []rl.Mesh {
	o := costume{dead: true, cloth: spearCloth, plate: spearPlate, trim: spearTrim}
	return []rl.Mesh{
		maskPart: o.headMesh(spearHelm), cuirassPart: spearMail(voxel), beltPart: o.belt(), mantlePart: o.mantle(),
		upperArmPart: o.limb(false, false), forearmPart: o.limb(false, true), thighPart: o.limb(true, false),
		shinPart: o.limb(true, true), bootPart: o.extremity(true), glovePart: o.extremity(false),
		gearPart: pikeMesh(voxel), shieldPart: bucklerMesh(voxel),
	}
}

func spearHelm(b *sculpture) {
	z := point3{}
	b.loft(spearPlate, z, 12, section{.028, .156, .169, -.012}, section{.122, .141, .15, -.02}, section{.197, .05, .06, -.035}, section{.21, .012, .02, -.04})
	b.loft(spearTrim, z, 12, section{.025, .168, .184, -.013}, section{.047, .17, .188, -.013}, section{.062, .15, .167, -.012})
	for _, k := range []float32{-1, 1} {
		b.rod(spearPlate, v3(.128*k, .05, .012), v3(.11*k, -.134, .038), .05, .026, 6)
		b.rod(spearTrim, v3(.13*k, .048, .045), v3(.11*k, -.134, .061), .018, .009, 5)
		b.rod(brightEdge, v3(.128*k, .055, .085), v3(0, .198, -.036), .009, .013, 5)
	}
	b.rod(spearTrim, v3(0, .19, -.03), v3(0, .034, .166), .022, .017, 6)
	b.rod(spearTrim, v3(0, .16, -.03), v3(0, .244, -.044), .046, .038, 8)
	// Short, swept horsehair crest, visible from above.
	for i := -2; i <= 2; i++ {
		x := float32(i) * .019
		c := uint32(spearPlume)
		if i%2 == 0 {
			c = 0xe05a2e
		}
		a := v3(x, .321-.44*abs32(x), -.139)
		d := v3(x*1.35, .262, -.304)
		b.rod(c, v3(x*.4, .233, -.041), a, .025, .041, 6)
		b.rod(c, a, d, .041, .035, 6)
		b.rod(c, d, v3(x*1.5, .098+float32(i)*.017, -.39), .035, .004, 6)
	}
}

func spearMail(voxel bool) rl.Mesh {
	b := carving{voxel: voxel}
	b.form(0x24313b, point3{}, section{-.55, .163, .119, 0}, section{-.36, .176, .134, 0}, section{-.12, .239, .167, 0}, section{.018, .216, .147, 0})
	// Stagger the links along the taper of the hauberk.
	for j := 0; j < 7; j++ {
		y := -.12 - .047*float32(j)
		for i := 0; i < 22; i++ {
			a := (float64(i) + float64(j%2)*.5) * math.Pi / 11
			u := radial(a)
			at := func(x, h float32) point3 {
				return v3(u.X*(.247-.012*float32(j))+u.Z*x, y+h, u.Z*(.175-.006*float32(j))-u.X*x)
			}
			c := uint32(0x899aa5)
			if (i+j)%3 == 0 {
				c = 0x596c78
			}
			b.rod(c, at(-.025, .018), at(0, -.013), .009, .009, 4)
			b.rod(c, at(.025, .018), at(0, -.013), .009, .009, 4)
		}
	}
	b.form(spearCloth, point3{}, section{-.138, .254, .182, 0}, section{-.064, .283, .193, 0}, section{.063, .147, .122, 0})
	b.form(spearTrim, point3{}, section{-.139, .26, .187, 0}, section{-.118, .269, .192, 0})
	b.rod(spearTrim, v3(0, -.078, .19), v3(0, -.203, .19), .052, .005, 5)
	for _, k := range []float32{-1, 1} {
		b.sheet(spearCloth, v3(0, -.052, -.15), v3(.232*k, -.042, -.118), v3(.204*k, -.73, -.269), v3(.04*k, -.87, -.313))
		b.rod(spearTrim, v3(.205*k, -.061, -.14), v3(.183*k, -.74, -.282), .012, .006, 5)
	}
	return b.upload()
}

// The origin is the exact point of contact. The shaft extends along -Y.
func pikeMesh(voxel bool) rl.Mesh {
	var b sculpture
	n := 10
	if voxel {
		n = 4
	}
	shaft := func(c uint32, a, d, r float32) { b.rod(c, v3(0, -a, 0), v3(0, -d, 0), r, r, n) }
	shaft(0x976039, .4, 2.77, .035)
	shaft(rawhide, 1.02, 2.32, .04)
	for _, t := range []float32{.41, .49, .61, 1.02, 1.09, 2.26, 2.32, 2.69} {
		shaft(spearTrim, t, t+.038, .049)
	}
	b.rod(steel, v3(0, -2.73, 0), v3(0, -2.91, 0), .052, .006, n)
	// Four bevels on each side catch light even edge-on.
	for i := 0; i < 4; i++ {
		edge := func(k int) point3 { u := radial(float64(k) * math.Pi / 2); return v3(u.X*.068, -.317, u.Z*.104) }
		c := uint32(spearSilver)
		if i%2 == 0 {
			c = 0x7895aa
		}
		b.face(c, point3{}, edge(i), edge(i+1))
		b.face(c, v3(0, -.454, 0), edge(i+1), edge(i))
	}
	shaft(spearPlume, .532, .609, .056)
	for _, k := range []float32{-1, 1} {
		b.sheet(spearPlume, v3(0, -.54, 0), v3(0, -.61, 0), v3(.105*k, -.87, -.06), v3(.084*k, -.71, -.064))
	}
	return b.upload()
}

func bucklerMesh(voxel bool) rl.Mesh {
	var b sculpture
	n := 12
	if voxel {
		n = 8
	}
	// Convex shield, riveted bronze rim and ivory spearhead device.
	for i := 0; i < n; i++ {
		at := func(j int, r, z float32) point3 {
			u := radial((float64(j) + .5) * 2 * math.Pi / float64(n))
			return v3(.343*r*u.X, .371*r*u.Z, z)
		}
		j := i + 1
		b.sheet(rawhide, at(i, 1, .058), at(j, 1, .058), at(j, 1, .125), at(i, 1, .125))
		b.sheet(spearTrim, at(i, 1, .125), at(j, 1, .125), at(j, .871, .143), at(i, .871, .143))
		b.sheet(spearCloth, at(i, .875, .142), at(j, .875, .142), at(j, .24, .192), at(i, .24, .192))
		b.rod(brightEdge, at(i, .929, .119), at(i, .929, .156), .016, .012, 6)
	}
	b.rod(steel, v3(0, 0, .03), v3(0, 0, .228), .117, .089, n)
	b.rod(spearTrim, v3(0, 0, .22), v3(0, 0, .274), .087, .026, n)
	for _, k := range []float32{-1, 1} {
		b.sheet(spearSilver, v3(0, .283*k, .166), v3(.078, .132*k, .195), v3(0, .064*k, .208), v3(-.078, .132*k, .195))
		b.rod(spearTrim, v3(.089*k, 0, .187), v3(.272*k, 0, .161), .033, .005, 5)
	}
	return b.upload()
}
