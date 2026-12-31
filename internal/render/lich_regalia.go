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
	for _, side := range []float32{-1, 1} {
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
		// Chains drape from the clasp to the edges of the collar.
		link := func(f float32) point3 { return at(.11+.33*f, -.098+.36*f-.098*kingSin(math.Pi*f), .46-.18*f*f) }
		for i := range 7 {
			u := float32(i) / 7
			mantle.rod(lichBrass, link(u), link(u+1./7), .010, .007, 4)
			if i%2 == 1 {
				lichGem(mantle, link(u), .015, .021, .014, 4, lichBronze, lichBrass, gold)
			}
		}
	}
	lichGem(&parts[lichHood], v3(0, .419, .253), .063, .115, .041, 4, lichBronze, lichBrass, gold)
	lichGem(&parts[lichEyes], v3(0, .419, .288), .034, .071, .023, 4, lichViolet, lichPurple, lichIce)
	lichGem(&parts[lichTabard], v3(0, -.385, .062), .055, .122, .026, 4, lichDeepTeal, lichTeal, lichIce)
	carveLichTablet(&parts[lichTablet], &parts[lichTabletRune])
	parts[lichStaff].rod(lichBrass, v3(.03, -.87, -.015), v3(.025, -1.13, -.018), .078, 0, sides)
}

// A chipped stone tablet with a seal cut into both faces.
func carveLichTablet(b, light *sculpture) {
	type edge struct{ x, y float32 }
	border := [...]edge{{-.119, .24}, {.026, .344}, {.128, .221}, {.116, -.152}, {.03, -.21}, {-.105, -.145}, {-.132, .022}}
	for _, sign := range []float32{-1, 1} {
		for i, a := range border {
			d := border[(i+1)%len(border)]
			x, y := v3(a.x, a.y, 0), v3(d.x, d.y, 0)
			u, v := v3(a.x*.83, a.y*.86, .062*sign), v3(d.x*.83, d.y*.86, .062*sign)
			c := uint32(0x47405c)
			if i == 0 || i == 1 || i == 4 {
				c = lichBronze
			}
			b.sheet(c, x, y, v, u)
			b.face(0x211c33, u, v, v3(0, .039, .068*sign))
			b.face(0x211c33, v, u, v3(0, .039, .068*sign))
		}
		glyph := func(x, y float32) point3 { return v3(x, y, .072*sign) }
		path := [...]point3{glyph(0, -.116), glyph(0, .182), glyph(-.065, .093), glyph(0, .015), glyph(.067, .093), glyph(0, .182)}
		for j := 1; j < len(path); j++ {
			light.rod(lichTeal, path[j-1], path[j], .014, .011, 4)
		}
		b.rod(lichBrass, glyph(-.084, -.116), glyph(.089, -.116), .011, .010, 4)
	}
	lichGem(b, v3(.013, -.27, 0), .074, .054, .041, 4, lichMetal, lichBronze, lichBrass)
	light.rod(lichTeal, v3(.013, -.267, 0), v3(.01, -.14, 0), .008, .013, 4)
}

// Each pair rises independently as its phase begins. Keep the stones
// behind the caster's hands and clear of the overhead health bar.
func lichTabletPose(rig lichRigPose, t float32, index int) (rl.Matrix, float32) {
	g := rig.gesture
	side := float32(2*(index%2) - 1)
	row := float32(index / 2)
	strength := g.ward
	if index >= 2 {
		strength = g.fury
	}
	wave := t*2.35 + float32(index)*1.84
	width := 1.00 + .26*row + .10*kingSin(wave*.63) + .25*g.force
	y := 1.97 - .80*row + .14*kingSin(wave) + .08*side + .17*g.force
	z := -.39 - .16*kingCos(wave*.63) - .15*row
	at := v3(side*width*strength, y*strength, z)
	scale := (1.03 - .17*row) * strength
	m := rl.MatrixMultiply(rl.MatrixScale(scale, scale, scale), rl.MatrixRotateZ(.16*kingSin(wave)))
	m = rl.MatrixMultiply(m, jointAt(at, .49*kingSin(wave*.7), .14*kingCos(wave)))
	return rl.MatrixMultiply(m, rig.root), strength
}

// Only the eyes, staff, pendant and actual seals emit light.
func (g *lichSpellMesh) lichSoulFire(rig lichRigPose, t float32) {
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
	}
	for i := range 4 {
		m, power := lichTabletPose(rig, t, i)
		if power <= .01 {
			continue
		}
		at := jointPoint(m, 0, .03, .075)
		g.glow(at, .21, .38, .48*power, tint)
		var thread [9]point3
		for j := range thread {
			u := float32(j) / 8
			a := t*4 + float32(i)*2.71 - u*6
			thread[j] = jointPoint(m, .1*u*kingSin(a), -.26-u*.55, .08*u*kingCos(a))
		}
		g.stroke(thread[:], .053, .64*power, tint, true)
	}
}
