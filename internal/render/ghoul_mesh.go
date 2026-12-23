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
	ghClaws
	ghParts
)

// A starved, hunched corpse. The ribs follow the curve of the chest and the
// mandible hinges behind the upper fangs. The arm and leg pieces are unit length.
func carveGhoul(voxel bool) []carving {
	parts := make([]carving, ghParts)
	for i := range parts {
		parts[i].voxel = voxel
	}
	const (
		hide   = 0x887f7e
		pale   = 0xb9ac98
		crease = 0x544238
		tendon = 0x80423c
		wound  = 0x571e24
		bone   = 0xe6cf9e
		tooth  = 0xffefc6
		dark   = 0x211920
		rag    = 0x682f32
		strap  = 0x432a24
		iron   = 0x665c50
	)
	b := &parts[ghChest]
	b.form(hide, point3{}, section{-.08, .13, .115, 0}, section{.1, .105, .108, -.02}, section{.22, .16, .15, -.035}, section{.4, .226, .194, -.03}, section{.5, .205, .165, -.026}, section{.59, .135, .11, -.028}, section{.62, .06, .05, 0})
	b.rod(crease, v3(0, .15, -.15), v3(0, .57, -.16), .045, .04, 6)
	for i := range 7 {
		y := .15 + .073*float32(i)
		f := animSin(float32(i) * .45)
		z := -.152 - .067*f
		b.rod(pale, v3(0, y, z+.03), v3(0, y+.045, z-.055*f), .045, .018, 5)
	}
	for _, k := range []float32{-1, 1} {
		// Prominent scapulae and collarbones, with a sunken gap below each.
		b.form(pale, v3(k*.141, .405, -.11), section{-.18, .02, .025, 0}, section{.03, .084, .085, -.028}, section{.117, .05, .046, 0})
		b.spine(pale, .026, v3(0, .39, .154), v3(.13*k, .44, .121), v3(.224*k, .47, .03))
		b.spine(tendon, .017, v3(k*.1, .125, .065), v3(k*.115, .24, .1), v3(k*.18, .41, .109))
		for j := range 4 {
			f := float32(j)
			y := .171 + .058*f
			x := (.15 + .022*f) * k
			z := .096 + .018*f
			b.spine(crease, .024, v3(x, y+.045, 0), v3(.71*x, y, z*.81), v3(.032*k, y+.025, z))
			b.spine(pale, .022, v3(x, y+.066, 0), v3(.72*x, y+.022, z*.85), v3(.028*k, y+.046, z))
		}
	}
	b = &parts[ghPelvis]
	b.form(rag, point3{}, section{-.165, .185, .126, -.045}, section{0, .17, .13, 0}, section{.065, .125, .115, 0})
	b.form(strap, point3{}, section{-.036, .183, .143, 0}, section{.036, .159, .129, 0})
	b.box(iron, v3(.042, 0, .135), .078, .065, .028)
	for i := range 9 {
		a := float64(i) * .698
		u, v := radial(a), radial(a+.69)
		cloth := uint32(rag)
		if i%2 == 1 {
			cloth = 0x8c4640
		}
		b.sheet(cloth, v3(u.X*.177, -.02, u.Z*.14), v3(v.X*.177, -.02, v.Z*.14), v3(v.X*.227, -.128, v.Z*.18-.05), v3(u.X*.219, -.19-.045*float32(i%3), u.Z*.19-.07))
	}
	b = &parts[ghHead]
	b.form(hide, point3{}, section{-.078, .127, .123, .03}, section{.032, .18, .173, .005}, section{.135, .19, .177, -.026}, section{.224, .144, .139, -.04}, section{.261, .065, .067, -.051})
	// Receding gums, sunken sockets and swept-back ears.
	b.form(wound, point3{}, section{-.086, .15, .087, .134}, section{-.025, .161, .084, .13}, section{.039, .103, .071, .111})
	b.rod(crease, v3(0, .082, .14), v3(0, .003, .218), .043, .038, 5)
	for _, k := range []float32{-1, 1} {
		b.rod(hide, v3(k*.14, .072, -.02), v3(k*.275, .189, -.206), .065, .004, 5)
		b.rod(tendon, v3(k*.16, .071, .012), v3(k*.247, .154, -.148), .039, .006, 5)
		b.rod(dark, v3(k*.046, .06, .153), v3(k*.137, .099, .108), .057, .05, 6)
		b.spine(hide, .033, v3(k*.021, .111, .17), v3(k*.079, .146, .15), v3(k*.157, .144, .082))
		b.spine(pale, .034, v3(k*.154, .05, .084), v3(k*.143, .007, .155), v3(k*.102, -.043, .183))
		b.rod(tendon, v3(k*.131, .102, .106), v3(k*.062, .23, .033), .013, .003, 4)
		b.rod(crease, v3(k*.017, .011, .237), v3(k*.024, .043, .202), .012, .003, 5)
		parts[ghEyes].rod(0xf34b13, v3(k*.071, .068, .201), v3(k*.099, .079, .192), .019, .022, 7)
		parts[ghEyes].rod(0xffbe61, v3(k*.085, .056, .216), v3(k*.085, .088, .213), .006, .004, 5)
	}
	b.spine(tendon, .011, v3(-.14, .136, .096), v3(-.087, .209, .081), v3(-.025, .248, .007))
	b = &parts[ghJaw]
	b.form(wound, point3{}, section{-.074, .116, .094, .12}, section{-.029, .154, .123, .119}, section{0, .138, .119, .118})
	b.form(hide, point3{}, section{-.103, .075, .061, .14}, section{-.064, .131, .105, .127}, section{-.028, .153, .117, .102})
	for _, k := range []float32{-1, 1} {
		b.rod(hide, v3(k*.131, .035, .01), v3(k*.112, -.066, .182), .04, .029, 6)
	}
	for j := -4; j <= 4; j++ {
		x := float32(j) * .032
		z := .223 - 3.4*x*x
		fang := .046 + .009*float32(j%3)
		if j == 3 || j == -3 {
			fang = .11
		}
		parts[ghHead].rod(tooth, v3(x, -.063, z), v3(.93*x, -.063-fang, z+.013), .018, .003, 5)
		b.rod(bone, v3(x, -.029, z+.01), v3(x*.95, .022, z+.027), .015, .002, 5)
	}
	b = &parts[ghThigh]
	b.form(hide, point3{}, section{-.06, .101, .1, 0}, section{.31, .11, .115, 0}, section{.83, .077, .081, 0}, section{1.1, .066, .066, 0})
	b.rod(tendon, v3(.069, .16, .06), v3(.028, .86, .06), .033, .013, 5)
	b = &parts[ghShin]
	b.form(crease, point3{}, section{-.06, .068, .071, 0}, section{.26, .084, .08, 0}, section{.78, .044, .046, 0}, section{1.05, .049, .043, 0})
	b.rod(pale, v3(0, .04, .045), v3(0, .96, .04), .046, .019, 6)
	b = &parts[ghFoot]
	b.form(hide, point3{}, section{-.074, .084, .144, .062}, section{-.008, .079, .114, .05}, section{.06, .051, .056, 0})
	for j := -1; j <= 1; j++ {
		x := float32(j) * .054
		b.rod(bone, v3(x, -.038, .132), v3(1.3*x, -.076, .259), .032, .005, 5)
	}
	b = &parts[ghUpper]
	b.form(hide, point3{}, section{-.14, .065, .068, 0}, section{.063, .107, .116, 0}, section{.32, .08, .092, 0}, section{.79, .059, .063, 0}, section{1.08, .063, .071, 0})
	b.rod(tendon, v3(.04, .18, .08), v3(.013, .86, .04), .028, .018, 6)
	b.form(strap, point3{}, section{.35, .088, .094, 0}, section{.44, .086, .093, 0})
	b.form(iron, point3{}, section{.465, .082, .086, 0}, section{.51, .079, .084, 0})
	b = &parts[ghFore]
	b.form(hide, point3{}, section{-.076, .061, .066, 0}, section{.26, .083, .086, 0}, section{.8, .047, .052, 0}, section{1.04, .052, .054, 0})
	b.rod(pale, v3(-.052, 0, .043), v3(-.014, .96, .048), .026, .012, 6)
	b.form(iron, point3{}, section{.69, .062, .067, 0}, section{.83, .06, .063, 0})
	b.form(strap, point3{}, section{.72, .064, .071, 0}, section{.8, .063, .066, 0})
	b = &parts[ghClaws]
	b.form(hide, point3{}, section{-.052, .094, .064, .077}, section{.007, .102, .09, .062}, section{.049, .079, .071, .041})
	for j := -2; j <= 2; j++ {
		x := float32(j) * .045
		z := .236 - 6*x*x
		a, m, tip := v3(x*.78, 0, .084), v3(x*1.35, .025, z), v3(x*1.49, -.072, z+.099)
		b.rod(pale, a, m, .026, .021, 5)
		b.rod(bone, m, tip, .023, .005, 5)
		b.rod(crease, tip, v3(tip.X, -.125, tip.Z+.01), .01, .001, 4)
	}
	return parts
}
