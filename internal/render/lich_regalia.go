package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Each section is a point on the central ridge and the half width of a
// diamond cross-section. The back is modelled too, for the overhead camera.
type lichBevel struct{ x, y, z, width float32 }

func lichBlade(b *sculpture, side float32, dark, lit, edge uint32, profile ...lichBevel) {
	var prev [4]point3
	for i, q := range profile {
		a, d := profile[max(0, i-1)], profile[min(len(profile)-1, i+1)]
		dx, dy := d.x-a.x, d.y-a.y
		k := q.width / float32(math.Hypot(float64(dx), float64(dy)))
		at := func(x, y, z float32) point3 { return v3(side*(q.x+x), q.y+y, q.z+z) }
		ring := [4]point3{
			at(dy*k, -dx*k, 0), at(0, 0, .54*q.width),
			at(-dy*k, dx*k, 0), at(0, 0, -.54*q.width),
		}
		if i > 0 {
			for j, c := range [4]uint32{dark, lit, dark, lit} {
				n := (j + 1) % 4
				b.sheet(c, prev[j], prev[n], ring[n], ring[j])
			}
			if edge != 0 {
				b.rod(edge, prev[2], ring[2], min(.014, profile[i-1].width*.25), min(.014, q.width*.25), 4)
			}
		}
		prev = ring
	}
}

func carveLichRegalia(parts *[lichParts]sculpture, sides int) {
	const steel, bevel, gold = 0x191b32, 0x414469, 0xffda86
	for j, side := range []float32{-1, 1} {
		at := func(x, y, z float32) point3 { return v3(side*x, y, z) }
		// A gold-edged cowl and a deep, angular brow over the eye sockets.
		hood := &parts[lichHood]
		lichBlade(hood, side, lichInk, lichCloth, lichBrass,
			lichBevel{0, .322, .30, 0}, lichBevel{.112, .394, .268, .067},
			lichBevel{.207, .363, .204, .061}, lichBevel{.259, .226, .173, .040},
			lichBevel{.214, -.075, .23, 0})
		lichBlade(hood, side, lichMetal, lichBronze, gold,
			lichBevel{.19, .385, .196, 0}, lichBevel{.246, .258, .184, .023},
			lichBevel{.244, .125, .202, .019}, lichBevel{.30, -.045, .24, 0})
		hood.rod(lichBrass, at(.045, .482, .175), at(.172, .498, .078), .012, .013, 4)
		hood.rod(lichBronze, at(.172, .498, .078), at(.256, .36, -.113), .012, .007, 4)
		// Glowing tear tracks are recessed inside the cheekbones.
		eyes := &parts[lichEyes]
		eyes.rod(lichDeepTeal, at(.118, .249, .288), at(.112, .147, .30), .011, .001, 4)
		eyes.rod(lichIce, at(.077, .262, .312), at(.079, .217, .316), .008, .004, 4)
		// Two overlapping pauldrons and a flared high collar frame the skull.
		mantle := &parts[lichMantle]
		lichBlade(mantle, side, steel, lichFold, lichBrass,
			lichBevel{.13, .254, .075, 0}, lichBevel{.322, .405, -.046, .134},
			lichBevel{.41, .628, -.16, .077}, lichBevel{.475, .86, -.265, 0})
		for row := range 2 {
			f := float32(row)
			lichBlade(mantle, side, steel, bevel, lichBrass,
				lichBevel{.14, .28 - .09*f, .215, 0}, lichBevel{.35, .352 - .135*f, .214 - .03*f, .10},
				lichBevel{.531, .375 - .14*f, .128, .145 - .03*f},
				lichBevel{.694, .432 - .174*f, -.025, .075},
				lichBevel{.84 - .04*f, .577 - .23*f, -.168, 0})
		}
		// A linked pectoral, with the clasp seated in the front plate.
		mantle.rod(lichBronze, at(.086, -.043, .423), at(.35, .113, .366), .019, .026, sides)
		mantle.rod(lichBrass, at(.35, .113, .366), at(.475, .304, .215), .026, .018, sides)
		lichGem(mantle, at(.42, .326, .23), .071, .103, .057, sides, lichBronze, lichBrass, gold)
		lichGem(&parts[lichInsignia], at(.42, .326, .271), .046, .071, .04, sides, 0x114963, lichDeepTeal, lichTeal)
		for i := range 3 {
			x := float32(i)
			lichBlade(mantle, side, lichBoneDark, lichBone, 0,
				lichBevel{.09, .153 - .069*x, .355, 0}, lichBevel{.215, .201 - .08*x, .345, .034},
				lichBevel{.34, .256 - .093*x, .292, .024}, lichBevel{.395, .257 - .104*x, .261, 0})
		}
		// The dark silk stole hangs from the gem, above the split skirt.
		tabard := &parts[lichTabard]
		a, b, c := at(.142, 0, 0), at(.154, -.49, .018), at(.134, -.91, .094)
		tip := at(0, -1.15, .152)
		tabard.sheet(lichLining, at(0, 0, .018), a, b, at(0, -.49, .059))
		tabard.sheet(lichCloth, at(0, -.49, .059), b, c, at(0, -.91, .128))
		tabard.face(lichLining, at(0, -.91, .128), c, tip)
		tabard.face(lichLining, tip, c, at(0, -.91, .128))
		tabard.rod(lichBronze, a, b, .012, .014, 4)
		tabard.rod(lichBrass, b, c, .014, .011, 4)
		tabard.rod(gold, c, tip, .011, .006, 4)
		for i := range 3 {
			y := float32(i)
			tabard.rod(lichBrass, at(.088, -.532-.144*y, .062+.022*y), at(0, -.625-.144*y, .096+.021*y), .015, .009, 4)
		}
		// A bifurcated reliquary: two inward hooks hold the soul in mid-air.
		staff := &parts[lichStaff]
		lichBlade(staff, side, steel, lichBronze, gold,
			lichBevel{0, .445, 0, 0}, lichBevel{.145, .607, 0, .076}, lichBevel{.246, .788, .01, .067},
			lichBevel{.251, .995, .012, .039}, lichBevel{.124, 1.255, .023, 0})
		lichBlade(staff, side, lichMetal, lichBrass, lichIvory,
			lichBevel{.108, .572, .017, 0}, lichBevel{.257, .693, .006, .045},
			lichBevel{.333, .861, -.02, .03}, lichBevel{.375, 1.005, -.05, 0})
		staff.rod(lichBronze, at(.01, .562, -.02), at(.079, .804, -.157), .039, .028, sides)
		staff.rod(lichBrass, at(.079, .804, -.157), at(.014, 1.146, -.061), .028, .002, sides)
		lichGem(&parts[lichStaffGem], at(.245, .805, .052), .037, .076, .032, 4, lichViolet, lichPurple, lichIce)
		carveLichWing(parts, j, side)
	}
	lichGem(&parts[lichHood], v3(0, .419, .253), .063, .115, .041, 4, lichBronze, lichBrass, gold)
	lichGem(&parts[lichEyes], v3(0, .419, .288), .034, .071, .023, 4, lichViolet, lichPurple, lichIce)
	lichGem(&parts[lichTabard], v3(0, -.385, .062), .055, .122, .026, 4, lichDeepTeal, lichTeal, lichIce)
	parts[lichStaff].rod(lichBrass, v3(.03, -.87, -.015), v3(.025, -1.13, -.018), .078, 0, sides)
}

// The lights and the outer blades use exactly the same tip coordinates.
func lichQuillTip(row, i int) lichBevel {
	f := float32(i) / 3
	if row == 0 {
		return lichBevel{.50 + .78*f, 1.07 - .86*f*f, -.38 - .16*f, 0}
	}
	return lichBevel{1.22 - .57*f, -.12 - 1.11*f, -.61 - .20*f, 0}
}

// The leading vanes arch over a second, trailing fan. Each half is built
// in its own shoulder frame so it can fold back without mirroring normals.
func carveLichWing(parts *[lichParts]sculpture, j int, side float32) {
	for row := range 2 {
		b := &parts[lichPinionLeft+j+2*row]
		light := &parts[lichPinionLightLeft+j+2*row]
		for i := range 4 {
			f := float32(i) / 3
			tip := lichQuillTip(row, i)
			x, y, z := tip.x, tip.y, tip.z
			root := lichBevel{0, 0, 0, 0}
			knee := lichBevel{.39*x + .066, .39*y + .16, z * .29, .137}
			fold := lichBevel{.72*x + .094, .63*y + .145, z * .60, .139 - .022*f}
			hook := lichBevel{.88*x + .068, .82*y + .094, z * .84, .069}
			lichBlade(b, side, 0x141329, 0x3c315d, 0x826b9b, root, knee, fold, hook, tip)
			// A channel on each face keeps the vane visible when viewed from behind.
			for _, face := range []float32{-1, 1} {
				point := func(p lichBevel) point3 { return v3(side*p.x, p.y, p.z+face*(p.width*.54+.006)) }
				a, m, h, d := point(knee), point(fold), point(hook), point(tip)
				light.rod(0x235c75, a, m, .006, .018, 4)
				light.rod(0x57c6cb, m, h, .023, .017, 4)
				light.rod(0x9ffff0, h, d, .017, .001, 4)
				// Split chevron across the bevel.
				n := rl.Vector3Normalize(v3(m.Y-a.Y, a.X-m.X, 0))
				for _, sign := range []float32{-1, 1} {
					q := rl.Vector3Add(lichMix3(m, a, .24), rl.Vector3Scale(n, .074*sign))
					q.Z -= .038 * face
					light.rod(lichDeepTeal, m, q, .014, .006, 4)
				}
			}
		}
	}
}

func lichWingMatrix(p lichGesture, t, side float32, row int) rl.Matrix {
	lag := float32(row)
	beat := kingSin(t*2.35 - .76*lag + .18*side)
	open := .34*p.ward + .37*p.fury + .29*p.force
	width := .81 + .37*open + .035*beat
	height := .89 + .19*open + .035*beat
	yaw := side * (.29 - .30*open + .075*beat + .04*lag)
	lift := side * (.076*beat + .28*open - .065 - .075*lag + .07*p.windX*side)
	m := rl.MatrixMultiply(rl.MatrixScale(width, height, 1), rl.MatrixRotateZ(-lift))
	return rl.MatrixMultiply(m, jointAt(v3(side*.245, .19, -.205), yaw, 0))
}

// Short trails stay attached to the sockets and feathers. All positions are
// reconstructed from the same interpolated pose, including after a teleport.
func (g *lichSpellMesh) lichPlumes(rig lichRigPose, t float32) {
	p := rig.gesture
	tint := arrivalTint(0x66ecf5, 0xd780ff, p.fury)
	hood := rl.MatrixMultiply(rig.hood, rig.root)
	back := rl.MatrixMultiply(rig.body, rig.root)
	staff := rl.MatrixMultiply(rig.staff, rig.root)
	g.glow(jointPoint(staff, 0, lichStaffGemHeight, .012), .39, .53, .42+.14*kingSin(t*4.3), 0xbb8cff)
	g.glow(jointPoint(back, 0, -.095, .49), .30, .39, .39+.17*p.force, tint)
	for _, side := range []float32{-1, 1} {
		var flame [9]point3
		for i := range flame {
			u := float32(i) / 8
			curl := kingSin(7*u - 6*t + side)
			flame[i] = jointPoint(hood, side*(.08+.36*u), .245+.16*u*u+.058*curl*u, .33-.43*u*u)
		}
		g.glow(flame[0], .094, .061, .69, lichFXMint)
		g.stroke(flame[:], .029, .59, lichFXMint, true)
		for row := range 2 {
			wing := rl.MatrixMultiply(lichWingMatrix(p, t, side, row), back)
			for j := range 4 {
				tip := lichQuillTip(row, j)
				clock := t*3.6 - float32(4*row+j)*.89 + side*.31
				pulse := .5 + .5*kingSin(clock)
				heat := (.36 + .18*p.ward + .19*p.fury + .24*p.force) * (.44 + .56*pulse)
				at := jointPoint(wing, side*tip.x, tip.y, tip.z)
				g.glow(at, .15, .20, .79*heat, tint)
				// Soft wisps curl away from the back, leaving the space
				// between the hands and the player clear for spell cues.
				for i := range flame {
					u := float32(i) / 8
					bend := kingSin(6*u - 1.6*clock)
					x := side*(.074*u+.048*bend*u) - .18*u*p.windX
					y := u*(.145+.28*heat) + .07*u*kingSin(clock-4*u)
					z := -u * (.20 + .14*heat + .12*p.windZ)
					flame[i] = jointPoint(wing, side*tip.x+x, tip.y+y, tip.z+z)
				}
				g.stroke(flame[:], .03+.042*heat, .8*heat, tint, true)
			}
		}
	}
}
