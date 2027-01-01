package render

// A reliquary turned inside out. The mantle and the casket are detachable
// assemblies with distinct outlines; the underlying rib cage is a separate
// open mesh. Cut bone is chalk, old cortical bone is honey, marrow is dark.
const (
	goRibs = iota
	goHips
	goHead
	goJaw
	goEyes
	goHeart
	goMantle
	goCasket
	goThigh
	goShin
	goBoot
	goHumerus
	goForearm
	goHandLeft
	goHandRight
	goSliver
	goParts
)
const (
	goIvory   = 0xdcc9a4
	goChalk   = 0xf5e7c7
	goUmber   = 0x8c7057
	goCrevice = 0x514142
	goIron    = 0x485258
	goBronze  = 0xad824e
	goGreen   = 0x82c9b0
)

// Short lofts have a faceted bevel in 3D and banded block profiles in voxel.
func goStone(b *carving, c uint32, pos point3, x, y, z float32) {
	b.form(c, pos, section{-y, .55 * x, .56 * z, 0}, section{-.48 * y, x, .94 * z, 0}, section{.53 * y, .96 * x, z, 0}, section{y, .54 * x, .58 * z, 0})
}
func goShaft(b *carving, c uint32, a, z point3, start, end float32) {
	sides := 7
	if b.voxel {
		sides = 4
	}
	b.rod(c, a, z, start, end, sides)
}
func goRib(b *carving, c uint32, side, y, w, depth float32) {
	// The rib leaves a distinct interval of empty air below the preceding rib.
	points := []point3{v3(.11*side, y, -.28), v3(.74*w*side, y+.065, -.20), v3(w*side, y+.02, .08), v3(.84*w*side, y-.085, depth*.81), v3(.19*side, y-.075, depth)}
	for k := 1; k < len(points); k++ {
		goShaft(b, c, points[k-1], points[k], .07-float32(k)*.004, .064-float32(k)*.005)
	}
}
func carveBoneGolem(voxel bool) []carving {
	parts := make([]carving, goParts)
	for i := range parts {
		parts[i].voxel = voxel
	}
	b := &parts[goRibs]
	// Five separate vertebrae with rear neural arches; no solid "shirt".
	for i := range 5 {
		y := float32(i) * .178
		goStone(b, goUmber, v3(0, y, -.22), .15, .095, .15)
		goShaft(b, goIvory, v3(0, y+.016, -.24), v3(0, y+.14, -.46), .112, .045)
		for _, k := range []float32{-1, 1} {
			goShaft(b, goIvory, v3(.07*k, y, -.22), v3(.24*k, y+.045, -.30), .074, .039)
		}
	}
	for i := range 4 {
		w := []float32{.43, .56, .63, .66}[i]
		for _, k := range []float32{-1, 1} {
			goRib(b, []uint32{goUmber, goIvory, goIvory, goChalk}[i], k, .20+float32(i)*.16, w, .30+float32(i)*.022)
		}
	}
	goShaft(b, goIvory, v3(0, .15, .28), v3(0, .72, .36), .065, .10)
	for _, k := range []float32{-1, 1} {
		goShaft(b, goIvory, v3(.06*k, .71, .18), v3(.66*k, .70, .02), .12, .135)
		goStone(b, goUmber, v3(.63*k, .68, .01), .22, .21, .23)
		// Two high scapulae are visible from the overhead camera.
		goShaft(b, goIvory, v3(.57*k, .72, -.12), v3(.27*k, .29, -.32), .153, .076)
	}
	b = &parts[goHips]
	goStone(b, goCrevice, v3(0, 0, -.045), .28, .165, .22)
	for _, k := range []float32{-1, 1} {
		goShaft(b, goIvory, v3(.10*k, -.05, -.10), v3(.43*k, .12, -.16), .14, .20)
		goShaft(b, goUmber, v3(.41*k, .01, -.14), v3(.24*k, -.19, .08), .15, .10)
	}
	b = &parts[goHead]
	// An elongated bison-like cranium, divided brow ridges, sunken sockets,
	// cheek arches, nasal bridge and separate incisors leave a readable skull.
	goStone(b, goIvory, v3(0, .075, -.04), .31, .27, .25)
	for _, k := range []float32{-1, 1} {
		goStone(b, goCrevice, v3(.142*k, .045, .155), .128, .104, .085)
		goShaft(b, goChalk, v3(.035*k, .106, .227), v3(.29*k, .18, .145), .066, .084)
		goShaft(b, goIvory, v3(.26*k, .062, .155), v3(.205*k, -.08, .222), .073, .052)
		goShaft(b, goUmber, v3(.245*k, .10, -.09), v3(.356*k, .175, -.29), .088, .048)
		goShaft(b, goIvory, v3(.356*k, .175, -.29), v3(.324*k, .29, -.44), .048, .008)
	}
	goShaft(b, goChalk, v3(0, .118, .218), v3(0, -.059, .279), .058, .039)
	goStone(b, goIvory, v3(0, -.092, .158), .173, .073, .12)
	for i := -2; i <= 2; i++ {
		x := float32(i) * .059
		goShaft(b, goChalk, v3(x, -.108, .239), v3(x, -.184+.013*abs32(float32(i)), .228), .025, .018)
	}
	b = &parts[goJaw]
	for _, k := range []float32{-1, 1} {
		goShaft(b, goUmber, v3(.21*k, .018, -.015), v3(.158*k, -.125, .19), .065, .055)
	}
	goShaft(b, goIvory, v3(-.158, -.125, .19), v3(.158, -.125, .19), .058, .058)
	b = &parts[goEyes]
	for _, k := range []float32{-1, 1} {
		goStone(b, goGreen, v3(.137*k, .047, .236), .041, .024, .021)
	}
	b = &parts[goHeart]
	goStone(b, 0x346961, v3(0, .444, .034), .135, .19, .12)
	goStone(b, goGreen, v3(0, .477, .12), .071, .11, .053)
	// Three upward blade-like scapulae and brass pins form a tall pauldron.
	b = &parts[goMantle]
	for i := range 3 {
		x, y, z := -.63-float32(i)*.105, .72-float32(i)*.065, .03-float32(i)*.09
		goStone(b, []uint32{goUmber, goIvory, goChalk}[i], v3(x, y, z), .265-float32(i)*.02, .16, .29)
		a := v3(x-.04, y+.07, z-.03)
		bend := v3(x-.095, y+.31, z-.125)
		goShaft(b, goIvory, a, bend, .14, .105)
		goShaft(b, goChalk, bend, v3(x-.056, y+.56-float32(i)*.054, z-.21), .106, .013)
		goStone(b, goBronze, v3(x-.16, y, .18), .055, .052, .044)
	}
	// Broken mantle exposes rough sockets in the remaining clavicle.
	for i := range 2 {
		x := -.58 - float32(i)*.135
		goShaft(&parts[goRibs], goCrevice, v3(x, .79, -.08), v3(x-.05, .89, -.14), .073, .053)
		goStone(&parts[goRibs], goChalk, v3(x-.05, .89, -.14), .044, .023, .044)
	}
	// A shield-shaped ossuary lid, bevelled and split by a crooked dark seam.
	b = &parts[goCasket]
	b.form(goUmber, v3(0, 0, .285), section{.025, .06, .053, 0}, section{.21, .35, .135, .01}, section{.61, .53, .18, .016}, section{.80, .28, .11, -.03})
	for _, k := range []float32{-1, 1} {
		goShaft(b, goIvory, v3(.28*k, .74, .36), v3(.45*k, .58, .395), .067, .083)
		goShaft(b, goIvory, v3(.45*k, .58, .395), v3(.15*k, .20, .43), .083, .042)
	}
	goStone(b, goChalk, v3(0, .53, .446), .168, .171, .071)
	for _, k := range []float32{-1, 1} {
		goStone(b, goCrevice, v3(.076*k, .53, .504), .049, .039, .023)
		goShaft(b, goBronze, v3(.16*k, .65, .45), v3(.31*k, .685, .403), .031, .020)
	}
	for i := range 3 {
		goShaft(b, goIvory, v3(float32(i-1)*.056, .43, .486), v3(float32(i-1)*.048, .347, .464), .032, .023)
	}
	b.spine(goCrevice, .018, v3(.20, .72, .397), v3(.245, .62, .458), v3(.21, .56, .464), v3(.287, .46, .463), v3(.248, .36, .469))
	// The casket is hung diagonally from a separate right-hand clavicular
	// guard. Its swept fin changes the side profile, even viewed from behind.
	goShaft(b, goBronze, v3(.23, .66, .40), v3(.64, .77, .13), .125, .105)
	goStone(b, goUmber, v3(.684, .763, .083), .213, .152, .227)
	goShaft(b, goIvory, v3(.61, .78, .10), v3(.82, .93, -.079), .145, .093)
	goShaft(b, goChalk, v3(.82, .93, -.079), v3(.923, 1.08, -.216), .093, .017)
	goShaft(b, goIvory, v3(.67, .75, .03), v3(.81, .825, -.22), .118, .062)
	goShaft(b, goUmber, v3(.81, .825, -.22), v3(.88, .9, -.35), .062, .018)

	// Long bones are held by darker joint tissue with bulbous epiphyses.
	for _, k := range []int{goThigh, goShin, goHumerus, goForearm} {
		b = &parts[k]
		w := map[int]float32{goThigh: .20, goShin: .155, goHumerus: .157, goForearm: .188}[k]
		goStone(b, goCrevice, v3(0, .045, 0), w*.93, .10, w*.89)
		for j, side := range []float32{-1, 1} {
			s := side * w * .40
			c := []uint32{goUmber, goIvory}[j]
			goShaft(b, c, v3(s, .085, 0), v3(s*.82, .51, -.04), w*(.70+.08*side), w*.52)
			goShaft(b, c, v3(s*.82, .51, -.04), v3(s*1.22, .91, .01), w*.52, w*.86)
			goStone(b, goIvory, v3(s*1.25, .913, .01), w*.73, .10, w*.77)
		}
		goStone(b, goIron, v3(0, .269, -.012), w*1.19, .048, w*.88)
		goStone(b, goBronze, v3(0, .291, -.012), w*1.20, .016, w*.90)
	}
	b = &parts[goBoot]
	goStone(b, goUmber, v3(0, .012, .06), .225, .17, .28)
	for j := -1; j <= 1; j++ {
		x := float32(j) * .123
		goShaft(b, goIvory, v3(x, -.015, .15), v3(x*1.08, -.069, .396-abs32(x)*.27), .083, .063)
	}
	for i, thumbSide := range []float32{1, -1} {
		b = &parts[goHandLeft+i]
		goStone(b, goUmber, v3(0, .034, -.025), .24, .185, .182)
		for j := 0; j < 4; j++ {
			x := float32(j)*.104 - .154
			goStone(b, goIvory, v3(x, -.027, .109), .077, .106, .129)
			goStone(b, goChalk, v3(x, -.007, .205), .063, .06, .056)
		}
		goStone(b, goIvory, v3(.196*thumbSide, .056, -.022), .106, .079, .12)

	}
	b = &parts[goSliver]
	goShaft(b, goChalk, v3(-.04, -.075, -.025), v3(.035, .081, .021), .082, .031)
	return parts
}
