package render

// Local +Z is forward. Each moving piece has its own pivot. The blade
// follows +Y from the grip, with a diamond section and a notched edge.
const (
	cuirass = iota
	helm
	skullFace
	diadem
	crownPoint
	parade
	vambrace
	gauntlet
	bootPlate
	mantle
	sword
	fissure
	reliquary
	soul
	kingParts
)

func forgeKing(voxel bool) [kingParts]sculpture {
	var parts [kingParts]sculpture
	const (
		steel    = 0x536481
		black    = 0x20243b
		silver   = 0xaabbd0
		brass    = 0xe6ac54
		darkGold = 0x996234
		bone     = 0xedd3a3
		ice      = 0x56ffff
	)
	n := 12
	if voxel {
		n = 4
	}
	b := &parts[cuirass]
	plate := func(c uint32, y, h, x, z float32) {
		if voxel {
			b.box(c, v3(0, y, 0), 2*x, h, 2*z)
			return
		}
		b.loft(c, point3{}, n, section{y - h*.5, x * .84, z * .8, 0}, section{y - h*.23, x, z, 0}, section{y + h*.29, x, z, 0}, section{y + h*.5, x * .76, z * .72, 0})
	}
	rod := func(c uint32, a, d point3, r, t float32) { b.rod(c, a, d, r, t, min(n, 7)) }
	// Three descending tines converge at the seal.
	seal := func(p point3, u float32, c uint32) {
		at := func(x, y float32) point3 { return v3(p.X+x*u, p.Y+y*u, p.Z) }
		for _, x := range []float32{-1, 1} {
			rod(c, at(x, .65), at(.8*x, -.23), .16*u, .12*u)
			rod(c, at(.8*x, -.23), at(0, -.8), .12*u, .16*u)
		}
		rod(c, at(0, 1.1), at(0, -1.3), .19*u, .09*u)
	}
	plate(black, 0, 1.19, .47, .35)
	for i := 0; i < 4; i++ {
		t := float32(i)
		plate(steel, -.38+.21*t, .34, .48+.055*t, .36+t*.032)
		plate(silver, -.48+.21*t, .049, .485+.055*t, .362+t*.032)
	}
	plate(darkGold, -.49, .14, .56, .42)
	plate(brass, .45, .12, .48, .39)
	seal(v3(0, .17, .47), .19, brass)
	b = &parts[helm]
	plate(black, 0, .68, .346, .34)
	plate(steel, .16, .38, .38, .37)
	for _, x := range []float32{-1, 1} {
		rod(silver, v3(0, .04, .39), v3(.33*x, .13, .21), .046, .075)
		rod(steel, v3(.31*x, .09, .19), v3(.29*x, -.31, .24), .108, .049)
		for i := 0; i < 3; i++ {
			b.box(darkGold, v3(x*.35, -.065*float32(i), .13), .04, .024, .18)
		}
	}
	rod(brass, v3(0, .19, .36), v3(.035, -.16, .405), .064, .018)
	b = &parts[skullFace]
	for _, x := range []float32{-1, 1} {
		rod(bone, v3(.214*x, -.11, .304), v3(.1*x, -.245, .34), .075, .046)
		rod(ice, v3(.065*x, -.026, .357), v3(.216*x, .014, .327), .036, .052)
		for i := 1; i <= 3; i++ {
			b.box(bone, v3(.04*x*float32(i), -.27, .343), .032, .094, .06)
		}
	}
	b = &parts[diadem]
	for i := 0; i < n; i++ {
		point := func(j int, y float32) point3 {
			u := radial(float64(j) * 6.28318530718 / float64(n))
			return v3(u.X*.395, y, u.Z*.395)
		}
		rod(darkGold, point(i, .259), point(i+1, .259), .082, .082)
		rod(brass, point(i, .331), point(i+1, .331), .046, .046)
	}
	b = &parts[crownPoint]
	rod(brass, point3{}, v3(.048, .66, -.13), .122, .046)
	rod(darkGold, v3(-.052, .38, -.068), v3(-.041, .69, -.105), .043, .009)
	rod(ice, v3(0, .02, 0), v3(0, .1, 0), .06, .023)
	b = &parts[parade]
	for i := 0; i < 3; i++ {
		t := float32(i)
		plate(steel, .13*t, .32, .49-.07*t, .54-.05*t)
		plate(brass, .13*t-.088, .07, .5-.07*t, .55-.05*t)
	}
	for i := -2; i <= 2; i++ {
		x := float32(i) * .143
		rod(brass, v3(x, .26, 0), v3(x*1.35, .61-x*x*3, -.08), .088, .018)
	}
	for _, z := range []float32{-1, 1} {
		seal(v3(0, .056, z*.55), .11, brass)
	}
	b = &parts[vambrace]
	plate(black, 0, 1, .145, .15)
	for i := 0; i < 3; i++ {
		y := float32(i)*.29 - .28
		plate(steel, y, .42, .202, .212)
		plate(silver, y-.134, .058, .202, .212)
	}
	plate(darkGold, .41, .13, .21, .21)
	b = &parts[gauntlet]
	plate(black, 0, .32, .177, .17)
	for i := -1; i <= 1; i++ {
		plate(silver, float32(i)*.093, .079, .186, .181)
	}
	b = &parts[bootPlate]
	plate(black, .15, .3, .223, .261)
	for i := 0; i < 4; i++ {
		a := float32(i)
		b.box(steel, v3(0, .19-.022*a, .12*a), .42, .23-.016*a, .145)
	}
	b = &parts[mantle]
	fold := func(j int) (point3, point3) {
		x := (float32(j) - 4.5) * .14
		z := .041*float32(j%2) + .32*x*x
		h := 1.52 - .82*x*x - .076*float32(j%3)
		return v3(x, 0, z), v3(x*1.14, -h, z-.22)
	}
	for i := 0; i < 9; i++ {
		a, l := fold(i)
		d, r := fold(i + 1)
		b.sheet([]uint32{0xb11c39, 0x78142f}[(i+4)%2], a, d, r, l)
		rod(darkGold, l, r, .023, .021)
	}
	seal(v3(0, -.62, -.166), .303, 0xd99054)
	for _, x := range []float32{-1, 1} {
		seal(v3(x*.39, -.08, -.06), .085, brass)
	}
	b = &parts[sword]
	rod(black, v3(0, -.49, 0), v3(0, .36, 0), .073, .075)
	rod(brass, v3(0, -.57, 0), v3(0, -.41, 0), .07, .124)
	for _, x := range []float32{-1, 1} {
		rod(brass, v3(0, .32, 0), v3(x*.49, .48, 0), .117, .05)
		seal(v3(0, .32, x*.125), .109, brass)
	}
	var prev [4]point3
	for i, p := range [][2]float32{{.37, .17}, {.57, .232}, {1.31, .19}, {1.34, .105}, {1.42, .183}, {1.89, .16}, {2.23, 0}} {
		y, w := p[0], p[1]
		left := float32(-.17)
		if i == 6 {
			left = 0
		}
		ring := [4]point3{v3(left, y, 0), v3(0, y, .07), v3(w, y, 0), v3(0, y, -.07)}
		if i > 0 {
			for j, c := range []uint32{steel, silver, silver, steel} {
				k := (j + 1) % 4
				b.sheet(c, prev[j], prev[k], ring[k], ring[j])
			}
		}
		prev = ring
	}
	for _, z := range []float32{-1, 1} {
		rod(ice, v3(0, .53, .071*z), v3(0, 1.78, .071*z), .024, .006)
	}
	b = &parts[fissure]
	for _, z := range []float32{-1, 1} {
		a := v3(.29, .36, .399*z)
		for _, p := range []point3{v3(.1, .17, .46*z), v3(.21, .08, .425*z), v3(-.12, -.36, .374*z)} {
			rod(ice, a, p, .022, .009)
			a = p
		}
	}
	b = &parts[reliquary]
	plate(0x514561, .15, .3, .674, .674)
	plate(brass, .3, .078, .592, .592)
	for _, x := range []float32{-1, 1} {
		rod(0x817590, v3(x*.206, .28, 0), v3(x*.415, 1.21, .04), .308, .179)
		rod(darkGold, v3(x*.415, 1.19, .04), v3(x*.45, 1.28, .04), .2, .191)
		seal(v3(0, .697, x*.313), .26, brass)
	}
	b = &parts[soul]
	rod(0xe56aff, v3(0, .39, 0), v3(0, 1.19, 0), .079, .226)
	rod(0xffccff, v3(0, 1.19, 0), v3(0, 1.54, 0), .226, .016)
	// The four UV strips hold blued steel, brass, cloth and bone.
	for i := range parts {
		m := &parts[i]
		for j := 0; j < len(m.vertices)/3; j++ {
			c := m.paint[4*j:]
			tint := uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2])
			strip := float32(0)
			switch tint {
			case brass, darkGold, 0xd99054:
				strip = 1
			case 0xb11c39, 0x78142f:
				strip = 2
			case bone:
				strip = 3
			}
			v := m.vertices[3*j:]
			m.texcoords[j*2] = (strip + .5 + .31*v[0] + .13*v[2]) / 4
			m.texcoords[j*2+1] = .55*v[1] + .23*v[2]
		}
	}
	return parts
}
