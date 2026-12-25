package render

import (
	"math"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func bossThemeIndex(kind p.EnemyKind) int {
	if kind == p.Lich {
		return 0
	}
	if kind == p.Morgrave {
		return 1
	}
	return -1
}

// Both special thresholds reuse the exact four-meter physical opening,
// hinge travel and existing arcway. Only outer stone/ribs and a high
// keystone are decorated, so nothing obstructs the actual path. The cold
// crypt uses carved bone/obsidian and muted amethyst; the fallen knight
// hall uses blackened steel, crimson cloth and a blue-silver crest.
func bossGateTrim(kind p.EnemyKind) rl.Mesh {
	var b sculpture
	stone, edge, accent := uint32(0x342c3c), uint32(0x88758a), uint32(0x9d79c1)
	if kind == p.Morgrave {
		stone, edge, accent = 0x29303c, 0x8293a5, 0xa53d45
	}
	for _, side := range [...]float32{-1, 1} {
		for _, z := range [...]float32{-.26, .26} {
			// Slim face-mounted columns at actual outer jambs.
			b.box(stone, v3(side*2.19, 1.30, z), .38, 2.38, .22)
			b.box(edge, v3(side*2.23, .27, z), .43, .17, .27)
			b.box(edge, v3(side*2.23, 1.98, z), .43, .12, .27)
			b.rod(edge, v3(side*2.22, .39, z), v3(side*2.22, 2.11, z), .045, .055, 5)
			// High ornamental tracery follows, never narrows, the real arch.
			prev := v3(side*2.14, 2.21, z)
			for i := 1; i <= 9; i++ {
				t := float32(i) / 9
				next := v3(side*2.14*(1-t*t), 2.21+1.23*t, z)
				b.rod(edge, prev, next, .075, .075, 6)
				prev = next
			}
			if kind == p.Lich {
				b.rod(edge, v3(side*2.24, 2.19, z), v3(side*2.33, 2.73, z), .095, .015, 5)
				lichGem(&b, v3(side*2.24, 1.63, z+z*.20), .10, .24, .085, 6, stone, accent, 0xb6a3c8)
			} else {
				// Ragged steel red heraldry occupies only the outside post.
				x := side * 2.30
				b.sheet(0x721d29, v3(x-.15, 1.96, z*1.45), v3(x+.15, 1.96, z*1.45), v3(x+.11, 1.31, z*1.45), v3(x-.12, 1.42, z*1.45))
				b.rod(0x9e3941, v3(x-.17, 1.98, z*1.55), v3(x+.17, 1.98, z*1.55), .037, .037, 5)
			}
		}
	}
	for _, z := range [...]float32{-.22, .22} {
		if kind == p.Lich {
			lichGem(&b, v3(0, 3.54, z), .22, .35, .17, 6, 0x3f3152, 0x946eb3, 0xc0adcc)
			for _, x := range [...]float32{-.27, .27} {
				b.rod(edge, v3(x, 3.24, z), v3(x*.42, 3.73, z), .078, .014, 5)
			}
		} else {
			// A broken knight's pointed shield crest, set over the lintel.
			b.sheet(stone, v3(-.26, 3.75, z), v3(.26, 3.75, z), v3(.24, 3.40, z), v3(0, 3.16, z))
			b.sheet(stone, v3(-.26, 3.75, z), v3(0, 3.16, z), v3(-.24, 3.40, z), v3(-.24, 3.55, z))
			b.rod(0x91cdd8, v3(0, 3.31, z*1.20), v3(0, 3.68, z*1.20), .052, .011, 4)
			b.rod(accent, v3(-.20, 3.67, z*1.2), v3(.20, 3.67, z*1.2), .038, .038, 5)
		}
	}
	return b.upload()
}

// Exact hinge dimensions/curved profile of the existing gate leaf. The
// closed special gate is a real heavy slab, not a shimmering force field
// or generic circle. It opens with the same authoritative Closed bit.
func bossGateLeaf(kind p.EnemyKind) rl.Mesh {
	var b sculpture
	base, trim, accent := uint32(0x393044), uint32(0x736780), uint32(0x9e79c2)
	if kind == p.Morgrave {
		base, trim, accent = 0x323845, 0x637b8d, 0x9d3646
	}
	top := func(x float32) float32 { return 2.08 + 1.23*float32(math.Sqrt(float64((x+.15)/2.15))) }
	for i := 0; i < 10; i++ {
		x := float32(i) * .2
		h := top(x + .1)
		b.box(base+uint32(i%3)*0x050405, v3(x+.1, h/2+.015, 0), .193, h-.03, .158)
	}
	for _, z := range [...]float32{-.106, .106} {
		for _, x := range [...]float32{.075, 1.92} {
			h := top(x)
			b.box(trim, v3(x, h/2, z), .13, h, .045)
		}
		for _, y := range [...]float32{.23, 1.29, 2.11} {
			b.box(trim, v3(1, y, z), 1.96, .14, .048)
			b.box(base, v3(1, y+.055, z*1.3), 1.96, .027, .02)
		}
		for j := 0; j < 10; j++ {
			a, c := float32(j)*.2, float32(j+1)*.2
			b.rod(trim, v3(a, top(a)-.075, z), v3(c, top(c)-.075, z), .08, .08, 5)
		}
		if kind == p.Lich {
			// Split geometric bone sigil forms one glyph only when closed.
			b.rod(accent, v3(1.97, .94, z*1.6), v3(1.50, 1.36, z*1.6), .037, .037, 5)
			b.rod(accent, v3(1.50, 1.36, z*1.6), v3(1.97, 1.82, z*1.6), .037, .037, 5)
			b.rod(0xad9cc4, v3(1.82, 1.15, z*1.85), v3(1.82, 1.56, z*1.85), .045, .045, 5)
		} else {
			b.box(accent, v3(1.68, 1.35, z*1.35), .29, 1.24, .031)
			b.rod(0x80b5c5, v3(1.95, .94, z*1.65), v3(1.95, 1.86, z*1.65), .058, .019, 5)
			b.rod(0x90a7b3, v3(1.45, 1.28, z*1.55), v3(1.96, 1.28, z*1.55), .047, .047, 5)
		}
	}
	return b.upload()
}

// Rim architecture uses exactly the authoritative .53m prop footprint.
// Tall funerary obelisks contrast with the knight's stone/memorial crest.
// They do not occupy the fighting floor, look like attackable crystals,
// emit a false beam, or add gameplay collision beyond actual Prop data.
func bossRoomProp(kind dungeon.PropKind) rl.Mesh {
	var b sculpture
	if kind == dungeon.SoulObelisk {
		b.loft(0x302a38, point3{}, 8, section{.025, .48, .48, 0}, section{.12, .51, .51, 0}, section{.27, .42, .42, 0}, section{.43, .27, .27, 0})
		b.loft(0x64536c, point3{}, 6, section{.39, .27, .27, 0}, section{.54, .29, .29, 0}, section{1.96, .19, .19, 0}, section{2.14, .28, .28, 0})
		b.loft(0x463850, point3{}, 6, section{.52, .25, .25, 0}, section{1.98, .16, .16, 0}, section{2.28, .095, .095, 0})
		for i := 0; i < 4; i++ {
			d := radial(float64(i) * math.Pi / 2)
			b.rod(0x89758f, v3(d.X*.29, .49, d.Z*.29), v3(d.X*.18, 1.97, d.Z*.18), .049, .037, 5)
			b.rod(0x73617f, v3(d.X*.20, 1.96, d.Z*.20), v3(d.X*.32, 2.41, d.Z*.32), .072, .009, 5)
		}
		lichGem(&b, v3(0, 2.30, 0), .18, .34, .18, 6, 0x574464, 0x857291, 0xa99bb5)
		// Incised strokes on each face are stone relief, not lit UI runes.
		for _, z := range [...]float32{-.245, .245} {
			b.rod(0xafa0b7, v3(-.15, .88, z), v3(0, 1.32, z), .032, .032, 5)
			b.rod(0xafa0b7, v3(0, 1.32, z), v3(.13, 1.58, z), .032, .017, 5)
		}
	} else {
		b.loft(0x292c35, point3{}, 8, section{.015, .48, .48, 0}, section{.14, .51, .51, 0}, section{.30, .39, .39, 0}, section{.43, .30, .30, 0})
		b.loft(0x3a4651, point3{}, 6, section{.37, .30, .29, 0}, section{.62, .35, .27, 0}, section{1.70, .29, .24, 0}, section{2.06, .22, .21, 0}, section{2.32, .08, .08, 0})
		for _, z := range [...]float32{-.285, .285} {
			// Inlaid solemn knight crest: aged steel point and torn red
			// memorial ribbon, not a live humanoid or breakable object.
			b.sheet(0x652330, v3(-.21, 1.92, z), v3(.21, 1.92, z), v3(.20, .94, z), v3(-.16, 1.08, z))
			b.rod(0x9aaab1, v3(0, .82, z*1.08), v3(0, 1.81, z*1.08), .065, .017, 6)
			b.rod(0x6a8294, v3(-.24, 1.18, z*1.10), v3(.24, 1.18, z*1.10), .049, .049, 5)
		}
		b.loft(0x566776, point3{}, 6, section{1.99, .23, .22, 0}, section{2.09, .24, .23, 0}, section{2.19, .13, .14, 0})
		b.rod(0x6d8b9b, v3(0, 2.10, 0), v3(0, 2.42, 0), .085, .009, 5)
	}
	return b.upload()
}

func (g *gateSet) themeArch(kind p.EnemyKind) rl.Mesh {
	i := bossThemeIndex(kind)
	if i < 0 {
		return rl.Mesh{}
	}
	if g.bossArch[i].VertexCount == 0 {
		g.bossArch[i] = bossGateTrim(kind)
	}
	return g.bossArch[i]
}
func (g *gateSet) themeLeaf(kind p.EnemyKind) rl.Mesh {
	i := bossThemeIndex(kind)
	if i < 0 {
		return g.leaf
	}
	if g.bossLeaf[i].VertexCount == 0 {
		g.bossLeaf[i] = bossGateLeaf(kind)
	}
	return g.bossLeaf[i]
}
func (g *gateSet) themeProp(kind dungeon.PropKind) rl.Mesh {
	i := 0
	if kind == dungeon.KnightMemorial {
		i = 1
	}
	if g.bossProp[i].VertexCount == 0 {
		g.bossProp[i] = bossRoomProp(kind)
	}
	return g.bossProp[i]
}
func (g *gateSet) closeBossEnvironment() {
	for _, group := range [][2]rl.Mesh{g.bossArch, g.bossLeaf, g.bossProp} {
		for _, m := range group {
			if m.VertexCount != 0 {
				releaseSculpture(m)
			}
		}
	}
}
