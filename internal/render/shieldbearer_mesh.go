package render

import (
	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const (
	watchIron = 0x535d62
	watchEdge = 0xb69b77
	watchWine = 0x733231
	boardZ    = .19
)

// A watchman's kettle helm, its stamped bronze ridge and dark garnet cloth
// repeat the arch and divided field of the pavise. No historical insignia.
func shieldbearerMeshes(voxel bool) []rl.Mesh {
	o := costume{dead: true, heavy: true, cloth: watchWine, plate: watchIron, trim: watchEdge}
	n := 12
	if voxel {
		n = 6
	}
	helm := o.headMesh(func(b *sculpture) {
		b.loft(watchIron, point3{}, n, section{.028, .208, .218, -.024}, section{.078, .155, .171, -.018}, section{.14, .136, .139, -.025}, section{.194, .024, .077, -.035})
		b.loft(watchEdge, point3{}, n, section{.024, .209, .219, -.024}, section{.038, .202, .215, -.024})
		b.rod(0xcead79, v3(0, .189, -.085), v3(0, .149, .081), .021, .015, 5)
		for _, k := range []float32{-1, 1} {
			b.rod(watchIron, v3(.141*k, .06, -.02), v3(.114*k, -.125, .015), .042, .029, 5)
		}
	})
	return []rl.Mesh{maskPart: helm, cuirassPart: o.cuirass(), beltPart: o.belt(), mantlePart: o.mantle(), upperArmPart: o.limb(false, false), forearmPart: o.limb(false, true), thighPart: o.limb(true, false), shinPart: o.limb(true, true), bootPart: o.extremity(true), glovePart: o.extremity(false), gearPart: watchMace(voxel), shieldPart: watchBoard(voxel)}
}
func watchMace(voxel bool) rl.Mesh {
	var b sculpture
	n := 10
	if voxel {
		n = 6
	}
	b.rod(0x513a2b, v3(0, -.21, 0), v3(0, .38, 0), .043, .036, n)
	b.rod(watchEdge, v3(0, -.214, 0), v3(0, -.169, 0), .064, .047, n)
	b.rod(steel, v3(0, .30, 0), v3(0, .47, 0), .07, .084, n)
	for j := 0; j < 5; j++ {
		u := radial(2 * math.Pi * float64(j) / 5)
		d := v3(u.Z, 0, -u.X)
		at := func(r, y float32) point3 { return v3(u.X*r, y, u.Z*r) }
		tip, top, bot := at(.17, .469), at(.083, .59), at(.055, .327)
		l := rl.Vector3Add(at(.048, .47), rl.Vector3Scale(d, .049))
		r := rl.Vector3Add(at(.048, .47), rl.Vector3Scale(d, -.049))
		b.sheet(watchIron, bot, r, top, tip)
		b.sheet(0xa6a7a5, bot, tip, top, l)
	}
	b.rod(watchEdge, v3(0, .54, 0), v3(0, .602, 0), .07, .035, n)
	return b.upload()
}
func watchBoard(voxel bool) rl.Mesh {
	var b sculpture
	n := 8
	if voxel {
		n = 4
	}
	const half = config.GuardHalfWidth
	// Five thick, separate oak staves. Chamfer only the corners so the shield
	// reads as a rectangle at game scale, not a second spearman's buckler.
	for i := 0; i < 5; i++ {
		x := float32(i-2) * .195
		h := float32(1.13)
		if i == 0 || i == 4 {
			h = 1.04
		}
		b.box([]uint32{0x713f30, 0x985442, 0x783c32, 0x9a5945, 0x714438}[i], v3(x, 0, boardZ-.047), .193, h, .087)
		for _, k := range []float32{-1, 1} {
			b.rod(0x663c35, v3(x+.047*k, -.47, boardZ), v3(x+.064*k, .48, boardZ), .005, .004, 4)
		}
	}
	// Rear straps and a bridge leave the gauntlet wrapped around a real grip.
	for _, k := range []float32{-1, 1} {
		b.box(watchIron, v3(0, k*.32, .081), .965, .078, .054)
		b.rod(rawhide, v3(0, k*.105, .12), v3(0, k*.105, .006), .04, .031, n)
	}
	b.rod(rawhide, v3(0, -.106, 0), v3(0, .106, 0), .033, .033, n)
	// Iron binding: fixed unequal facets at each corner; long edges catch
	// torchlight. Gilt fasteners are restrained to the structural joints.
	pts := []point3{v3(-.413, -.59, .147), v3(.413, -.59, .147), v3(half, -.488, .147), v3(half, .485, .147), v3(.413, .591, .147), v3(-.413, .591, .147), v3(-half, .485, .147), v3(-half, -.488, .147)}
	for i, a := range pts {
		d := pts[(i+1)%len(pts)]
		mid := v3(0, 0, .147)
		inset := func(v point3, k float32) point3 { return v3(v.X*k, v.Y*k, boardZ+.008) }
		b.sheet(0x8c9391, a, d, inset(d, .92), inset(a, .92))
		b.sheet(0x4c595c, inset(a, .92), inset(d, .92), inset(d, .87), inset(a, .87))
		back := func(v point3) point3 { return v3(v.X, v.Y, .084) }
		b.sheet(watchIron, back(a), back(d), d, a)
		b.sheet(watchIron, back(a), back(d), rl.Vector3Lerp(back(d), mid, .1), rl.Vector3Lerp(back(a), mid, .1))
		b.rod(watchEdge, inset(a, .92), inset(d, .92), .009, .009, 4)
		v := inset(a, .94)
		b.rod(0xd0aa6a, v, v3(v.X, v.Y, v.Z+.019), .025, .016, n)
	}
	// Pointed chapel-window motif: raised split arch, rhombic boss and finial.
	for _, k := range []float32{-1, 1} {
		b.rod(watchEdge, v3(.278*k, -.246, .201), v3(.278*k, .162, .204), .023, .024, 5)
		b.rod(watchEdge, v3(.278*k, .162, .204), v3(0, .395, .209), .024, .017, 5)
		b.rod(0xe4cfa7, v3(.188*k, .12, .205), v3(0, -.054, .218), .031, .052, 5)
	}
	b.rod(0xadb5ac, v3(0, -.35, .206), v3(0, .263, .208), .016, .031, 6)
	b.rod(watchIron, v3(0, 0, .205), v3(0, 0, .269), .133, .075, n)
	b.rod(0xcfaa76, v3(0, 0, .269), v3(0, 0, .302), .07, .019, n)
	return b.upload()
}
