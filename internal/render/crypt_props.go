package render

import "math"

// Turned architectural pieces use the original vertex-painted stone palette.
// Each step is a continuous cross section; the facing above it uses its own
// subtle tint, so the bevels catch the dungeon's low, warm light. Ring order
// is bottom -> outer wall -> lip -> inner wall -> cavity floor. The bottom
// and cavity are capped without adding a solid surface across the water.
type propStep struct {
	y, r float32
	c    uint32
}

func turnedProp(b *sculpture, sides int, turn float64, steps ...propStep) {
	point := func(i int, s propStep) point3 {
		u := radial(turn + 2*math.Pi*float64(i)/float64(sides))
		return v3(u.X*s.r, s.y, u.Z*s.r)
	}
	for i := 0; i < sides; i++ {
		for j := 0; j+1 < len(steps); j++ {
			low, high := steps[j], steps[j+1]
			b.quad(low.c, point(i, low), point(i+1, low), point(i+1, high), point(i, high))
		}
		bottom, top := steps[0], steps[len(steps)-1]
		b.face(bottom.c, point(i+1, bottom), point(i, bottom), v3(0, bottom.y, 0))
		b.face(top.c, point(i, top), point(i+1, top), v3(0, top.y, 0))
	}
}

// A sanctuary font is a carved stone reliquary rather than a spiked metal
// dish. Leave the established 1.28m footprint and .75m water plane alone:
// the ritual pool must not trespass outside the collision circle or look
// full after an individual player has exhausted it.
func springStone() sculpture {
	var b sculpture
	turnedProp(&b, 12, 0,
		propStep{0, 1.28, 0x33363a},
		propStep{.11, 1.28, 0x68665d},
		propStep{.17, 1.21, granite},
		propStep{.25, 1.025, slate},
		propStep{.32, .91, 0x535553},
		propStep{.47, .86, 0x5d5c56},
		propStep{.56, .94, 0x737067},
		propStep{.68, 1.15, 0x494c4b},
		propStep{.717, 1.16, oldGold},
		propStep{.758, 1.16, 0x6d6659},
		propStep{.814, 1.12, limestone},
		propStep{.85, 1.08, 0x8c8677},
		propStep{.85, .975, 0x656964},
		propStep{.776, .94, 0x47535a},
		propStep{.52, .78, 0x3f4547},
		propStep{.46, .71, 0x3b4144},
	)
	// Four broad, carved corner ribs carry the load of the basin; these
	// are stone relief and gilded fittings, never a gameplay indicator.
	for i := range 4 {
		a := math.Pi * float64(i) / 2
		u := radial(a)
		at := func(t, y, r float32) point3 {
			return v3(u.X*r+u.Z*t, y, u.Z*r-u.X*t)
		}
		// Twin flutes, broader at the shoulder and separated by a shadow.
		for _, t := range []float32{-.09, .09} {
			b.rod(0x696b63, at(t, .21, 1.012), at(t, .535, 1.04), .079, .092, 6)
			b.rod(0x928879, at(t, .53, 1.04), at(t*.67, .681, 1.106), .095, .063, 6)
		}
		// Low (not weapon-like) carved petal at the rim, capped so its
		// profile reads in silhouette without hiding any part of the pool.
		b.rod(0x5b594f, at(0, .80, 1.098), at(0, .923, 1.103), .127, .106, 6)
		b.rod(0x918576, at(0, .923, 1.103), at(0, 1.021, 1.08), .107, .026, 6)
		// The dark medallion and the small warm diamond sit on the
		// outside surface, well away from the personal water plane.
		b.rod(0x3d3f3d, at(0, .573, 1.087), at(0, .573, 1.168), .125, .104, 8)
		b.rod(0x9b7b51, at(0, .573, 1.169), at(0, .573, 1.194), .082, .041, 4)
	}
	return b
}

// A hollow octagonal collar: only the four faces of the actual band,
// not a filled disk through the cage. A single continuous strip replaces
// numerous separately capped rods and leaves the bars visible inside.
func cageBand(b *sculpture, outer, inner, y, h float32) {
	at := func(i int, r, h float32) point3 {
		u := radial(math.Pi/8 + math.Pi*float64(i)/4)
		return v3(u.X*r, h, u.Z*r)
	}
	for j := range 8 {
		a, d := at(j, outer, y), at(j+1, outer, y)
		e, f := at(j, outer, y+h), at(j+1, outer, y+h)
		g, i := at(j, inner, y), at(j+1, inner, y)
		k, l := at(j, inner, y+h), at(j+1, inner, y+h)
		b.quad(0x967b52, a, d, f, e) // facing
		b.quad(0xaf9671, e, f, l, k) // upper bevel catches light
		b.quad(0x4c4942, i, g, k, l) // interior
		b.quad(0x4b4340, d, a, g, i) // underside
	}
}

// Hollow, faceted forged link with alternating planes. Eight segments and a
// four-sided section retain the chain silhouette at far lower cost than one
// independently capped cylinder for every segment of every link.
func cageLink(b *sculpture, center float32, turn bool) {
	const (
		wide = .047
		tall = .085
		fat  = .012
	)
	at := func(i, j int) point3 {
		a := 2 * math.Pi * float64(i) / 8
		sin, cos := math.Sincos(a)
		s, c := math.Sincos(2 * math.Pi * float64(j) / 4)
		p := v3(float32(cos)*(wide+fat*float32(c)), center+float32(sin)*(tall+fat*float32(c)), fat*float32(s))
		if turn {
			p.X, p.Z = p.Z, -p.X
		}
		return p
	}
	for i := range 8 {
		for j := range 4 {
			// Outer quads face out from the tube, inner quads face the
			// empty link hole. This keeps back-face culling correct.
			b.quad(0x66696b, at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1))
		}
	}
}

// An identifiable prison rather than a wire basket: heavy sill and crown,
// arched bars, a simple hinged front door, and a visible old brass latch.
// The chain still starts at the same top ferrule and stays inside the
// original visual envelope (nominal .42m radius in the classic rooms).
func burialCage() sculpture {
	var b sculpture
	const turn = math.Pi / 8
	turnedProp(&b, 8, turn,
		propStep{.20, .36, 0x373a3d},
		propStep{.228, .42, 0x5f625e},
		propStep{.288, .42, 0x76736a},
		propStep{.32, .382, 0x33393b},
	)
	for i := range 8 {
		u := radial(turn + math.Pi*float64(i)/4)
		at := func(r, y float32) point3 { return v3(u.X*r, y, u.Z*r) }
		b.rod(0x666e72, at(.376, .28), at(.35, 1.56), .032, .03, 6)
		b.rod(0x636b70, at(.35, 1.56), at(.272, 1.86), .032, .034, 6)
		b.rod(0x737773, at(.272, 1.86), at(.074, 2.073), .034, .024, 6)
	}
	cageBand(&b, .416, .342, .32, .073)
	cageBand(&b, .385, .337, .865, .057)
	cageBand(&b, .387, .312, 1.519, .09)
	// Front door spans one face of the octagon. Hinges stay on the
	// frame and its two bars are thick enough to read from the game view.
	const front = .342
	for _, x := range []float32{-.108, .108} {
		b.box(0x4f565b, v3(x, .961, front), .036, 1.135, .038)
	}
	for _, y := range []float32{.433, 1.462} {
		b.box(0x858780, v3(0, y, front+.016), .232, .057, .032)
		b.rod(0x8f7755, v3(-.151, y, front+.013), v3(-.097, y, front+.013), .036, .036, 6)
	}
	b.box(0x77705e, v3(.093, .948, front+.037), .106, .151, .032)
	b.box(0x28252a, v3(.093, .937, front+.055), .028, .051, .009)
	b.rod(0xb09567, v3(.062, 1.01, front+.055), v3(.062, 1.01, front+.063), .013, .013, 5)
	// Crown and chain, still visibly hanging above the floor.
	b.rod(0x877657, v3(0, 2.025, 0), v3(0, 2.096, 0), .108, .085, 8)
	b.rod(0x676b70, v3(0, 2.096, 0), v3(0, 2.164, 0), .072, .043, 8)
	for i := range 7 {
		cageLink(&b, 2.18+.095*float32(i), i%2 == 0)
	}
	return b
}

// An open fire bowl on a cast iron pedestal. The inner floor is recessed;
// the existing coal and flame shader still starts above the rim at the
// unmodified styledFuel. Nothing on the bowl competes with the flame.
func forgeBrazier() sculpture {
	var b sculpture
	turnedProp(&b, 8, 0,
		propStep{0, .305, 0x303436},
		propStep{.048, .35, 0x515454},
		propStep{.163, .35, 0x5d5e59},
		propStep{.205, .282, 0x967447},
		propStep{.24, .274, 0x484c4e},
		propStep{.38, .155, 0x535553},
		propStep{.94, .137, 0x343b3e},
		propStep{1.01, .16, oldGold},
		propStep{1.055, .185, 0x635b4c},
		propStep{1.117, .194, 0x68706e},
		propStep{1.24, .262, 0x454b4d},
		propStep{1.354, .344, 0x6d6655},
		propStep{1.403, .35, oldGold},
		propStep{styledFuel, .327, 0xa48960},
		propStep{styledFuel, .286, 0x595651},
		propStep{1.385, .275, 0x363638},
		propStep{1.248, .198, 0x2a2a2b},
		propStep{1.225, .128, 0x2d2926},
	)
	for i := range 4 {
		u := radial(math.Pi / 2 * float64(i))
		at := func(r, y float32) point3 { return v3(u.X*r, y, u.Z*r) }
		// Scroll-like stays from the shoulder to the bowl, with brighter
		// tips. Radial set keeps the light source central at any yaw.
		b.rod(0x69716e, at(.132, .98), at(.23, 1.125), .042, .039, 5)
		b.rod(0x74776c, at(.23, 1.125), at(.295, 1.298), .039, .028, 5)
		b.rod(0x927c58, at(.295, 1.298), at(.316, 1.388), .028, .018, 5)
		// The foot casting has a slightly raised fin, not another thin rod.
		b.rod(0x7e7463, at(.291, .17), at(.154, .47), .048, .025, 5)
		// Small perimeter fastener reads as a four-point crown from above.
		b.rod(0x8c785a, at(.311, 1.373), at(.32, 1.485), .033, .022, 5)
	}
	return b
}
