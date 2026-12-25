package render

import "math"

// A compact, crownless skeletal archmage. Every rigid piece is sculpted
// once in its own joint frame; torn cloth panels can float independently.
const (
	lichBody = iota
	lichMantle
	lichRibs
	lichInsignia
	lichHood
	lichSkull
	lichJaw
	lichEyes
	lichSleeve
	lichForearm
	lichGrip
	lichClaw
	lichPanelLong
	lichPanelShort
	lichPanelLining
	lichCape
	lichStaff
	lichStaffGem
	lichWisp
	lichWispCore
	lichCrystalBase
	lichCrystalGem
	lichPrisonRib
	lichPrisonRune
	lichPrisonCageRib
	lichParts
)

const (
	lichInk      = 0x141521
	lichLining   = 0x221f31
	lichCloth    = 0x393143
	lichFold     = 0x51445c
	lichFray     = 0x736078
	lichMetal    = 0x514c50
	lichBronze   = 0x9b805b
	lichBrass    = 0xc3a77c
	lichBoneDark = 0x80776b
	lichBone     = 0xc9bca1
	lichIvory    = 0xf0dfbb
	lichViolet   = 0x7758b7
	lichPurple   = 0xb28af0
	lichDeepTeal = 0x268b91
	lichTeal     = 0x77ddd3
	lichIce      = 0xd6fff2
)

func carveLich(voxel bool) [lichParts]sculpture {
	var parts [lichParts]sculpture
	sides, boneSides, folds := 12, 6, 18
	if voxel {
		sides, boneSides, folds = 6, 4, 12
	}
	b := &parts[lichBody]
	rod := func(c uint32, a, d point3, r, w float32) {
		b.rod(c, a, d, r, w, boneSides)
	}
	trace := func(c uint32, r float32, points ...point3) {
		for i := 1; i < len(points); i++ {
			rod(c, points[i-1], points[i], r, r*.76)
		}
	}
	// A ridge with a contrasting bevel; both windings for fabric and
	// narrow metal appliqué rather than invisible one-sided triangles.
	ridge := func(c, accent uint32, a, l, tip, r, spine point3) {
		b.face(c, a, l, spine)
		b.face(accent, l, tip, spine)
		b.face(c, tip, r, spine)
		b.face(accent, r, a, spine)
		b.face(c, spine, l, a)
		b.face(accent, spine, tip, l)
		b.face(c, spine, r, tip)
		b.face(accent, spine, a, r)
	}
	// Pinched waist, dark interior and no legs: the outside silk panels
	// end in free space below the body.
	b.loft(lichLining, point3{}, sides,
		section{-.92, .055, .074, -.07}, section{-.72, .19, .13, -.04},
		section{-.43, .30, .20, -.01}, section{-.20, .24, .17, 0},
		section{.08, .37, .25, 0}, section{.29, .41, .24, -.015},
		section{.43, .205, .17, -.02})
	b.loft(lichMetal, point3{}, sides, section{-.36, .29, .21, 0}, section{-.27, .29, .21, 0})
	b.loft(lichBronze, point3{}, sides, section{-.34, .295, .214, 0}, section{-.322, .298, .216, 0})
	b.box(lichBronze, v3(0, -.31, .224), .13, .11, .047)
	b.box(lichInk, v3(0, -.31, .254), .075, .057, .025)

	// A funeral mantle with alternating raised folds. Broad shoulders,
	// high sewn collar, but no coronet or armor horns.
	b = &parts[lichMantle]
	pt := func(j int, rx, rz, y float32) point3 {
		d := radial(2 * math.Pi * float64(j) / float64(folds))
		if j%2 != 0 {
			rx *= .94
			rz *= .94
		}
		return v3(d.X*rx, y, d.Z*rz)
	}
	for i := 0; i < folds; i++ {
		a, d := pt(i, .20, .16, .43), pt(i+1, .20, .16, .43)
		m, n := pt(i, .46, .32, .24), pt(i+1, .46, .32, .24)
		length := func(j int) float32 {
			return -.105 - .10*float32(j%3) - .07*(1-radial(2*math.Pi*float64(j)/float64(folds)).Z)
		}
		l, r := pt(i, .55, .395, length(i)), pt(i+1, .55, .395, length(i+1))
		c := uint32(lichCloth)
		if i%2 == 0 {
			c = lichFold
		}
		b.sheet(c, a, d, n, m)
		b.sheet(c, m, n, r, l)
		if i%3 == 0 {
			trace(lichFray, .013, a, m, l)
		}
		rod(lichBronze, l, r, .011, .009)
	}
	// Wide collar, two folded fabric points and an ornate clasp are
	// part of the mantle, not a helmet.
	for _, side := range []float32{-1, 1} {
		ridge(lichCloth, lichFold, v3(side*.10, .26, .23), v3(side*.43, .32, .09),
			v3(side*.52, -.13, .24), v3(side*.20, -.25, .26), v3(side*.32, .11, .37))
		trace(lichBronze, .019, v3(side*.10, .26, .246), v3(side*.34, .14, .38), v3(side*.44, -.14, .29))
		rod(lichBrass, v3(side*.13, .35, .14), v3(side*.25, .38, .20), .033, .018)
	}

	// Exposed sternum and ribs nested behind the front clasps. Old bone
	// and shadow break up the broad silhouette at gameplay camera scale.
	b = &parts[lichRibs]
	trace(lichBoneDark, .057, v3(0, -.17, .245), v3(0, .08, .29), v3(0, .29, .24))
	for _, side := range []float32{-1, 1} {
		for j := 0; j < 3; j++ {
			y := .26 - float32(j)*.105
			trace(lichBone, .035, v3(side*.045, y, .305), v3(side*.16, y+.025, .28),
				v3(side*.25, y-.045, .225), v3(side*.22, y-.095, .204))
		}
		trace(lichIvory, .029, v3(side*.12, .31, .24), v3(side*.235, .34, .18), v3(side*.34, .28, .145))
	}
	// Three large stitched glyphs and a spectral central pendant.
	b = &parts[lichInsignia]
	for _, side := range []float32{-1, 1} {
		trace(lichTeal, .014, v3(side*.24, -.36, .24), v3(side*.18, -.43, .263), v3(side*.23, -.50, .249))
		trace(lichPurple, .014, v3(side*.10, -.45, .277), v3(side*.14, -.53, .263), v3(side*.09, -.61, .251))
	}
	trace(lichBronze, .018, v3(0, .068, .420), v3(-.119, -.095, .424), v3(0, -.254, .420), v3(.119, -.095, .424), v3(0, .068, .420))
	lichGem(b, v3(0, -.095, .449), .067, .106, .043, 6, lichDeepTeal, lichTeal, lichIce)

	// Deep open hood. Its crest is simply a pointed sewn piece of fabric
	// swept backwards; there are no horns, jewels or crown above the skull.
	b = &parts[lichHood]
	b.loft(lichInk, v3(0, 0, -.065), sides,
		section{-.05, .205, .145, 0}, section{.20, .247, .17, 0},
		section{.43, .20, .18, 0}, section{.56, .10, .13, -.06},
		section{.59, .018, .035, -.14})
	hoodRings := []struct {
		y, x, z, offset float32
		opening         float64
	}{
		{-.10, .306, .247, -.023, .73}, {.11, .265, .262, -.019, .74},
		{.31, .289, .254, -.011, .59}, {.46, .228, .190, -.025, .39},
		{.56, .125, .108, -.085, .12}, {.595, .022, .038, -.165, 0},
	}
	hoodPoint := func(i, j int) point3 {
		q := hoodRings[j]
		a := q.opening + (2*math.Pi-2*q.opening)*float64(i)/float64(folds)
		d := radial(a)
		return v3(d.X*q.x, q.y, d.Z*q.z+q.offset)
	}
	for i := 0; i < folds; i++ {
		for j := 0; j < len(hoodRings)-1; j++ {
			c := uint32(lichCloth)
			if i%3 == 0 {
				c = lichFold
			}
			if j == 0 {
				c = lichLining
			}
			b.sheet(c, hoodPoint(i, j), hoodPoint(i+1, j), hoodPoint(i+1, j+1), hoodPoint(i, j+1))
		}
	}
	for _, i := range []int{0, folds} {
		points := make([]point3, len(hoodRings))
		for j := range points {
			points[j] = hoodPoint(i, j)
		}
		trace(lichFray, .024, points...)
		trace(lichBronze, .012, points[1:]...)
	}

	// Draw the fabric brow over the upper cranium; leave only the
	// deliberate skeletal face and eye sockets visible in the opening.
	b.sheet(lichLining, v3(-.164, .387, .235), v3(-.072, .447, .228), v3(.072, .447, .228), v3(.164, .387, .235))
	b.sheet(lichCloth, v3(-.164, .387, .235), v3(-.083, .478, .203), v3(.083, .478, .203), v3(.164, .387, .235))

	// Exposed, angular human skull under the open hood. Deep eyes and a
	// narrow jaw with individual teeth read as a lich, never a knight.
	b = &parts[lichSkull]
	b.loft(lichBone, v3(0, 0, .115), sides,
		section{.073, .095, .08, .018}, section{.145, .145, .108, .018},
		section{.25, .183, .157, 0}, section{.36, .166, .148, -.018},
		section{.429, .117, .11, -.035}, section{.465, .045, .045, -.058})
	for _, side := range []float32{-1, 1} {
		b.sheet(lichInk, v3(side*.025, .266, .286), v3(side*.151, .286, .253),
			v3(side*.129, .214, .279), v3(side*.061, .205, .300))
		trace(lichIvory, .023, v3(side*.023, .270, .289), v3(side*.115, .300, .269), v3(side*.156, .283, .239))
		ridge(lichBone, lichBoneDark, v3(side*.097, .191, .282), v3(side*.175, .182, .216),
			v3(side*.117, .103, .213), v3(side*.055, .133, .284), v3(side*.122, .16, .294))
	}
	b.sheet(lichInk, v3(0, .216, .302), v3(-.037, .157, .298), v3(.037, .157, .298), v3(0, .194, .31))
	b.box(lichInk, v3(0, .105, .241), .160, .038, .033)
	for j := -3; j <= 3; j++ {
		x := float32(j) * .022
		b.box(lichBone, v3(x, .122, .267-.26*x*x), .016, .028, .031)
	}

	// Separate lower mandible pivots down during the darker incantations.
	b = &parts[lichJaw]
	for _, side := range []float32{-1, 1} {
		trace(lichBone, .032, v3(side*.128, .161, .123), v3(side*.13, .064, .172),
			v3(side*.099, .035, .235), v3(side*.035, .029, .267), v3(0, .034, .276))
	}
	for j := -3; j <= 3; j++ {
		x := float32(j) * .022
		b.box(lichBone, v3(x, .064, .268-.35*x*x), .016, .023, .027)
	}
	b = &parts[lichEyes]
	for _, side := range []float32{-1, 1} {
		rod(lichDeepTeal, v3(side*.053, .232, .306), v3(side*.125, .258, .279), .019, .011)
		rod(lichTeal, v3(side*.058, .235, .318), v3(side*.109, .253, .300), .011, .007)
		rod(lichIce, v3(side*.063, .236, .321), v3(side*.084, .244, .315), .006, .004)
	}

	// Upper sleeves taper down to torn cuffs. Separate bone forearms and
	// hands make contact with the staff and gesture toward enemies.
	b = &parts[lichSleeve]
	b.loft(lichCloth, point3{}, sides, section{-.03, .156, .148, 0},
		section{.16, .18, .16, 0}, section{.56, .137, .128, 0}, section{.84, .142, .14, 0},
		section{.96, .18, .153, 0})
	b.loft(lichBronze, point3{}, sides, section{.78, .145, .133, 0}, section{.815, .151, .138, 0})
	for _, side := range []float32{-1, 1} {
		b.sheet(lichFold, v3(side*.11, .40, .106), v3(side*.17, .78, .074), v3(side*.19, 1.15, -.03), v3(side*.06, .91, .126))
		trace(lichFray, .012, v3(side*.082, .16, .139), v3(side*.094, .57, .134), v3(side*.12, .83, .129))
	}
	b = &parts[lichForearm]
	for _, side := range []float32{-1, 1} {
		rod(lichBoneDark, v3(side*.043, -.02, .006), v3(side*.038, .95, .004), .048, .027)
		rod(lichBone, v3(side*.044, .08, .025), v3(side*.029, .93, .026), .033, .022)
	}
	b.loft(lichMetal, point3{}, boneSides, section{.70, .092, .074, 0}, section{.88, .087, .069, 0})
	b.loft(lichBronze, point3{}, boneSides, section{.71, .097, .077, 0}, section{.745, .101, .081, 0})
	b = &parts[lichGrip]
	b.loft(lichBone, point3{}, boneSides, section{-.11, .063, .062, .012}, section{.005, .092, .09, 0}, section{.10, .067, .071, .01})
	for j := 0; j < 4; j++ {
		y := -.07 + float32(j)*.042
		trace(lichIvory, .016, v3(-.07, y, -.01), v3(-.075, y, .078), v3(.002, y, .104), v3(.062, y, .050))
	}
	trace(lichBone, .022, v3(.063, -.065, -.025), v3(.086, .024, .065), v3(.036, .081, .085))
	b = &parts[lichClaw]
	b.loft(lichBone, point3{}, boneSides, section{-.065, .061, .077, .035}, section{.014, .085, .09, .052}, section{.055, .055, .073, .065})
	for j := -2; j <= 2; j++ {
		x := float32(j) * .041
		l := .22 - .014*float32(j*j)
		knuckle := v3(x*1.35, .015, .125)
		tip := v3(x*1.7, -.05, l+.12)
		trace(lichIvory, .017, v3(x*.85, .013, .081), knuckle, v3(x*1.65, .006, l+.045), tip)
		rod(lichBoneDark, tip, v3(tip.X*.92, tip.Y-.045, tip.Z+.022), .014, .002)
	}

	// Asymmetric, angular silk panels with pleated ridges and ragged hems.
	for i, part := range []int{lichPanelLong, lichPanelShort, lichPanelLining} {
		b = &parts[part]
		length := []float32{1.04, .86, .97}[i]
		width := []float32{.16, .19, .145}[i]
		for _, side := range []float32{-1, 1} {
			a, l, c := v3(0, 0, .036), v3(0, -.38*length, .13), v3(0, -.76*length, .19)
			edge0, edge1 := v3(side*width, 0, 0), v3(side*width*1.36, -.36*length, .075)
			edge2 := v3(side*width*1.19, -.74*length, .09)
			tip := v3(side*(width*.52+.017), -length*(.90+.07*side), .24+.06*side)
			col := uint32(lichCloth)
			if side < 0 {
				col = lichFold
			}
			if i == 2 {
				col = lichLining
			}
			b.sheet(col, a, edge0, edge1, l)
			b.sheet(col, l, edge1, edge2, c)
			b.face(col, c, edge2, tip)
			b.face(col, tip, edge2, c)
			if i != 2 {
				trace(lichFray, .012, edge0, edge1, edge2, tip)
			}
		}
		if i != 2 {
			trace(lichBronze, .014, v3(0, -.04, .041), v3(0, -.38*length, .141), v3(0, -.70*length, .199))
			trace(lichDeepTeal, .012, v3(-.055, -.55, .16), v3(0, -.63, .202), v3(.055, -.55, .16))
		}
	}

	// A ragged back mantle, deliberately lower than the hood: three
	// panels of layered fabric rather than a knight's solid cape.
	b = &parts[lichCape]
	for j := 0; j < 5; j++ {
		x := float32(j-2) * .19
		length := .98 + .16*float32(j%3)
		a, d := v3(x-.095, .24, -.25), v3(x+.095, .24, -.25)
		m, n := v3(x*1.4-.14, -.38, -.41), v3(x*1.4+.12, -.39, -.42)
		tip := v3(x*1.6-.03, -length, -.59-.07*float32(j%2))
		col := uint32(lichLining)
		if j%2 == 0 {
			col = lichCloth
		}
		b.sheet(col, a, d, n, m)
		b.face(col, m, n, tip)
		b.face(col, tip, n, m)
		trace(lichFray, .014, a, m, tip)
	}

	// Crooked obsidian shaft, antique binding and an open diamond cage
	// around the soul crystal. The staff is held at local (0,0,0).
	b = &parts[lichStaff]
	trace(lichMetal, .051, v3(.03, -.91, -.015), v3(-.023, -.62, .018), v3(.017, -.29, -.02), point3{}, v3(.018, .30, .01), v3(.009, .57, -.005))
	trace(lichInk, .032, v3(.028, -.82, .02), v3(-.024, -.46, .037), v3(.011, -.17, .025), v3(.009, .43, .038))
	for _, y := range []float32{-.73, -.39, -.14, .14, .39, .53} {
		rod(lichBronze, v3(0, y-.035, 0), v3(0, y+.035, 0), .072, .071)
		rod(lichBrass, v3(0, y+.032, 0), v3(0, y+.052, 0), .075, .072)
	}
	for _, side := range []float32{-1, 1} {
		trace(lichBronze, .037, v3(0, .50, .01), v3(side*.20, .67, .015), v3(side*.235, .87, .01), v3(side*.11, 1.11, .01), v3(0, 1.18, -.015))
		trace(lichBrass, .020, v3(side*.08, .60, .036), v3(side*.206, .79, .038), v3(side*.15, 1.02, .029))
		trace(lichMetal, .028, v3(0, .62, -.04), v3(side*.09, .87, -.16), v3(0, 1.13, -.066))
	}
	b = &parts[lichStaffGem]
	lichGem(b, v3(0, lichStaffGemHeight, .012), .113, .227, .101, sides/2, lichViolet, lichPurple, lichIce)

	// Faceted spectral flame tongues follow the animated staff/robes.
	b = &parts[lichWisp]
	lichFlameTongue(b, 1, lichDeepTeal, lichTeal)
	b = &parts[lichWispCore]
	lichFlameTongue(b, .56, lichTeal, lichIce)

	// Physical, breakable obsidian crystal supports. Collision radius
	// is .48 m; the gem itself floats visibly within three clamps.
	b = &parts[lichCrystalBase]
	b.loft(lichInk, point3{}, sides, section{.015, .43, .43, 0}, section{.075, .46, .46, 0}, section{.19, .39, .39, 0}, section{.25, .30, .30, 0})
	b.loft(lichBronze, point3{}, sides, section{.07, .464, .464, 0}, section{.10, .467, .467, 0})
	for j := 0; j < 3; j++ {
		d := radial(float64(j) * 2 * math.Pi / 3)
		a := v3(d.X*.35, .18, d.Z*.35)
		m := v3(d.X*.44, .53, d.Z*.44)
		q := v3(d.X*.25, .82, d.Z*.25)
		trace(lichMetal, .071, a, m, q)
		trace(lichBronze, .028, v3(d.X*.397, .23, d.Z*.397), v3(d.X*.47, .54, d.Z*.47), q)
	}
	b = &parts[lichCrystalGem]
	lichGem(b, v3(0, .90, 0), .28, .68, .25, sides/2, 0x225d72, 0x4ab6bc, 0x8be4dd)
	for j := 0; j < 3; j++ {
		d := radial(float64(j) * 2 * math.Pi / 3)
		trace(lichIce, .016, v3(d.X*.08, .37, d.Z*.08), v3(d.X*.28, .91, d.Z*.25), v3(d.X*.07, 1.48, d.Z*.061))
	}

	// One solid attackable gate is visibly different from the individual
	// curved bones surrounding it. Its actual body stays within the
	// existing .55m collision radius. No crosshatched bars or net.
	b = &parts[lichPrisonRib]
	b.loft(lichBoneDark, point3{}, sides, section{.015, .43, .32, 0}, section{.075, .46, .34, 0}, section{.15, .38, .26, 0})
	for _, side := range []float32{-1, 1} {
		path := []point3{v3(side*.31, .11, -.06), v3(side*.36, .39, -.07), v3(side*.32, .87, .01), v3(side*.24, 1.30, .16), v3(side*.10, 1.68, .34), v3(0, 1.79, .38)}
		for j := 1; j < len(path); j++ {
			r := .117 - .011*float32(j)
			rod(lichBoneDark, path[j-1], path[j], r, r*.90)
			rod(lichBone, lichBoneRidge(path[j-1]), lichBoneRidge(path[j]), r*.67, r*.61)
		}
		rod(lichIvory, path[4], path[5], .075, .037)
		rod(lichBoneDark, v3(side*.31, .86, -.025), v3(side*.115, .84, -.09), .056, .045)
		// Compact knuckles at the base sell one solid, breakable object.
		b.loft(lichBone, v3(side*.30, .10, -.04), boneSides, section{0, .11, .105, 0}, section{.13, .14, .12, 0}, section{.23, .09, .08, 0})
	}
	rod(lichIvory, v3(-.14, 1.62, .31), v3(.14, 1.62, .31), .075, .065)
	// One physical lock plate, rather than a crossbar grid over the
	// hero. Bright rune belongs only to the actual destructible gate.
	b.box(lichMetal, v3(0, .84, -.105), .31, .38, .14)
	b.box(lichBronze, v3(0, .84, -.185), .24, .30, .043)
	b = &parts[lichPrisonRune]
	trace(lichPurple, .028, v3(-.105, .84, -.215), v3(0, .975, -.219), v3(.105, .84, -.215), v3(0, .705, -.219), v3(-.105, .84, -.215))
	rod(lichIce, v3(0, .79, -.23), v3(0, .89, -.23), .033, .020)
	// A single long curved rib, rising from an actual bone socket and
	// curling inward near the top. Repeat this separate sculpture around
	// the captive, without a floor hoop, net, or duplicate target gate.
	b = &parts[lichPrisonCageRib]
	b.loft(lichBoneDark, point3{}, boneSides, section{.012, .12, .12, 0}, section{.07, .15, .13, 0}, section{.17, .094, .084, 0})
	path := []point3{v3(0, .09, -.02), v3(0, .39, -.095), v3(.018, .85, -.055), v3(.026, 1.25, .13), v3(.018, 1.61, .39), v3(.002, 1.83, .64), v3(0, 1.92, .76)}
	for j := 1; j < len(path); j++ {
		r := .105 - .011*float32(j)
		rod(lichBoneDark, path[j-1], path[j], r+.025, r+.014)
		rod(lichBone, lichBoneRidge(path[j-1]), lichBoneRidge(path[j]), r*.82, r*.69)
	}
	rod(lichIvory, path[len(path)-2], path[len(path)-1], .053, .004)

	return parts
}

func lichBoneRidge(a point3) point3 { return v3(a.X-.018, a.Y+.008, a.Z-.025) }

// Faceted double-ended crystal with a clear ridge. The asymmetric upper
// and lower bevels and limited highlight facets remain legible at distance.
func lichGem(b *sculpture, center point3, rx, height, rz float32, n int, dark, lit, edge uint32) {
	n = max(4, n)
	at := func(i int, y, scale float32) point3 {
		d := radial(2 * math.Pi * float64(i) / float64(n))
		return v3(center.X+d.X*rx*scale, center.Y+y, center.Z+d.Z*rz*scale)
	}
	top, bottom := v3(center.X+.08*rx, center.Y+height, center.Z), v3(center.X-.12*rx, center.Y-.83*height, center.Z)
	for i := 0; i < n; i++ {
		a, d := at(i, -.22*height, 1), at(i+1, -.22*height, 1)
		l, r := at(i, .34*height, .78), at(i+1, .34*height, .78)
		c := dark
		if i%3 != 1 {
			c = lit
		}
		b.sheet(c, a, d, r, l)
		b.face(c, bottom, d, a)
		b.face(c, a, d, bottom)
		b.face(edge, l, r, top)
		b.face(edge, top, r, l)
	}
}

// Open pointed silk-like blades with a bent flame centerline. Curved
// silhouettes and tapered bright filaments read as vapor, not crystals
// attached to the robe hem.
func lichFlameTongue(b *sculpture, scale float32, dark, lit uint32) {
	for j := 0; j < 5; j++ {
		a := float64(j) * 2 * math.Pi / 5
		d := radial(a)
		pt := func(y, r, x, z float32) point3 { return v3(scale*(d.X*r+x), scale*y, scale*(d.Z*r+z)) }
		root := pt(-.12, .012, 0, 0)
		m := pt(.02, .092, -.008, 0)
		n := pt(.16, .064, -.033, .015)
		k := pt(.29, .034, .014, -.028)
		tip := pt(.44, 0, .09, -.071)
		c := dark
		if j%2 == 0 {
			c = lit
		}
		b.sheet(c, root, m, n, pt(.11, 0, 0, .02))
		b.sheet(c, m, n, k, pt(.22, 0, -.008, 0))
		b.face(c, n, k, tip)
		b.face(c, tip, k, n)
	}
}
