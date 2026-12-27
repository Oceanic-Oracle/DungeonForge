package render

const (
	ghChest = iota
	ghPelvis
	ghHead
	ghJaw
	ghEyes
	ghThigh
	ghShin
	ghFoot
	ghUpper
	ghFore
	ghLeftClaw
	ghRightClaw
	ghParts
)

// The cranium, ribs and knuckles catch the light even from the overhead camera.
// Keep the lower jaw in hinge space and the four long bones at unit length.
func carveGhoul(voxel bool) []carving {
	parts := make([]carving, ghParts)
	for i := range parts {
		parts[i].voxel = voxel
	}
	const (
		skin    = 0x88969a
		pale    = 0xc3c5b3
		shadow  = 0x475161
		bruise  = 0x503847
		gum     = 0x8e3037
		maw     = 0x230f1b
		socket  = 0x191521
		hair    = 0x252031
		lock    = 0x473043
		ivory   = 0xe7c896
		tooth   = 0xffedc1
		horn    = 0x946753
		rag     = 0x812234
		hem     = 0xcb4737
		leather = 0x422329
		metal   = 0x504048
		brass   = 0xbb7840
	)
	b := &parts[ghChest]
	b.form(shadow, point3{}, section{-.06, .147, .125, 0}, section{.11, .129, .113, -.035},
		section{.28, .208, .17, -.045}, section{.43, .258, .204, -.035}, section{.57, .197, .161, -.02},
		section{.65, .113, .101, .006})
	b.form(skin, v3(0, .45, .012), section{-.16, .175, .124, 0}, section{.012, .27, .165, 0},
		section{.12, .213, .163, 0}, section{.16, .13, .142, 0})
	b.rod(skin, v3(0, .45, .05), v3(0, .535, .265), .154, .119, 8)
	for _, k := range []float32{-1, 1} {
		// Barrel chest, raised shoulder blades and a pinched waist.
		b.rod(skin, v3(.12*k, .24, -.1), v3(.178*k, .53, -.113), .066, .116, 7)
		b.rod(pale, v3(.145*k, .35, -.15), v3(.208*k, .572, -.14), .024, .065, 6)
		b.rod(skin, v3(.105*k, .09, .04), v3(.194*k, .384, .062), .035, .063, 6)
		b.spine(pale, .034, v3(0, .397, .167), v3(.126*k, .458, .153), v3(.25*k, .483, .049))
		for j := range 3 {
			f := float32(j)
			x, y, z := k*(.17+.028*f), .186+.07*f, .11+.024*f
			b.spine(pale, .023, v3(x, y+.058, -.012), v3(.72*x, y, z*.75), v3(.033*k, y+.028, z))
		}
		// A ragged mantle framing the exposed row of vertebrae.
		for j := range 4 {
			f := float32(j)
			b.rod(hair, v3(k*(.07+.039*f), .558, -.018), v3(k*(.105+.064*f), .684-.044*f, -.34+.041*f), .088-.008*f, .004, 5)
			b.rod(lock, v3(k*(.09+.04*f), .52, -.077), v3(k*(.127+.068*f), .589-.083*f, -.297+.031*f), .061, .003, 5)
		}
	}
	for i := range 6 {
		f := float32(i)
		y, z := .156+.083*f, -.14-.08*animSin(.49*f)
		b.rod(bruise, v3(0, y, z+.04), v3(0, y+.05, z-.036), .078, .049, 6)
		b.rod(ivory, v3(0, y+.036, z-.018), v3(0, y+.073-.006*f, z-.091-.031*f), .047+.004*f, .006, 5)
	}
	b = &parts[ghPelvis]
	b.form(leather, point3{}, section{-.165, .185, .136, -.045}, section{0, .19, .145, 0}, section{.085, .133, .118, 0})
	for i := range 11 {
		a := float64(i) * .5712
		u, v := radial(a), radial(a+.586)
		c := uint32(rag)
		if i%3 == 1 {
			c = 0x621f30
		}
		length := .179 + .057*float32((i*5)%4)
		b.sheet(c, v3(u.X*.187, .008, u.Z*.15), v3(v.X*.187, .008, v.Z*.15),
			v3(v.X*.254, -.17, v.Z*.212-.044), v3(u.X*.239, -length, u.Z*.208-.09))
	}
	b.form(rag, point3{}, section{-.091, .203, .163, 0}, section{.008, .197, .158, 0}, section{.059, .164, .138, 0})
	b.spine(hem, .018, v3(-.171, .03, .04), v3(-.08, .003, .148), v3(.09, -.049, .146), v3(.186, -.067, .055))
	b.box(brass, v3(.038, -.02, .166), .102, .084, .024)
	b.box(leather, v3(.038, -.02, .183), .059, .045, .016)

	b = &parts[ghHead]
	b.form(skin, point3{}, section{-.084, .136, .121, .006}, section{.026, .18, .157, .012},
		section{.134, .198, .18, -.012}, section{.218, .156, .157, -.025}, section{.261, .087, .107, -.055})
	// Swept-back locks break up the round skull in profile.
	b.form(hair, v3(0, .159, -.09), section{-.126, .161, .125, 0}, section{.044, .186, .156, -.015}, section{.106, .12, .119, .018})
	for j := -3; j <= 3; j++ {
		x := float32(j) * .052
		y := .234 - 2.85*x*x
		c := uint32(hair)
		if j%2 != 0 {
			c = lock
		}
		b.rod(c, v3(x, y, .012), v3(1.38*x-.037, y+.096+.027*float32(j%2), -.299+2*x*x), .065, .002, 5)
	}
	b.form(maw, point3{}, section{-.115, .121, .067, .067}, section{-.055, .167, .115, .112}, section{.045, .121, .092, .09})
	b.form(gum, point3{}, section{-.058, .152, .113, .141}, section{-.017, .154, .114, .14}, section{.036, .081, .085, .13})
	b.rod(pale, v3(0, .127, .155), v3(0, .023, .236), .035, .056, 6)
	for _, k := range []float32{-1, 1} {
		b.rod(socket, v3(.017*k, .011, .269), v3(.027*k, .05, .237), .017, .005, 5)
		b.rod(shadow, v3(.145*k, .016, -.008), v3(.24*k, .091, -.223), .069, .004, 5)
		b.rod(bruise, v3(.156*k, .025, .022), v3(.228*k, .068, -.155), .043, .002, 5)
		// The dark sockets extend beyond the emissive slits in both modes.
		b.rod(socket, v3(.05*k, .056, .162), v3(.149*k, .099, .106), .061, .044, 7)
		b.rod(pale, v3(.018*k, .101, .195), v3(.154*k, .175, .106), .039, .05, 6)
		b.rod(skin, v3(.105*k, .153, .117), v3(.196*k, .172, -.023), .046, .014, 5)
		b.rod(pale, v3(.171*k, .062, .105), v3(.104*k, -.006, .216), .047, .026, 6)
		b.rod(bruise, v3(.134*k, -.034, .174), v3(.185*k, .023, .074), .026, .012, 5)
		eye := &parts[ghEyes]
		eye.rod(0xe62806, v3(.041*k, .055, .216), v3(.081*k, .066, .203), .007, .031, 6)
		eye.rod(0xff420b, v3(.081*k, .066, .203), v3(.137*k, .107, .166), .03, .002, 6)
		eye.rod(0xffce52, v3(.08*k, .041, .231), v3(.083*k, .087, .228), .01, .008, 5)
	}
	// A split scar over one eye.
	b.spine(gum, .009, v3(-.124, .21, .078), v3(-.091, .143, .191), v3(-.103, .126, .192))
	b.rod(gum, v3(-.078, .044, .213), v3(-.068, -.004, .226), .009, .004, 4)
	b = &parts[ghJaw]
	b.form(shadow, point3{}, section{-.141, .077, .074, .146}, section{-.106, .126, .1, .151}, section{-.058, .141, .105, .136})
	b.form(gum, point3{}, section{-.078, .134, .096, .149}, section{-.044, .143, .112, .135})
	b.form(maw, point3{}, section{-.049, .128, .106, .114}, section{-.04, .123, .1, .114})
	b.rod(0xbc414b, v3(0, -.046, .041), v3(0, -.038, .175), .063, .039, 6)
	for _, k := range []float32{-1, 1} {
		b.rod(skin, v3(.128*k, .048, -.02), v3(.112*k, -.096, .161), .049, .037, 6)
		b.rod(pale, v3(.122*k, -.091, .154), v3(.009*k, -.127, .212), .027, .026, 5)
	}
	for i, length := range []float32{.057, .139, .04, .069, .047, .067, .055, .126, .068} {
		x := float32(i-4) * .033
		z := .251 - 4.1*x*x
		r := float32(.019)
		if length > .1 {
			r = .028
			z += .011
		}
		parts[ghHead].rod(tooth, v3(x, -.034, z), v3(x*.85, -.039-length, z+.019), r, .002, 5)
		if i != 8 {
			x += .016
			z = .247 - 3.7*x*x
			b.rod(ivory, v3(x, -.064, z), v3(x*1.19, -.023+.016*float32(i%3), z+.015), .017, .002, 5)
		}
	}

	b = &parts[ghThigh]
	b.form(skin, point3{}, section{-.06, .105, .093, 0}, section{.29, .129, .128, .008},
		section{.79, .084, .089, .003}, section{1.13, .073, .076, 0})
	b.rod(pale, v3(0, .24, .099), v3(0, .8, .075), .044, .014, 5)
	b.form(bruise, point3{}, section{.74, .096, .095, 0}, section{.96, .086, .091, .003})
	b = &parts[ghShin]
	b.form(shadow, point3{}, section{-.1, .081, .085, 0}, section{.28, .094, .096, -.024},
		section{.76, .049, .053, -.012}, section{1.08, .061, .061, 0})
	b.rod(pale, v3(0, -.024, .061), v3(0, .286, .061), .064, .035, 6)
	b.rod(skin, v3(0, .204, .057), v3(0, .94, .037), .041, .023, 6)
	b.form(leather, point3{}, section{.56, .078, .08, -.009}, section{.91, .073, .074, 0})
	for i := range 3 {
		y := .57 + .119*float32(i)
		b.form(horn, point3{}, section{y, .08, .083, -.006}, section{y + .03, .079, .082, -.006})
	}
	b = &parts[ghFoot]
	b.form(shadow, point3{}, section{-.081, .102, .148, .06}, section{-.016, .092, .124, .041}, section{.073, .056, .064, 0})
	for j := -1; j <= 1; j++ {
		x := float32(j) * .065
		b.rod(skin, v3(x*.79, -.039, .083), v3(x, -.043, .193), .042, .036, 6)
		b.rod(ivory, v3(x, -.03, .174), v3(1.33*x, -.079, .278-6*x*x), .03, .003, 5)
	}

	b = &parts[ghUpper]
	b.form(skin, point3{}, section{-.233, .083, .082, 0}, section{.018, .149, .156, -.009},
		section{.284, .132, .128, 0}, section{.73, .087, .091, 0}, section{1.121, .079, .078, 0})
	b.rod(pale, v3(0, -.125, .082), v3(0, .345, .083), .069, .037, 6)
	b.rod(shadow, v3(0, .125, -.092), v3(0, .977, -.058), .072, .029, 6)
	b.form(leather, point3{}, section{.357, .135, .128, 0}, section{.496, .119, .12, 0})
	b.form(rag, point3{}, section{.387, .134, .13, 0}, section{.45, .131, .129, 0})
	b.rod(bruise, v3(-.097, .226, .099), v3(.035, .066, .144), .017, .004, 5)
	b.rod(gum, v3(-.066, .287, .118), v3(.056, .101, .133), .012, .003, 5)
	b = &parts[ghFore]
	b.form(shadow, point3{}, section{-.115, .072, .074, 0}, section{.22, .116, .115, -.014},
		section{.72, .068, .069, 0}, section{1.08, .062, .066, 0})
	b.rod(skin, v3(0, .123, .052), v3(0, .912, .029), .068, .028, 6)
	b.rod(pale, v3(0, .22, -.085), v3(0, -.242, -.132), .071, .008, 5)
	b.rod(skin, v3(0, .22, -.082), v3(0, .857, -.044), .068, .023, 6)
	b.form(metal, point3{}, section{.61, .095, .097, 0}, section{.919, .089, .094, 0})
	for _, y := range []float32{.607, .85} {
		b.form(brass, point3{}, section{y, .098, .103, 0}, section{y + .051, .098, .102, 0})
	}
	for i, k := range []float32{-1, 1} {
		b = &parts[ghLeftClaw+i]
		b.form(shadow, point3{}, section{-.062, .106, .09, .079}, section{.004, .122, .118, .068}, section{.069, .086, .092, .054})
		// Four splayed fingers and an opposing thumb, mirrored at the wrist.
		for j := range 5 {
			x := (float32(j) - 1.5) * .064 * k
			z := .26 - 5*x*x
			a, knuckle, nail := v3(x*.76, .011, .073), v3(x*1.14, .037, z-.066), v3(x*1.54, -.008, z+.015)
			tip := ghoulTalon(i, j)
			if j == 4 {
				a, knuckle, nail, tip = v3(-.052*k, 0, .03), v3(-.152*k, -.011, .089), v3(-.196*k, -.063, .138), v3(-.156*k, -.137, .202)
			}
			b.rod(skin, a, knuckle, .04, .033, 6)
			b.rod(pale, knuckle, nail, .036, .026, 5)
			bend := v3(tip.X, tip.Y+.113, tip.Z+.018)
			b.rod(ivory, nail, bend, .032, .022, 5)
			b.rod(tooth, bend, tip, .024, .002, 5)
		}
	}
	return parts
}

// Model-space endpoint shared by the mesh and the slash trail.
func ghoulTalon(hand, finger int) point3 {
	x := (float32(finger) - 1.5) * .064 * float32(hand*2-1)
	return v3(x*1.61, -.167, .351-5*x*x)
}
