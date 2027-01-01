package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

type swarmPart int

const (
	ratBody swarmPart = iota
	ratJaw
	ratLeg
	ratTail
	ratEyes
	skullBone
	skullJaw
	skullHeat
	ratHead
	swarmParts
)

type swarmKit [swarmParts]rl.Mesh

func buildSwarm(voxel bool) [swarmParts]sculpture {
	var parts [swarmParts]sculpture
	const (
		bone  = 0xe6cc9e
		edge  = 0xffedc4
		worn  = 0xab8058
		joint = 0x613e32
		dark  = 0x20161e
		heat  = 0xff5512
	)
	b := &parts[ratBody]
	// All points use the same local frame, +Z towards the incisors.
	stem := func(c uint32, a, z point3, r, d float32) {
		if !voxel {
			b.rod(c, a, z, r, d, 7)
			return
		}
		n := max(1, int(math.Ceil(float64(rl.Vector3Distance(a, z)/r))))
		for i := 0; i <= n; i++ {
			t := float32(i) / float32(n)
			size := 2 * (r + (d-r)*t)
			b.box(c, rl.Vector3Lerp(a, z, t), size, size, size)
		}
	}
	arch := func(c uint32, r float32, points ...point3) {
		for i := 1; i < len(points); i++ {
			stem(c, points[i-1], points[i], r, r*.87)
		}
	}
	stem(joint, v3(0, .35, -.4), v3(0, .38, .28), .04, .04)
	for i := 0; i < 9; i++ {
		z := -.35 + .073*float32(i)
		b.box(bone, v3(0, .385, z), .104, .081, .059)
		stem(worn, v3(0, .4, z), v3(0, .46, z-.04), .026, .009)
	}
	for _, s := range []float32{-1, 1} {
		for i := 0; i < 5; i++ {
			z := -.17 + float32(i)*.085
			x := s * (.19 - .012*float32(max(i-2, 2-i)))
			arch(bone, .026, v3(0, .385, z), v3(x*.7, .365, z-.036), v3(x, .29, z-.036), v3(x*.85, .2, z), v3(x*.38, .166, z+.055))
		}
		arch(worn, .054, v3(0, .36, -.31), v3(s*.14, .33, -.36), v3(s*.17, .26, -.255), v3(0, .28, -.24))
		stem(bone, v3(s*.08, .37, .09), v3(s*.166, .255, .19), .064, .037)
	}
	b = &parts[ratHead]
	if voxel {
		b.box(bone, v3(0, .33, .32), .34, .23, .27)
		b.box(edge, v3(0, .29, .49), .21, .13, .16)
		b.box(worn, v3(0, .45, .3), .24, .06, .21)
	} else {
		b.loft(bone, v3(0, 0, .32), 10, section{.225, .105, .17, .043}, section{.31, .185, .24, .02}, section{.414, .152, .153, -.016}, section{.46, .078, .073, -.03})
		stem(edge, v3(0, .315, .38), v3(0, .26, .568), .113, .069)
	}
	for _, s := range []float32{-1, 1} {
		arch(edge, .024, v3(s*.09, .37, .48), v3(s*.17, .415, .325), v3(s*.12, .43, .24))
		if voxel {
			b.box(dark, v3(s*.15, .35, .386), .092, .133, .122)
		} else {
			stem(dark, v3(s*.092, .343, .337), v3(s*.171, .348, .408), .087, .068)
		}
		stem(bone, v3(s*.153, .345, .258), v3(s*.195, .485, .205), .04, .061)
		stem(joint, v3(s*.192, .455, .238), v3(s*.196, .479, .261), .042, .03)
		stem(edge, v3(s*.04, .256, .553), v3(s*.033, .159, .581), .034, .024)
		stem(dark, v3(s*.026, .293, .554), v3(s*.025, .29, .582), .02, .014)
		b = &parts[ratEyes]
		stem(heat, v3(s*.166, .352, .405), v3(s*.19, .354, .423), .032, .016)
		b = &parts[ratJaw]
		arch(worn, .032, v3(s*.108, 0, 0), v3(s*.076, -.053, .114), v3(s*.026, -.036, .205))
		stem(edge, v3(s*.027, -.03, .21), v3(s*.03, .014, .235), .018, .012)
		b = &parts[ratHead]
	}
	b = &parts[ratLeg]
	stem(bone, v3(0, 0, 0), v3(0, -.108, .081), .049, .03)
	stem(joint, v3(0, -.105, .08), v3(0, -.134, .063), .038, .036)
	stem(worn, v3(0, -.123, .067), v3(0, -.238, -.04), .033, .022)
	for i := -1; i <= 1; i++ {
		stem(edge, v3(0, -.235, -.04), v3(.036*float32(i), -.263, .074), .018, .006)
	}
	b = &parts[ratTail]
	stem(worn, point3{}, v3(0, 0, -.105), .043, .034)
	stem(joint, v3(0, 0, -.094), v3(0, 0, -.109), .035, .035)

	b = &parts[skullBone]
	if voxel {
		b.box(bone, v3(0, .104, -.055), .78, .44, .61)
		b.box(edge, v3(0, .376, -.07), .57, .121, .46)
		b.box(worn, v3(0, -.144, -.016), .55, .18, .46)
		b.box(bone, v3(0, -.21, .237), .44, .15, .23)
	} else {
		b.loft(bone, point3{}, 13, section{-.23, .207, .198, -.044}, section{-.042, .372, .345, -.045}, section{.18, .412, .365, -.043}, section{.33, .337, .31, -.063}, section{.418, .192, .192, -.094}, section{.45, .077, .082, -.095})
		b.loft(bone, point3{}, 9, section{-.308, .211, .12, .221}, section{-.172, .26, .16, .188}, section{.002, .151, .122, .18})
	}
	for _, s := range []float32{-1, 1} {
		// Raised orbital rim with a recessed dark cup and asymmetric teeth.
		if voxel {
			b.box(dark, v3(s*.18, .023, .292), .242, .208, .11)
		} else {
			stem(dark, v3(s*.166, .034, .176), v3(s*.183, .023, .337), .16, .128)
		}
		arch(edge, .049, v3(s*.035, .105, .355), v3(s*.256, .189, .303), v3(s*.347, .106, .181))
		arch(bone, .05, v3(s*.07, -.066, .32), v3(s*.24, -.113, .323), v3(s*.345, -.056, .228), v3(s*.358, .02, .062))
		stem(worn, v3(s*.35, -.054, .225), v3(s*.28, -.192, .18), .062, .026)
		stem(dark, v3(s*.027, -.077, .32), v3(s*.045, -.191, .352), .02, .046)
		for i := 0; i < 3; i++ {
			x := s * (.039 + .071*float32(i))
			z := .313 - x*x*1.72
			stem(edge, v3(x, -.25, z), v3(x, -.36+.022*float32(i%2)+s*.009, z+.011), .04, .026)
		}
		b = &parts[skullJaw]
		arch(worn, .049, v3(s*.258, 0, 0), v3(s*.204, -.196, .08), v3(s*.15, -.226, .218), v3(0, -.235, .262))
		for i := 0; i < 3; i++ {
			x := s * (.03 + .067*float32(i))
			z := .258 - x*x*1.8
			stem(bone, v3(x, -.215, z), v3(x, -.141-.018*float32(i%2), z), .035, .022)
		}
		b = &parts[skullHeat]
		stem(0x58dfff, v3(s*.18, .024, .33), v3(s*.184, .022, .365), .085, .052)
		stem(0xffffff, v3(s*.184, .022, .363), v3(s*.184, .022, .378), .033, .018)
		arch(0x64efff, .017, v3(s*.296, .177, .212), v3(s*.34, .24, .124), v3(s*.285, .33, .101), v3(s*.184, .409, .008))
		b = &parts[skullBone]
	}
	b = &parts[skullHeat]
	arch(0x80eaff, .018, v3(-.06, .153, .326), v3(-.095, .256, .285), v3(.004, .301, .277), v3(-.018, .408, .146), v3(.046, .45, -.056))
	for i := range parts {
		m := &parts[i]
		// Per-face variation and planar UVs on the dominant axis.
		for j := 0; j < len(m.vertices)/3; j++ {
			a := 3 * j
			x, y, z := m.vertices[a], m.vertices[a+1], m.vertices[a+2]
			nx, ny, nz := abs32(m.normals[a]), abs32(m.normals[a+1]), abs32(m.normals[a+2])
			if nx > ny && nx > nz {
				x = z
			} else if ny > nz {
				y = z
			}
			m.texcoords[j*2], m.texcoords[j*2+1] = x+.5, y+.5
			if i == int(skullHeat) || i == int(ratEyes) {
				continue
			}
			f := .93 + .065*math.Sin(float64(j/3)*36.74) + .05*float64(m.normals[a+1])
			for k := 0; k < 3; k++ {
				m.paint[j*4+k] = uint8(min(255, float64(m.paint[j*4+k])*f))
			}
		}
	}
	if voxel {
		// Neighboring voxel stems can share an exact end box. A second
		// identical face was painted differently by the face variation above.
		// Keep the later, visible surface as in the actual depth pass, after
		// painting so the rest of the original palette is untouched.
		for i := range parts {
			parts[i] = lastSwarmFace(parts[i])
		}
	}
	return parts
}

// Only exact, same-winding faces with matching positions, normals and UVs
// are redundant. Opposite-facing sheets, other coincident surfaces, and
// all 3D geometry are unchanged. Keep relative draw order for the survivors.
func lastSwarmFace(b sculpture) sculpture {
	type key [24]uint32
	bits := func(v float32) uint32 {
		if v == 0 {
			return 0
		} // signed zeros describe the same vertex
		return math.Float32bits(v)
	}
	less := func(a, c key) bool {
		for i := range a {
			if a[i] != c[i] {
				return a[i] < c[i]
			}
		}
		return false
	}
	face := func(i int) (k key) {
		// Cyclic rotations preserve winding; reversing a triangle does not.
		for rot := range 3 {
			var z key
			for j := range 3 {
				v := i + (j+rot)%3
				for k := range 3 {
					z[8*j+k] = bits(b.vertices[v*3+k])
					z[8*j+3+k] = bits(b.normals[v*3+k])
				}
				z[8*j+6], z[8*j+7] = bits(b.texcoords[v*2]), bits(b.texcoords[v*2+1])
			}
			if rot == 0 || less(z, k) {
				k = z
			}
		}
		return
	}
	chosen := make(map[key]int, len(b.vertices)/9)
	for i := 0; i < len(b.vertices)/3; i += 3 {
		chosen[face(i)] = i
	}
	if len(chosen) == len(b.vertices)/9 {
		return b
	}
	var dst sculpture
	for i := 0; i < len(b.vertices)/3; i += 3 {
		if chosen[face(i)] != i {
			continue
		}
		dst.vertices = append(dst.vertices, b.vertices[i*3:i*3+9]...)
		dst.normals = append(dst.normals, b.normals[i*3:i*3+9]...)
		dst.texcoords = append(dst.texcoords, b.texcoords[i*2:i*2+6]...)
		dst.paint = append(dst.paint, b.paint[i*4:i*4+12]...)
	}
	return dst
}
