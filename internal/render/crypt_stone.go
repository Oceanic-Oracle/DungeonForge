package render

import (
	"math"
	"math/rand"

	"dungeonforge/internal/dungeon"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	granite   = 0x5c5953
	slate     = 0x373a3d
	limestone = 0x797265
	basalt    = 0x242729
	oldGold   = 0x87663e
)

// The original flagstone geometry is deliberately deterministic. The
// Guardian stomp can re-use these exact chamfered tiles (same seed and
// colors) instead of painting a circular marker over the stone floor.
type cryptFlagstone struct {
	center      point3
	top, bottom [8]point3
	tint        uint32
}

func eachCryptFlagstone(bounds dungeon.Rect, variant int, visit func(cryptFlagstone)) {
	rng := rand.New(rand.NewSource(int64(variant + 41)))
	width, depth := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
	rows := int(math.Ceil(float64(depth) / .89))
	dz := depth / float32(rows)
	for row := 0; row < rows; row++ {
		z := -depth*.5 + float32(row)*dz
		for left := -width * .5; left < width*.5; {
			right := left + .94 + rng.Float32()*.78
			if right > width*.5-.48 {
				right = width * .5
			}
			w, h := (right-left)*.5-.008, dz*.5-.009
			center := v3(left+w+.008, -.006*rng.Float32(), z+dz*.5)
			c := uint32(0x686763) + uint32(rng.Intn(24))*0x010101
			if variant%3 == 1 {
				c -= 0x090604
			}
			if variant%3 == 2 {
				c -= 0x020709
			}
			if abs32(center.X) > width*.5-1 || abs32(center.Z) > depth*.5-1 {
				c -= 0x1b1b19
			}
			var top, bottom [8]point3
			for i := 0; i < 8; i++ {
				x, y := w, h
				if i == 0 || i == 3 || i == 4 || i == 7 {
					x -= .022 + rng.Float32()*.087
				} else {
					y -= .021 + rng.Float32()*.09
				}
				if i >= 4 {
					x = -x
				}
				if i >= 2 && i <= 5 {
					y = -y
				}
				bottom[i] = rl.Vector3Add(center, v3(x, -.035, y))
				top[i] = rl.Vector3Add(center, v3(x*.963, 0, y*.949))
			}
			visit(cryptFlagstone{center: center, top: top, bottom: bottom, tint: c})
			left = right
		}
	}
}

// Irregular chamfered flagstones. The dark bed under them remains visible
// in the joints; all the stones in a room share one GPU mesh.
func sealRadius(bounds dungeon.Rect) float32 {
	size := bounds.Max.Sub(bounds.Min)
	return min(size.X, size.Y) * .222
}

func paving(bounds dungeon.Rect, variant int, seal bool) rl.Mesh {
	b := pavingSculpture(bounds, variant, seal)
	return b.upload()
}

// Generate the same tiles once, then reserve their vertex attributes before
// tessellation. The resulting mesh stays fully ready at map install; entering
// a room never has to build or upload a floor during gameplay.
func pavingSculpture(bounds dungeon.Rect, variant int, seal bool) sculpture {
	width, depth := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
	var tiles []cryptFlagstone
	eachCryptFlagstone(bounds, variant, func(tile cryptFlagstone) { tiles = append(tiles, tile) })
	// Base box: 6 quads. Each octagonal tile: 8 triangles and 8 quads.
	vertices := 36 + len(tiles)*72
	if seal && width > 6 {
		// 4 rings of 96 quads; each ray contributes 4 five-sided rods,
		// two triangles and one extra rod (= 306 vertices).
		vertices += 4*96*6 + max(0, 6+variant)*306
	}
	var b sculpture
	b.vertices = make([]float32, 0, vertices*3)
	b.normals = make([]float32, 0, vertices*3)
	b.texcoords = make([]float32, 0, vertices*2)
	b.paint = make([]uint8, 0, vertices*4)
	b.box(0x171719, v3(0, -.071, 0), width, .08, depth)
	for _, tile := range tiles {
		for i := range tile.top {
			j := (i + 1) % len(tile.top)
			b.face(tile.tint, tile.center, tile.top[i], tile.top[j])
			b.quad(tile.tint-0x151515, tile.bottom[i], tile.bottom[j], tile.top[j], tile.top[i])
		}
	}
	if seal && width > 6 {
		// Inlaid chapter seals, with a different number of rays in each hall.
		radius := sealRadius(bounds)
		for _, r := range []float32{radius, radius - .095, radius - .33, radius * .57} {
			for i := 0; i < 96; i++ {
				a := math.Pi * float64(i) / 48
				p := func(t float64, d float32) point3 { u := radial(t); return v3(u.X*d, .006, u.Z*d) }
				c := uint32(oldGold)
				if i%4 == 0 {
					c = 0x554331
				}
				b.quad(c, p(a, r), p(a+.0648, r), p(a+.0648, r-.029), p(a, r-.029))
			}
		}
		count := 6 + variant
		for i := 0; i < count*4; i++ {
			a := float64(i) * math.Pi / float64(2*count)
			p := func(t float64, r float32) point3 { u := radial(t); return v3(u.X*radius*r, .009, u.Z*radius*r) }
			b.rod(oldGold, p(a, .898), p(a, .944), .014, .014, 5)
			if i%4 != 0 {
				continue
			}
			b.face(0x8e7045, p(a-.064, .36), p(a, .775), p(a+.064, .36))
			b.face(0x503f2b, p(a+.064, .36), p(a, .08), p(a-.064, .36))
			b.rod(0x403629, p(a, .68), p(a+math.Pi*4/float64(count), .68), .018, .018, 5)
		}
	}
	return b
}

func pillar(b *sculpture, x, z float32) {
	p := v3(x, 0, z)
	b.loft(slate, p, 8, section{0, .39, .39, 0}, section{.28, .39, .39, 0}, section{.47, .262, .262, 0}, section{2.27, .232, .232, 0}, section{2.55, .36, .36, 0}, section{2.85, .36, .36, 0})
	for i := 0; i < 8; i++ {
		u := radial(float64(i) * math.Pi / 4)
		a := rl.Vector3Add(p, v3(.217*u.X, .48, .217*u.Z))
		b.rod(granite, a, rl.Vector3Add(a, v3(0, 1.9, 0)), .066, .052, 7)
	}
	for _, y := range []float32{.16, .41, .53, 2.24, 2.39, 2.64, 2.84} {
		w := float32(.33)
		if y < .3 || y > 2.45 {
			w = .424
		}
		b.rod(limestone, v3(x, y, z), v3(x, y+.068, z), w, w-.016, 8)
	}
	b.rod(basalt, v3(x, 2.91, z), v3(x, 3.54, z), .31, 0, 8)
}

func arcade() rl.Mesh {
	var b sculpture
	b.box(basalt, v3(0, 1.32, 0), 3, 2.64, .38)
	for row := 0; row < 8; row++ {
		for j := 0; j < 4; j++ {
			x := float32(j)*.75 - 1.125
			if row%2 == 1 {
				x += .107
			}
			b.box(uint32(0x41403e)+uint32((j*7+row*3)%11)*0x010101, v3(x, .159+.325*float32(row), 0), .737, .31, .423)
		}
	}
	for _, z := range []float32{-1, 1} {
		// A blind lancet with a recessed inner arch and paired mullions.
		for _, x := range []float32{-.66, .66} {
			b.box(0x141619, v3(x, 1.015, z*.219), 1.07, 1.55, .024)
			for _, side := range []float32{-1, 1} {
				for j := 0; j < 2; j++ {
					w := .535 + float32(j)*.105
					d := z * (.246 + float32(j)*.024)
					a := v3(x+side*w, .23, d)
					b.rod(granite, a, v3(a.X, 1.59, d), .081, .065, 8)
					prev := v3(a.X, 1.59, d)
					for k := 1; k <= 8; k++ {
						t := float32(k) / 8
						next := v3(x+side*w*(1-t*t), 1.59+t*(.755+float32(j)*.13), d)
						b.rod(limestone, prev, next, .066, .066, 7)
						if j == 0 {
							b.sheet(0x141619, v3(x, prev.Y, z*.222), prev, next, v3(x, next.Y, z*.222))
						}
						prev = next
					}
				}
			}
			b.rod(slate, v3(x, .28, z*.267), v3(x, 2.24, z*.267), .044, .032, 7)
			b.rod(oldGold, v3(x-.245, 1.48, z*.279), v3(x+.245, 1.48, z*.279), .026, .026, 6)
		}
	}
	for _, y := range []float32{.09, .27, 2.53, 2.69} {
		b.box(granite, v3(0, y, 0), 3, .14, .62)
		b.box(limestone, v3(0, y+.078, 0), 3, .028, .69)
	}
	pillar(&b, -1.5, 0)
	return b.upload()
}

func brazier() rl.Mesh {
	b := forgeBrazier()
	return b.upload()
}
