package render

import (
	"math"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (g *PrimitiveGeometry) drawCursedBasin(pos protocol.Vec2, scene *StylizedScene) {
	i := 0
	if scene != nil {
		i = 1
	}
	if g.cursedBasin[i].VertexCount == 0 {
		b := cursedStone(scene == nil)
		g.cursedBasin[i] = b.upload()
	}
	tr := rl.MatrixTranslate(pos.X, 0, pos.Y)
	if scene != nil {
		scene.drawSculpture(g.cursedBasin[i], tr, rl.White)
	} else {
		m := g.material
		m.GetMap(rl.MapDiffuse).Color = rl.White
		rl.DrawMesh(g.cursedBasin[i], m, tr)
	}
}

func cursedStone(voxel bool) sculpture {
	var b sculpture
	n, sides := 36, 8
	if voxel {
		n, sides = 12, 4
	}
	const basalt, edge = 0x332c39, 0x615566
	b.loft(basalt, point3{}, n, section{0, 1.26, 1.26, 0}, section{.15, 1.23, 1.23, 0}, section{.25, .78, .78, 0}, section{.46, .78, .78, 0}, section{.64, 1.07, 1.07, 0})
	b.loft(edge, point3{}, n, section{.13, 1.25, 1.25, 0}, section{.19, 1.23, 1.23, 0})
	for i := range 12 {
		a := float64(i) * math.Pi / 6
		at := func(offset float64, y, r float32) point3 {
			v := rl.Vector3Scale(radial(a+offset), r)
			v.Y = y
			return v
		}
		h := .98 + .017*float32(i*7%5)
		shade := uint32(i*7%5) * 0x040404
		for j := range n / 12 {
			u := float64(j)*2*math.Pi/float64(n) - .25
			v := float64(j+1)*2*math.Pi/float64(n) - .25 - .024
			b.quad(basalt+shade, at(u, .61, 1.08), at(v, .61, 1.08), at(v, h, 1.15), at(u, h, 1.15))
			b.quad(0x514754+shade, at(u, h, 1.15), at(v, h, 1.15), at(v, h, .84), at(u, h, .84))
			b.quad(0x512436, at(u, h, .84), at(v, h, .84), at(v, .63, .84), at(u, .63, .84))
		}
		for _, u := range []float64{-.25, .25} {
			b.sheet(0x201b25, at(u, .61, 1.08), at(u, h, 1.15), at(u, h, .84), at(u, .61, .84))
		}
		// Broken veins and carved, forked sigils alternate along the lip.
		path := []point3{at(-.18, h, 1.13), at(-.07, h+.01, 1.05), at(-.12, h+.01, .97), at(.06, h, .84)}
		for j := 1; j < len(path); j++ {
			b.rod(0x150f1b, path[j-1], path[j], .024, .016, 4)
		}
		for _, sign := range []float64{-1, 1} {
			b.rod(0xce2742, at(.10*sign, .95, 1.154), at(0, .82, 1.135), .021, .028, 4)
		}
		b.rod(0xf85b48, at(0, .95, 1.155), at(0, .70, 1.126), .024, .024, 4)
	}
	for _, sign := range []float32{-1, 1} {
		carveGargoyle(&b, sign, sides)
		for j := range 3 {
			base := v3(sign*(.34+float32(j)*.34), .16, 1.09-float32(j)*.16)
			end := rl.Vector3Add(base, v3(.23*sign, .04, .32-.17*float32(j)))
			b.rod(0xb39371, base, end, .048, .057, sides)
			for _, p := range []point3{base, end} {
				for _, dx := range []float32{-.046, .046} {
					b.box(0xdac29b, rl.Vector3Add(p, v3(dx, 0, 0)), .092, .127, .12)
				}
			}
		}
	}
	// Alternate link planes along three hanging arcs.
	for i := range 36 {
		a := float64(i) * math.Pi / 18
		p := rl.Vector3Scale(radial(a), 1.18)
		p.Y = .74 - .35*float32(math.Pow(math.Cos(1.5*a), 2))
		dir := v3(float32(math.Cos(a)), .42*float32(math.Sin(3*a)), -float32(math.Sin(a)))
		normal := v3(0, 1, 0)
		if i%2 == 1 {
			normal = radial(a)
		}
		link := func(j int) point3 {
			t := float64(j) * math.Pi / 4
			q := rl.Vector3Add(p, rl.Vector3Scale(dir, .149*float32(math.Cos(t))))
			return rl.Vector3Add(q, rl.Vector3Scale(normal, .082*float32(math.Sin(t))))
		}
		for j := range 8 {
			iron := uint32(0x575360)
			if j < 4 {
				iron = 0xa39ba0
			}
			b.rod(iron, link(j), link(j+1), .033, .033, 4)
		}
	}
	return b
}

func carveGargoyle(b *sculpture, sign float32, n int) {
	const stone, highlight = 0x453e50, 0x746779
	p := func(x, y, z float32) point3 { return v3(sign*x, y, z) }
	b.loft(stone, p(.71, .81, -.74), n, section{0, .36, .33, 0}, section{.42, .26, .23, 0}, section{.73, .34, .3, .04})
	b.loft(highlight, p(.58, 1.38, -.6), n, section{0, .16, .18, 0}, section{.33, .35, .32, 0}, section{.53, .22, .21, -.05})
	b.box(0x1c1521, p(.54, 1.52, -.37), .37, .19, .26)
	b.box(stone, p(.54, 1.64, -.34), .42, .15, .3)
	for _, k := range []float32{-1, 1} {
		x := .58 + k*.17
		b.rod(stone, p(x, 1.8, -.61), p(x+.17*k, 2.2, -.81), .14, .012, n)
		b.box(0xff4633, p(x, 1.75, -.319), .103, .078, .075)
		b.rod(stone, p(x+k*.13, 1.87, -.37), p(.58, 1.76, -.28), .09, .064, 4)
		b.rod(0xefd2a1, p(.54+.13*k, 1.58, -.23), p(.54+.14*k, 1.41, -.24), .049, .005, n)
		b.rod(stone, p(.7+.23*k, 1.41, -.69), p(.68+.25*k, 1, -.38), .12, .08, n)
	}
	root, tip := p(.77, 1.49, -.91), p(1.45, 2.18, -1.03)
	b.rod(highlight, root, tip, .11, .015, n)
	for j := range 3 {
		x := 1.02 + .18*float32(j)
		low := p(x, 1.13+.14*float32(j), -.83)
		b.sheet(stone, root, tip, p(x+.19, low.Y+.35, -.84), low)
		b.rod(highlight, tip, low, .035, .057, 4)
	}
}
