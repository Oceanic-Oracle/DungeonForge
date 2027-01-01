package render

// The widow's dorsal mark borrows the pointed-arch language of the crypt:
// a tarnished copper lancet, an ember diamond and ivory rim, not a flat icon.
const (
	spAbdomen = iota
	spThorax
	spEyes
	spFemur
	spTibia
	spTarsus
	spFang
	spParts
)

func carveSpider(voxel bool) []carving {
	parts := make([]carving, spParts)
	for i := range parts {
		parts[i].voxel = voxel
	}
	const (
		shell  = 0x43354e
		plate  = 0x725469
		rim    = 0xbb8b77
		joint  = 0x332832
		bronze = 0xad7458
		ivory  = 0xe1c7a6
		mark   = 0xd66a48
		amber  = 0xfada89
		velvet = 0x5e3d50
	)
	n := 7
	if voxel {
		n = 4
	}
	b := &parts[spAbdomen]
	b.form(shell, point3{}, section{-.22, .13, .27, .005}, section{-.13, .31, .43, -.01}, section{.08, .41, .53, -.05}, section{.23, .33, .41, -.09}, section{.30, .16, .22, -.085})
	for _, s := range []float32{-1, 1} {
		// Back-plates catch a rim light on both sides in a top-down view.
		for i := range 3 {
			z := float32(i)*.19 - .30
			x := (.36 - .04*float32(i%2)) * s
			b.rod(plate, v3(x*.58, .238, z-.09), v3(x, .122, z+.025), .075, .048, n)
			b.rod(rim, v3(x, .129, z+.02), v3(x*1.065, .024, z+.09), .021, .009, n)
		}
		b.spine(bronze, .025, v3(0, .29, -.39), v3(s*.14, .302, -.23), v3(s*.13, .305, -.06), v3(0, .30, .15))
		b.rod(velvet, v3(s*.10, -.04, -.40), v3(s*.12, -.12, -.57), .085, .04, n)
		b.rod(ivory, v3(s*.12, -.11, -.54), v3(s*.11, -.14, -.59), .035, .012, n)
	}
	b.sheet(mark, v3(0, .316, -.28), v3(.078, .316, -.12), v3(0, .317, .055), v3(-.078, .316, -.12))
	b.rod(amber, v3(0, .318, -.21), v3(0, .320, -.09), .018, .006, n)
	b = &parts[spThorax]
	b.form(velvet, point3{}, section{-.20, .15, .23, 0}, section{-.09, .27, .34, .02}, section{.09, .315, .35, .006}, section{.19, .25, .25, -.028}, section{.23, .10, .13, -.055})
	for _, s := range []float32{-1, 1} {
		b.rod(plate, v3(s*.17, .08, .28), v3(s*.13, .165, .05), .10, .072, n)
		b.rod(bronze, v3(s*.19, .12, .27), v3(s*.22, .15, .10), .026, .018, n)
		for i := range 4 {
			z := float32(i)*.114 - .20
			b.rod(joint, v3(s*.19, .03, z), v3(s*.31, -.015, z), .075, .063, n)
		}
		// Pedipalps are short and forward, distinctly separate from the eight legs.
		b.rod(plate, v3(s*.18, -.045, .24), v3(s*.31, -.12, .39), .057, .042, n)
		b.rod(rim, v3(s*.31, -.12, .39), v3(s*.28, -.15, .49), .042, .016, n)
		for i := range 3 {
			x := s * (.057 + float32(i)*.068)
			z := .335 - .026*float32(i)
			y := .075 + .031*float32(i)
			radius := .042 - float32(i)*.006
			b.rod(joint, v3(x, y-.01, z-.03), v3(x, y+.012, z+.013), radius*1.4, radius*1.26, n)
			parts[spEyes].rod(amber, v3(x, y+.006, z+.008), v3(x, y+.017, z+.035), radius, .65*radius, n)
		}
	}
	b = &parts[spFemur]
	b.rod(joint, v3(0, 0, 0), v3(0, .16, 0), .079, .077, n)
	b.rod(plate, v3(0, .10, 0), v3(0, .85, 0), .082, .051, n)
	b.rod(bronze, v3(0, .71, 0), v3(0, .83, 0), .061, .059, n)
	b.rod(shell, v3(0, .82, 0), v3(0, 1.04, 0), .06, .046, n)
	b = &parts[spTibia]
	b.rod(rim, v3(0, -.045, 0), v3(0, .14, 0), .061, .063, n)
	b.rod(velvet, v3(0, .13, 0), v3(0, .96, 0), .063, .041, n)
	b.rod(bronze, v3(0, .66, 0), v3(0, .75, 0), .052, .049, n)
	b.rod(plate, v3(0, .93, 0), v3(0, 1.025, 0), .045, .042, n)
	b = &parts[spTarsus]
	b.rod(joint, v3(0, 0, 0), v3(0, .62, 0), .045, .037, n)
	b.rod(ivory, v3(0, .61, 0), v3(0, 1, 0), .038, .009, n)
	b = &parts[spFang]
	b.rod(joint, v3(0, 0, 0), v3(0, -.07, .10), .080, .074, n)
	b.rod(bronze, v3(0, -.05, .07), v3(0, -.11, .16), .070, .051, n)
	b.rod(ivory, v3(0, -.11, .16), v3(0, -.20, .17), .053, .035, n)
	b.rod(ivory, v3(0, -.20, .17), v3(0, -.255, .115), .036, .006, n)
	return parts
}
