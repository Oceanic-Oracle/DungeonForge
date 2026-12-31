package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// The Reap is now a real advancing scythe front, not the old instantaneous
// radius. A thin luminous cutting edge follows the EXACT server radius;
// heavy sweeping rose-lilac curtains and darker torn vapor trail behind
// it. Their serrated profile is three-dimensional and has moving tips.
// The only circumferential geometry is this actual travelling attack.
func (g *lichSpellMesh) reapZone(z p.LichZone, t lichZoneTime) {
	r := max(float32(.45), z.Radius)
	seed := float32(z.Impact%149) * .133
	if !t.active {
		// Gathering power is a handful of broad inward currents, starting
		// around the caster, not a pre-drawn outline of the 9.5 m range.
		alpha := .45 + .52*swingEase(t.progress)
		for i := 0; i < 6; i++ {
			a := float32(i)*math.Pi/3 + seed + 1.65*t.progress*t.progress
			var path [8]point3
			for j := range path {
				u := float32(j) / float32(len(path)-1)
				rad := min(r*.65, float32(4.1))*(1-u) + .25
				angle := a + .63*kingSin(math.Pi*u) + .11*kingSin(u*7+t.time*7.2)
				path[j] = lichOffset(z.Position, angle, rad, .22+1.25*u+.36*kingSin(u*5+t.time*3))
			}
			g.stroke(path[:], .245, alpha*.86, 0xc27df0, true)
			g.stroke(path[:], .067, alpha*.94, 0xffd0fc, true)
			u := t.time*1.65 + float32(i)*.27
			u -= float32(math.Floor(float64(u)))
			q := path[min(len(path)-1, int(u*float32(len(path)-1)))]
			g.shard(q, v3(0, 1, 0), .106, .42, alpha*.95, lichFXWhite)
			g.reapBlade(z.Position, a, t.progress, alpha)
		}
		return
	}
	if t.age >= config.LichReapWaveTicks+config.LichReapWaveFade {
		return
	}
	front := min(r, config.LichReapFront(float64(t.age)))
	fade := float32(1)
	if t.age > config.LichReapWaveTicks {
		fade = 1 - swingEase((t.age-config.LichReapWaveTicks)/config.LichReapWaveFade)
	}
	if fade <= .004 {
		return
	}
	// Use the original world origin and exact radial obstacle clip used
	// by simulation. Do not bend/clamp a wave's edge along a wall after
	// the front has collided with it. Rays broken by stone simply vanish.
	const half = float32(config.LichReapWaveHalfWidth)
	const segments = 72
	type row struct {
		v  [5]wakeVertex
		ok bool
	}
	rowAt := func(a float32) row {
		dir := lichAxis(a)
		limit := r + half
		if g.dungeon != nil && g.room != "" {
			limit = g.dungeon.GroundReach(g.room, z.Position, dir, limit)
		}
		// When the front runs into a wall/prop the visible colored edge
		// is exactly clipped at the near surface, not through the stone.
		if limit+.012 < max(float32(0), front-half) {
			return row{}
		}
		// Repeating irregular scythe lobes create a serrated, rolling
		// crest. Narrow pale edge stays continuous in open angles even
		// between the curved tips, because a gap is NOT a safe route.
		angle := 6*a + seed - t.age*.13
		// Asymmetric sweeping lobes: a long trailing curve, a pointed
		// rise, then a soft dissolving tip. The height/radial profile is
		// monotonic across each row, not a folded wall with self-
		// overlapping translucent faces (which produced striping).
		lobe := .5 + .5*kingSin(angle+.64*kingCos(angle))
		shape := lobe * lobe
		energy := .82 + .18*lobe
		height := .48 + 1.56*shape
		if front < .8 {
			height *= .50 + .50*front/.8
		}
		back := min(front, .35+1.58*shape)
		point := func(rad, y float32) point3 {
			rad = max(float32(0), min(rad, limit))
			return worldPosition(z.Position.Add(dir.Mul(rad)), y)
		}
		return row{ok: true, v: [5]wakeVertex{
			lichV(point(front+half, .055), 0x9b54d8, 0),
			lichV(point(front, .16+.18*shape), 0xfff3ff, fade*energy),
			lichV(point(front-back*.16, .22+.18*height), 0xefafff, fade*(.44+.55*shape)),
			lichV(point(front-back*.56, .26+.62*height), 0x8531ce, fade*(.27+.54*shape)),
			lichV(point(front-back, height), 0x6d3c94, 0),
		}}
	}
	// Full 360 coverage, with only exact geometry-induced occlusion.
	// 72 x four quads = 1,728 vertices maximum, a single dynamic batch.
	prev := rowAt(0)
	for i := 1; i <= segments; i++ {
		cur := rowAt(float32(i) * (2 * math.Pi / segments))
		if prev.ok && cur.ok {
			for j := 0; j < 4; j++ {
				g.quad(prev.v[j], prev.v[j+1], cur.v[j+1], cur.v[j])
			}
		}
		prev = cur
	}
	// The initial release is visibly rooted in the mage, then the center
	// fades immediately; no lingering fake aura in the safe inner area.
	if t.age < 4 {
		alpha := (1 - t.age/4) * fade
		g.glow(worldPosition(z.Position, 1.05), .48, .70, alpha*.68, 0xe9a4ff)
	}
}

// Six sickles draw in as the staff rises. Their tips sweep forward and
// drop to the floor just before the six crests of the wave take over.
func (g *lichSpellMesh) reapBlade(center p.Vec2, angle, progress, alpha float32) {
	var edge [8]point3
	var lastEdge, lastInner wakeVertex
	for i := range edge {
		u := float32(i) / float32(len(edge)-1)
		a := angle - .51 + .94*u
		curve := kingSin(math.Pi * u)
		r := 2.08 - .93*progress*progress + .34*curve - .33*u
		y := .24 + (1-swingEase((progress-.65)/.35))*(.48+.92*(1-u)) + .24*curve
		edge[i] = lichOffset(center, a, r, y)
		outer := lichV(edge[i], 0xffe6ff, alpha)
		inner := lichV(lichOffset(center, a, r-.39*curve, y+.26*curve), 0x8c36dc, .35*alpha)
		if i > 0 {
			g.quad(lastEdge, outer, inner, lastInner)
		}
		lastEdge, lastInner = outer, inner
	}
	g.stroke(edge[:], .061, alpha, lichFXWhite, true)
}
