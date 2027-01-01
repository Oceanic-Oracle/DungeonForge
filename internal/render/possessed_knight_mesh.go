package render

// The eclipse badge repeats once on the belt, scabbardless guard and back.
// Blackened plum steel, oxidised brass and torn oxblood cloth are deliberately
// quieter than Morgrave's crown and the cyan outlines of a shield-bearing ally.
const (
	knTorso = iota
	knHelm
	knVisor
	knPauldron
	knThigh
	knShin
	knUpper
	knFore
	knFoot
	knHand
	knBlade
	knRune
	knParts
)
const (
	knIron  = 0x343546
	knPlane = 0x535363
	knEdge  = 0x92909b
	knBrass = 0xb08a58
	knBlack = 0x252531
	knWine  = 0x7d3445
	knFold  = 0x50293d
	knEmber = 0xffa45c
)

func carveKnight(voxel bool) []carving {
	parts := make([]carving, knParts)
	for i := range parts {
		parts[i].voxel = voxel
	}
	n := 8
	if voxel {
		n = 4
	}
	b := &parts[knTorso]
	// Bevelled, fluted cuirass above individually lapped waist lames.
	b.form(knBlack, point3{}, section{-.50, .20, .14, 0}, section{-.24, .24, .14, 0}, section{.08, .32, .19, 0}, section{.18, .25, .14, 0})
	b.form(knIron, point3{}, section{-.23, .22, .15, 0}, section{.02, .34, .22, .014}, section{.12, .33, .18, 0}, section{.19, .18, .13, 0})
	for i := 0; i < 3; i++ {
		y := -.43 + float32(i)*.08
		r := .235 + .013*float32(i)
		b.form(knPlane, point3{}, section{y, r + .018, .161, 0}, section{y + .024, r + .021, .18, 0}, section{y + .095, r, .155, 0})
	}
	// Rear split cloak hangs clear of the backs of the knees. Profile is torn, not rectangular.
	for _, k := range []float32{-1, 1} {
		b.sheet(knPlane, v3(k*.04, .17, .148), v3(k*.30, .093, .132), v3(k*.27, -.06, .165), v3(k*.02, -.20, .197))
		b.spine(knEdge, .013, v3(k*.27, .10, .138), v3(k*.15, .038, .211), v3(0, -.158, .205))
		b.sheet(knWine, v3(k*.01, -.40, .168), v3(k*.162, -.39, .14), v3(k*.21, -.79, .235), v3(k*.057, -.92, .261))
		b.sheet(knFold, v3(k*.01, -.40, .168), v3(k*.057, -.92, .261), v3(k*.015, -.81, .247), v3(0, -.61, .205))
		b.spine(knBrass, .011, v3(k*.147, -.40, .152), v3(k*.19, -.76, .233))
		b.sheet(knWine, v3(0, .15, -.14), v3(k*.29, .13, -.11), v3(k*.37, -.70, -.31), v3(k*.22, -.92, -.34))
		b.sheet(knFold, v3(0, .15, -.14), v3(k*.22, -.92, -.34), v3(k*.08, -1.02, -.36), v3(k*.025, -.58, -.31))
		b.spine(knBrass, .014, v3(k*.25, .11, -.13), v3(k*.30, -.40, -.266), v3(k*.342, -.68, -.316))
		b.spine(knBrass, .016, v3(0, -.13, -.235), v3(k*.081, -.26, -.27), v3(0, -.36, -.279))
	}
	b.form(knBrass, point3{}, section{-.407, .26, .18, 0}, section{-.377, .257, .18, 0})
	b.form(knPlane, point3{}, section{.139, .182, .15, 0}, section{.202, .202, .16, -.02}, section{.224, .17, .126, -.018})
	// Enamel eclipse clasp, three raised studs and a ridged kite-shaped bezel.
	b.rod(knBrass, v3(0, .045, .214), v3(0, .045, .237), .078, .069, n)
	b.rod(knWine, v3(0, .045, .238), v3(0, .045, .248), .053, .040, n)
	b.spine(knBrass, .011, v3(-.055, .084, .238), v3(-.018, .102, .247), v3(.025, .079, .247))
	for _, x := range []float32{-.14, 0, .14} {
		b.rod(knBrass, v3(x, -.38, .139), v3(x, -.38, .185), .019, .021, n)
	}
	b = &parts[knHelm]
	b.form(knIron, point3{}, section{-.18, .111, .121, .023}, section{-.098, .174, .179, .023}, section{.063, .190, .174, .012}, section{.168, .148, .142, -.006}, section{.235, .035, .067, -.018})
	// Split visor with a pointed bevor, raised nasal, and a narrow glowing slit.
	for _, k := range []float32{-1, 1} {
		b.sheet(knPlane, v3(.013*k, -.015, .203), v3(.176*k, .031, .083), v3(.154*k, -.083, .112), v3(.016*k, -.161, .173))
		b.sheet(knEdge, v3(.009*k, .048, .207), v3(.166*k, .071, .104), v3(.18*k, .051, .083), v3(.01*k, .031, .216))
		b.spine(knBrass, .012, v3(0, .23, -.025), v3(.043*k, .168, .113), v3(.01*k, .056, .195))
		b.rod(knPlane, v3(.116*k, .051, -.091), v3(.14*k, .131, -.19), .041, .033, n)
		b.rod(knBrass, v3(.14*k, .131, -.19), v3(.108*k, .25, -.239), .032, .005, n)
	}
	b.rod(knBrass, v3(0, .063, .20), v3(0, -.116, .196), .021, .009, n)
	if voxel {
		// Rectangular voxel sections have a flat front face, not the sloping
		// z contour of the 3D helmet. Mount the visor on that actual surface.
		for _, k := range []float32{-1, 1} {
			b.sheet(knPlane, v3(.013*k, -.004, .219), v3(.163*k, .015, .208), v3(.147*k, -.095, .203), v3(.018*k, -.157, .195))
			b.spine(knEdge, .014, v3(.012*k, .056, .221), v3(.10*k, .066, .213), v3(.165*k, .074, .202))
		}
	}
	b = &parts[knVisor]
	for _, k := range []float32{-1, 1} {
		if voxel {
			b.spine(knEmber, .019, v3(.022*k, .023, .228), v3(.097*k, .038, .22), v3(.157*k, .048, .213))
		} else {
			b.spine(knEmber, .018, v3(.025*k, .017, .202), v3(.10*k, .03, .159), v3(.155*k, .041, .108))
		}
	}
	b = &parts[knPauldron]
	for j := 0; j < 3; j++ {
		y := -.17 + .085*float32(j)
		f := 1 - .14*float32(j)
		b.form(knPlane, point3{}, section{y, .214 * f, .20 * f, 0}, section{y + .024, .219 * f, .205 * f, 0}, section{y + .097, .175 * f, .159 * f, 0})
		b.form(knBrass, point3{}, section{y + .004, .219 * f, .204 * f, 0}, section{y + .019, .222 * f, .207 * f, 0})
	}
	b.form(knIron, point3{}, section{.081, .162, .148, 0}, section{.14, .135, .11, 0}, section{.181, .065, .052, 0})
	// Overlapping plackarts on articulated joints. Middle bands are worn steel;
	// no tiny decorative rivets around a circumference that won't read in play.
	for i, w := range map[int]float32{knUpper: .10, knFore: .108, knThigh: .146, knShin: .126} {
		b = &parts[i]
		b.form(knBlack, point3{}, section{-.075, w * .73, w * .79, 0}, section{.43, w * .82, w * .84, 0}, section{1.07, w * .6, w * .70, 0})
		b.form(knPlane, point3{}, section{.12, w * .86, w * .91, 0}, section{.22, w * 1.14, w * 1.12, 0}, section{.68, w, w * .96, 0}, section{.83, w * .78, w * .76, 0})
		b.form(knBrass, point3{}, section{.23, w * 1.15, w * 1.13, 0}, section{.266, w * 1.15, w * 1.12, 0})
		b.spine(knEdge, .014, v3(0, .26, w*1.13), v3(0, .49, w*1.12), v3(0, .76, w*.85))
	}
	b = &parts[knFoot]
	b.form(knBlack, point3{}, section{0, .109, .212, .08}, section{.042, .118, .218, .079}, section{.136, .111, .153, .045}, section{.217, .088, .097, 0})
	for i := 0; i < 3; i++ {
		z := float32(i)*.052 + .035
		y := .144 - float32(i)*.025
		b.form(knPlane, v3(0, y, z), section{0, .112, .085, 0}, section{.027, .105, .082, 0}, section{.044, .088, .053, 0})
	}
	b = &parts[knHand]
	b.form(knBlack, point3{}, section{-.077, .063, .073, 0}, section{.066, .071, .078, 0})
	for j := 0; j < 3; j++ {
		y := float32(j)*.046 - .068
		b.form(knPlane, point3{}, section{y, .081, .082, .003}, section{y + .021, .081, .084, .003}, section{y + .036, .074, .078, .003})
	}
	b = &parts[knBlade]
	b.rod(knFold, v3(0, -.263, 0), v3(0, .239, 0), .044, .046, n)
	for j := 0; j < 7; j++ {
		y := float32(j)*.064 - .24
		b.rod(knBrass, v3(0, y, 0), v3(0, y+.016, 0), .047, .048, n)
	}
	b.rod(knPlane, v3(0, -.372, 0), v3(0, -.297, 0), .042, .086, n)
	b.rod(knBrass, v3(0, -.297, 0), v3(0, -.235, 0), .087, .041, n)
	// An original leaf-point longsword: diamond grind with a full-width bevel
	// on both faces and a gated ricasso. The tip is the true contact endpoint.
	for _, k := range []float32{-1, 1} {
		for _, f := range []float32{-1, 1} {
			a := v3(0, .236, .043*f)
			v := v3(k*.09, .25, 0)
			d := v3(k*.115, .462, 0)
			m := v3(0, .48, .054*f)
			b.sheet(knEdge, a, v, d, m)
			c := uint32(0xc9d1d1)
			if k*f < 0 {
				c = 0x7c899b
			}
			b.sheet(c, m, d, v3(k*.071, 1.39, 0), v3(0, 1.405, .033*f))
			b.sheet(c, v3(0, 1.405, .033*f), v3(k*.071, 1.39, 0), v3(0, 1.64, 0), v3(0, 1.64, 0))
		}
		b.rod(knBrass, v3(0, .22, 0), v3(k*.174, .208, 0), .066, .048, n)
		b.rod(knPlane, v3(k*.174, .208, 0), v3(k*.294, .295, -.006), .05, .03, n)
		b.rod(knBrass, v3(k*.294, .295, -.006), v3(k*.309, .351, 0), .03, .007, n)
	}
	b = &parts[knRune]
	for _, f := range []float32{-1, 1} {
		b.spine(knBrass, .012, v3(0, .33, .052*f), v3(.028, .434, .056*f), v3(0, .519, .055*f), v3(-.028, .434, .056*f), v3(0, .33, .052*f))
	}
	return parts
}
