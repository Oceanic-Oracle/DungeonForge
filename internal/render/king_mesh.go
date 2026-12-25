package render

const kingBlade = 2.58    // Reach from the centre of the two-handed grip.
const kingBladeRoot = .37 // Start of the sharpened blade above the guard.

// +Z faces the player. Keep pivots in pose-local coordinates, including the
// vertex-painted models exported by TestKingMeshAxes. Nothing here is loaded
// per frame or borrowed from a character sheet.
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
		void  = 0x121827 // unlit joint, cloth turned away from the light
		iron  = 0x263346 // broken, blue-black outer shell
		edge  = 0x475870 // planes must still separate at game-camera scale
		cold  = 0x687d96 // worn steel, not another emissive stripe
		coal  = 0x1c2332
		blue  = 0x1e80c6 // blue bed underneath the white-cyan core
		ice   = 0x8feaff
		fire  = 0xb62443 // crimson mane
		blood = 0x741d39
		red   = 0xe94453
		cloth = 0x343d50
		fold  = 0x242c3e
	)
	n, ring := 10, 6
	if voxel {
		n, ring = 4, 4
	}
	b := &parts[cuirass]
	rod := func(c uint32, a, d point3, r, t float32) { b.rod(c, a, d, r, t, ring) }
	// Pointed pieces have a raised ridge, a bevel on the opposite side,
	// and a back. Thus they read correctly from behind and in the light pass.
	shard := func(c, trim uint32, a, l, tip, r, mid point3) {
		b.face(c, a, l, mid)
		b.face(trim, l, tip, mid)
		b.face(c, tip, r, mid)
		b.face(trim, r, a, mid)
		b.face(c, a, r, l)
		b.face(c, l, r, tip)
		// These contours also occur mirrored or facing horizontally. Do not
		// rely on the sign of a pivot for visible winding.
		b.face(c, mid, l, a)
		b.face(trim, mid, tip, l)
		b.face(c, mid, r, tip)
		b.face(trim, mid, a, r)
		b.face(c, l, r, a)
		b.face(c, tip, r, l)
	}
	trace := func(c uint32, width float32, pts ...point3) {
		for i := 1; i < len(pts); i++ {
			w := width
			if i == len(pts)-1 {
				w *= .36
			}
			rod(c, pts[i-1], pts[i], width, w)
		}
	}
	p := v3
	// A pinched waist flares into a deep, angular gorget. The cuirass is
	// deliberately not a stack of coloured cylinders. Each rib is a separate
	// overlapping leaf. Three large fractures, rather than tiny speckles,
	// keep the motif legible from the actual overhead camera.
	b.loft(void, point3{}, n, section{-.59, .36, .25, 0}, section{-.29, .38, .28, 0}, section{.02, .46, .32, 0}, section{.37, .67, .40, -.015}, section{.53, .39, .31, -.02})
	for _, x := range []float32{-1, 1} {
		for j := 0; j < 3; j++ {
			u := float32(j)
			y := .35 - .20*u
			w := .69 - .089*u
			shard(iron, edge, p(.05*x, y+.075, .34), p(w*x, y+.09, .12), p((w-.10)*x, y-.21, .19), p(.075*x, y-.17, .40), p(.34*x, y, .443-.045*u))
			shard(coal, edge, p(.07*x, y+.074, -.34), p(w*x, y+.09, -.09), p((w-.1)*x, y-.22, -.20), p(.07*x, y-.17, -.37), p(.34*x, y, -.395+.036*u))
		}
		shard(edge, cold, p(.085*x, .33, .38), p(.55*x, .48, .18), p(.61*x, .53, -.01), p(.29*x, .43, .27), p(.37*x, .49, .28))
		shard(coal, edge, p(.09*x, -.39, .31), p(.45*x, -.35, .20), p(.51*x, -.99, .16), p(.18*x, -.79, .34), p(.33*x, -.55, .38))
		shard(iron, edge, p(.38*x, -.35, .09), p(.46*x, -.34, -.16), p(.49*x, -.83, -.17), p(.43*x, -.71, .12), p(.54*x, -.47, .01))
		trace(blue, .047, p(.55*x, .36, .275), p(.36*x, .23, .467), p(.24*x, .26, .458), p(.09*x, .074, .458))
		trace(ice, .023, p(.51*x, .346, .305), p(.36*x, .235, .489), p(.24*x, .265, .479), p(.09*x, .074, .476))
		trace(blue, .027, p(.48*x, .30, -.31), p(.34*x, .20, -.408), p(.17*x, .25, -.415), p(.05*x, .10, -.393))
	}
	b.loft(iron, point3{}, n, section{-.48, .45, .32, 0}, section{-.42, .48, .35, 0}, section{-.35, .42, .33, 0})
	shard(blue, ice, p(0, .35, .418), p(-.099, .19, .47), p(.012, -.11, .451), p(.09, .15, .46), p(0, .15, .512))
	// Closed bird-of-prey helmet. A sunken face is bounded by the knife
	// edges of a lowered brow. No exposed skull or gold crown.
	b = &parts[helm]
	b.loft(coal, point3{}, n, section{-.41, .11, .14, .1}, section{-.22, .25, .25, .06}, section{.04, .34, .33, 0}, section{.29, .29, .26, -.04}, section{.40, .13, .14, -.11})
	for _, x := range []float32{-1, 1} {
		shard(iron, edge, p(.016*x, .10, .342), p(.30*x, .22, .21), p(.43*x, .36, -.09), p(.29*x, .06, .19), p(.21*x, .14, .32))
		shard(iron, edge, p(.02*x, -.034, .353), p(.31*x, .06, .22), p(.20*x, -.42, .09), p(.015*x, -.31, .31), p(.16*x, -.145, .332))
		// Upper horns sweep back, never across the eye slits.
		rod(coal, p(.22*x, .19, -.055), p(.39*x, .45, -.20), .13, .089)
		rod(edge, p(.39*x, .45, -.20), p(.46*x, .72, -.39), .092, .009)
	}
	shard(edge, cold, p(0, .31, .267), p(-.071, .11, .343), p(0, -.26, .396), p(.071, .11, .343), p(0, .09, .396))
	// Swept mane made from overlapping pointed ribbons, not a cape-coloured
	// rectangular flag. Sections trail backwards and curl to one side.
	for j := 0; j < 5; j++ {
		t := float32(j)
		x := (t - 2) * .037
		a := p(x, .32, -.087)
		h := p(x+.062, .55+.036*t, -.26-.025*t)
		k := p(x+.12, .45+.042*t, -.62-.054*t)
		tip := p(x+.23+.047*t, .065+.073*t, -.95-.099*t)
		w := .065 + .017*float32(j%2)
		c := []uint32{blood, fire, red, fire, blood}[j]
		b.sheet(c, a, p(h.X-w, h.Y-.055, h.Z), h, p(h.X+w, h.Y-.061, h.Z))
		b.sheet(c, p(h.X-w, h.Y-.055, h.Z), p(k.X-w, k.Y-.063, k.Z), k, h)
		b.sheet(blood, h, k, p(k.X+w, k.Y-.055, k.Z), p(h.X+w, h.Y-.061, h.Z))
		b.sheet(c, p(k.X-w, k.Y-.063, k.Z), tip, tip, k)
		b.sheet(fire, k, tip, tip, p(k.X+w, k.Y-.055, k.Z))
	}
	b = &parts[skullFace]
	for _, x := range []float32{-1, 1} {
		a, l, d, r := p(.035*x, .022, .365), p(.177*x, .073, .337), p(.302*x, .10, .257), p(.109*x, -.006, .359)
		b.sheet(blue, a, l, d, r)
		trace(ice, .021, p(.058*x, .025, .375), p(.175*x, .065, .35), p(.27*x, .09, .287))
	}
	b = &parts[diadem]
	for _, x := range []float32{-1, 1} {
		trace(edge, .042, p(0, .27, .273), p(.27*x, .28, .155), p(.31*x, .26, -.09), p(.13*x, .31, -.25))
	}
	b = &parts[crownPoint]
	// Three broken fins in the original tine sockets, more crest than coronet.
	shard(coal, edge, p(0, 0, .065), p(-.081, .11, 0), p(.025, .35, -.21), p(.071, .12, -.06), p(0, .14, .035))
	// A high protective collar turns into hooked vanes on the outer side.
	// The two shoulder attachments have unequal scales and opposite yaw.
	b = &parts[parade]
	b.loft(iron, point3{}, n, section{-.18, .35, .34, 0}, section{-.01, .49, .44, 0}, section{.18, .43, .39, -.02}, section{.31, .27, .24, -.05})
	for j := 0; j < 3; j++ {
		z := (float32(j) - 1) * .23
		dy := float32(j) * .048
		shard(iron, edge, p(.04, .28, z), p(.25, .36, z-.10), p(.54-dy*.60, .40+dy*.70, z-.24), p(.42, .09, z+.12), p(.43, .30, z))
	}
	shard(coal, edge, p(-.31, .08, .23), p(.17, .18, .39), p(.48, -.31, .27), p(-.19, -.17, .32), p(.12, -.012, .46))
	trace(blue, .032, p(-.27, .12, .32), p(-.02, .026, .434), p(.11, .06, .452), p(.29, -.116, .38))
	trace(ice, .014, p(-.24, .111, .34), p(-.02, .032, .451), p(.11, .065, .469), p(.28, -.107, .4))
	b = &parts[vambrace]
	b.loft(void, point3{}, n, section{-.50, .13, .13, 0}, section{-.32, .145, .145, 0}, section{.19, .18, .18, 0}, section{.50, .14, .14, 0})
	for _, x := range []float32{-1, 1} {
		shard(iron, edge, p(0, .32, .151), p(x*.169, .45, .086), p(x*.135, -.39, .15), p(.02*x, -.29, .163), p(x*.11, .07, .224))
		shard(coal, edge, p(0, .29, -.16), p(x*.162, .43, -.095), p(x*.16, -.37, -.13), p(0, -.28, -.16), p(.105*x, .08, -.199))
	}
	trace(blue, .024, p(-.093, .30, .191), p(.017, .13, .204), p(-.018, .056, .207), p(.079, -.20, .191))
	b = &parts[gauntlet]
	b.loft(coal, point3{}, n, section{-.135, .125, .11, .015}, section{.02, .185, .16, 0}, section{.16, .145, .125, 0})
	for j := 0; j < 4; j++ {
		u := float32(j)
		x := (u - 1.5) * .069
		rod(edge, p(x, -.027, .073), p(x, -.12, .129), .05, .038)
		rod(iron, p(x, -.12, .129), p(x*.94, -.197+.015*float32(j%2), .097), .038, .013)
	}
	shard(iron, edge, p(0, .165, -.078), p(-.146, .053, -.103), p(.015, -.15, -.141), p(.146, .053, -.103), p(0, .033, -.18))
	b = &parts[bootPlate]
	b.loft(coal, p(0, 0, .06), n, section{.012, .195, .276, .03}, section{.10, .21, .29, .04}, section{.30, .155, .16, -.03})
	shard(iron, edge, p(0, .28, .085), p(-.184, .109, .18), p(0, .041, .56), p(.184, .109, .18), p(0, .153, .283))
	trace(edge, .023, p(-.15, .167, .11), p(0, .223, .181), p(.15, .167, .11))
	b = &parts[mantle]
	// Open up the lower cape: ragged, separated pieces keep the legs visible
	// in the three-point sprint and leave a notched outline in silhouette.
	top := func(j int) point3 {
		x := (float32(j) - 4) * .178
		return p(x, .015-.17*x*x, -.024*float32(j%2)+.18*x*x)
	}
	lengths := []float32{1.14, 1.49, 1.40, 1.72, 1.57, 1.81, 1.45, 1.31}
	for j, h := range lengths {
		a, d := top(j), top(j+1)
		x := (a.X + d.X) * .5
		l := p(a.X*1.98+.008, -.99, -.38+float32(j%2)*.084)
		r := p(d.X*1.98-.007, -.99, -.38+float32((j+1)%2)*.084)
		k := p(x*1.98, .5*(l.Y+r.Y), -.44+float32(j%3)*.035)
		tip := p(x*2.39-.055*float32(j%2), -h, -.53-.045*float32(j%3))
		c := []uint32{cloth, fold}[j%2]
		b.sheet(c, a, d, r, k)
		b.sheet(c, a, k, l, l)
		b.sheet(c, l, k, tip, tip)
		b.sheet(fold, k, r, p(tip.X+.055, tip.Y+.17, tip.Z), tip)
		if j == 0 || j == 7 {
			trace(edge, .016, a, l, tip)
		}
	}
	b = &parts[sword]
	rod(void, p(0, -.48, 0), p(0, .33, 0), .078, .083)
	for i := 0; i < 6; i++ {
		y := -.38 + float32(i)*.111
		rod(edge, p(0, y, 0), p(0, y+.021, 0), .084, .084)
	}
	rod(edge, p(0, -.59, 0), p(0, -.46, 0), .024, .119)
	rod(iron, p(0, -.46, 0), p(0, -.38, 0), .119, .072)
	for _, x := range []float32{-1, 1} {
		shard(iron, cold, p(0, .22, .015), p(x*.22, .24, 0), p(x*.55, .57, -.045), p(x*.32, .44, 0), p(x*.23, .37, .11))
		rod(edge, p(x*.20, .33, 0), p(x*.43, .24, 0), .065, .017)
	}
	var prev [4]point3
	for i, s := range [][3]float32{{kingBladeRoot, .16, .17}, {.60, .30, .28}, {.78, .30, .22}, {.90, .225, .21}, {1.66, .25, .22}, {1.69, .25, .125}, {1.79, .24, .218}, {2.15, .19, .171}, {kingBlade, 0, 0}} {
		y, l, r := s[0], s[1], s[2]
		dep := float32(.076)
		if i == 8 {
			dep = 0
		}
		rg := [4]point3{p(-l, y, 0), p(0, y, dep), p(r, y, 0), p(0, y, -dep)}
		if i > 0 {
			for j, c := range []uint32{edge, 0x71879e, 0x586e85, iron} {
				k := (j + 1) % 4
				b.sheet(c, prev[j], prev[k], rg[k], rg[j])
			}
		}
		prev = rg
	}
	for _, z := range []float32{-1, 1} {
		trace(blue, .038, p(0, .51, .077*z), p(-.075, .85, .063*z), p(.031, .99, .078*z), p(-.023, 1.39, .075*z), p(.027, 1.54, .075*z), p(0, 2.14, .074*z))
		trace(ice, .013, p(0, .58, .094*z), p(-.075, .85, .079*z), p(.031, .99, .094*z), p(-.023, 1.39, .091*z), p(.024, 1.54, .091*z), p(0, 2.13, .082*z))
	}
	b = &parts[fissure]
	for _, z := range []float32{-1, 1} {
		trace(ice, .030, p(-.56, .37, .282*z), p(-.35, .245, .47*z), p(-.18, .29, .455*z), p(.012, .065, .478*z), p(-.065, -.07, .435*z), p(.14, -.26, .386*z))
		trace(blue, .027, p(-.065, -.07, .436*z), p(-.24, -.13, .432*z), p(-.32, -.22, .42*z))
	}
	// The old ritual kit remains valid for compatible snapshots; building the
	// revised knight must not introduce empty meshes for the renderer.
	b = &parts[reliquary]
	b.loft(iron, point3{}, n, section{0, .57, .57, 0}, section{.13, .68, .68, 0}, section{.25, .55, .55, 0})
	for _, x := range []float32{-1, 1} {
		rod(edge, p(.24*x, .22, 0), p(.40*x, 1.17, 0), .21, .14)
		rod(cold, p(.40*x, 1.17, 0), p(.37*x, 1.37, 0), .14, .017)
	}
	b = &parts[soul]
	rod(blue, p(0, .37, 0), p(0, 1.03, 0), .045, .204)
	rod(ice, p(0, 1.03, 0), p(0, 1.37, 0), .204, .009)
	// The existing neutral patina supplies a different pattern per material.
	for i := range parts {
		m := &parts[i]
		for j := 0; j < len(m.vertices)/3; j++ {
			c := m.paint[4*j:]
			tint := uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2])
			strip := float32(0)
			switch tint {
			case cold, edge:
				strip = 1
			case cloth, fold, fire, blood, red:
				strip = 2
			case ice, blue:
				strip = 3
			}
			v := m.vertices[3*j:]
			m.texcoords[j*2] = (strip + .5 + .31*v[0] + .13*v[2]) / 4
			m.texcoords[j*2+1] = .55*v[1] + .23*v[2]
		}
	}
	return parts
}
