package render

const kingBlade = 2.58 // Reach from the centre of the two-handed grip.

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
		steel    = 0x7e2032
		black    = 0x190f21
		silver   = 0xd78165
		brass    = 0xf5b75a
		darkGold = 0xab6739
		bone     = 0xffdd88
		ice      = 0x68eeff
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
		plate(steel, -.38+.21*t, .34, .37+.092*t, .32+t*.045)
		plate(silver, -.48+.21*t, .028, .375+.092*t, .322+t*.045)
	}
	plate(darkGold, -.49, .1, .46, .38)
	plate(brass, .45, .12, .48, .39)
	// Split breastplate and a skirt of overlapping, chipped tassets.
	for _, x := range []float32{-1, 1} {
		for i := 0; i < 3; i++ {
			y := .31 - float32(i)*.19
			rod(silver, v3((.46+y*.34)*x, y, .3), v3(.085*x, y-.17, .48), .038, .014)
			y = -.56 - float32(i)*.14
			b.box(steel, v3(.32*x, y, .34), .44, .19, .15)
			b.box(darkGold, v3(.32*x, y-.072, .42), .43, .04, .03)
		}
	}
	rod(black, v3(-.5, .4, .32), v3(-.23, -.03, .47), .064, .015)
	seal(v3(0, .17, .5), .18, brass)
	b = &parts[helm]
	plate(black, 0, .71, .323, .33)
	plate(steel, .16, .38, .36, .37)
	rod(steel, v3(0, .27, -.04), v3(0, .53, -.31), .29, .018)
	for _, x := range []float32{-1, 1} {
		rod(silver, v3(0, .025, .424), v3(.35*x, .15, .22), .04, .064)
		rod(steel, v3(.3*x, .09, .18), v3(.23*x, -.41, .15), .116, .025)
		// Closed, beaked visor with a recessed slit.
		b.sheet(steel, v3(0, -.12, .47), v3(x*.32, -.02, .27), v3(x*.24, -.29, .23), v3(0, -.45, .36))
		rod(darkGold, v3(.33*x, .05, .06), v3(.51*x, .45, -.45), .074, .008)
	}
	rod(brass, v3(0, .25, .36), v3(0, -.18, .48), .046, .012)
	b = &parts[skullFace]
	for _, x := range []float32{-1, 1} {
		rod(bone, v3(.03*x, -.068, .428), v3(.28*x, .012, .327), .043, .022)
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
	rod(brass, point3{}, v3(0, .62, -.26), .118, .008)
	rod(steel, v3(0, .035, .09), v3(0, .46, -.13), .068, .009)
	b = &parts[parade]
	for i := 0; i < 3; i++ {
		t := float32(i)
		plate(steel, .13*t, .32, .49-.07*t, .54-.05*t)
		plate(darkGold, .13*t-.088, .039, .5-.07*t, .55-.05*t)
	}
	for i := -1; i <= 1; i++ {
		z := float32(i) * .27
		rod(steel, v3(.19, .26, z), v3(.72-z*z*2, .65-z*z*5, z-.36), .155, .009)
		rod(silver, v3(.28, .29, z+.08), v3(.72-z*z*2, .65-z*z*5, z-.36), .033, .008)
	}
	rod(black, v3(.39, .37, .13), v3(.47, .1, .25), .056, .023)
	rod(black, v3(.47, .1, .25), v3(.32, .02, .45), .025, .049)
	for _, z := range []float32{-1, 1} {
		seal(v3(0, .056, z*.55), .11, brass)
	}
	b = &parts[vambrace]
	plate(black, 0, 1, .145, .15)
	for i := 0; i < 3; i++ {
		y := float32(i)*.29 - .28
		plate(steel, y, .42, .202, .212)
		plate(darkGold, y-.134, .028, .202, .212)
	}
	plate(darkGold, .41, .13, .21, .21)
	b = &parts[gauntlet]
	plate(black, 0, .32, .177, .17)
	for i := -1; i <= 1; i++ {
		plate(steel, float32(i)*.093, .079, .186, .181)
	}
	b = &parts[bootPlate]
	plate(black, .15, .3, .223, .261)
	for i := 0; i < 4; i++ {
		a := float32(i)
		b.box(steel, v3(0, .19-.022*a, .12*a), .42, .23-.016*a, .145)
	}
	b = &parts[mantle]
	fold := func(j int) (point3, point3) {
		x := (float32(j) - 4.5) * .18
		z := .103*float32(j%2) + .32*x*x
		h := 1.76 - .36*x*x - .057*float32(j%3)
		return v3(x, 0, z), v3(x*1.66, -h, z-.65)
	}
	for i := 0; i < 9; i++ {
		a, l := fold(i)
		d, r := fold(i + 1)
		c := []uint32{0x500d29, 0x330f27}[i%2]
		// Split each fold below the shoulders into separate streamers.
		split := v3((l.X+r.X)*.43, -.57-.15*float32(i%3), (l.Z+r.Z)*.27)
		if voxel {
			r.Y += .19 * float32(i%4)
			l.Y = r.Y
			b.sheet(c, a, d, r, l)
		} else {
			b.sheet(c, a, d, split, split)
			b.sheet(c, a, split, l, l)
			r.X -= .12
			r.Y += .11 + .18*float32(i%3)
			b.sheet(c, d, r, split, split)
		}
		if i == 0 || i == 8 {
			rod(darkGold, a, l, .037, .012)
		}
	}
	seal(v3(0, -.62, -.166), .303, 0xd99054)
	for _, x := range []float32{-1, 1} {
		seal(v3(x*.39, -.08, -.06), .085, brass)
	}
	b = &parts[sword]
	rod(black, v3(0, -.49, 0), v3(0, .36, 0), .073, .075)
	rod(brass, v3(0, -.57, 0), v3(0, -.41, 0), .07, .124)
	for _, x := range []float32{-1, 1} {
		rod(brass, v3(0, .32, 0), v3(x*.6, .48, 0), .136, .074)
		rod(silver, v3(x*.6, .48, 0), v3(x*.67, .72, 0), .089, .01)
		seal(v3(0, .32, x*.125), .109, brass)
	}
	var prev [4]point3
	for i, p := range [][2]float32{{.37, .21}, {.57, .28}, {1.31, .219}, {1.34, .105}, {1.42, .218}, {2.15, .18}, {kingBlade, 0}} {
		y, w := p[0], p[1]
		left := float32(-.193)
		if i == 6 {
			left = 0
		}
		ring := [4]point3{v3(left, y, 0), v3(0, y, .07), v3(w, y, 0), v3(0, y, -.07)}
		if i > 0 {
			for j, c := range []uint32{0x55607a, 0xd5d9de, 0xacc5cf, 0x41536d} {
				k := (j + 1) % 4
				b.sheet(c, prev[j], prev[k], ring[k], ring[j])
			}
		}
		prev = ring
	}
	for _, z := range []float32{-1, 1} {
		rod(ice, v3(0, .53, .071*z), v3(0, 1.89, .071*z), .038, .013)
		for i := 0; i < 3; i++ {
			y := .72 + .32*float32(i)
			for _, x := range []float32{-1, 1} {
				rod(ice, v3(0, y, .077*z), v3(x*.14, y+.14, .042*z), .024, .012)
			}
		}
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
			case 0x500d29, 0x330f27:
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
