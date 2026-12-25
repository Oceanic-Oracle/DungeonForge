package render

import (
	p "dungeonforge/internal/protocol"
)

// A tracking prison cast carries loose, dim phantasmal bone ribs at the
// ACTUAL server-reported target cell. When the target locks, the bones
// visibly plant and arch upward over the fixed site. They are never a
// painted radius, floor net or duplicate cage. At contact the physical
// attackable cage/gate meshes own the silhouette immediately.
func (g *lichSpellMesh) prisonCue(z p.LichZone, t lichZoneTime, locked bool, progress float32) {
	if t.active {
		// The actual bones stay in the model pass until the real gate is
		// broken. Leave only a tiny, quick settling veil, not ghost bars.
		if t.age >= 6 {
			return
		}
		alpha := (1 - swingEase(t.age/6)) * t.fade
		g.glow(worldPosition(z.Position, .16), .45, .24, .31*alpha, 0xc3acda)
		for i := 0; i < 3; i++ {
			a := float32(i)*2.399963 + float32(z.Impact%17)*.21
			at := lichOffset(z.Position, a, z.Radius*.34, .18+.15*kingSin(t.age*.48))
			g.shard(at, v3(kingCos(a), .8, kingSin(a)), .045*alpha, .15, .55*alpha, 0xd7c1d9)
		}
		return
	}
	r := max(float32(.45), z.Radius)
	alpha := float32(.32 + .20*t.progress)
	height := .32 + .36*t.progress
	width := float32(.078)
	if locked {
		alpha = .76 + .20*swingEase(progress)
		height = .79 + 1.05*swingEase(progress)
		width = .115 + .055*progress
	}
	seed := float32(z.Impact%103) * .17
	// Four/five separate curled ribs; there is no circumference stroke
	// or filled disc. They rise, lock and visibly signal a closing cage.
	for i := 0; i < 5; i++ {
		a := float32(i)*2.399963 + seed
		dir := lichAxis(a)
		rad := r * (.58 + .18*kingSin(a*3.1)*kingSin(a*3.1))
		foot := z.Position.Add(dir.Mul(rad))
		if !locked {
			rad *= .92
			foot = z.Position.Add(dir.Mul(rad))
		}
		var path [5]point3
		for j := range path {
			u := float32(j) / 4
			curl := .16*u + .43*u*u
			q := foot.Sub(dir.Mul(curl * min(1, r*.55)))
			path[j] = worldPosition(q, .07+height*u)
		}
		g.stroke(path[:], width, alpha, 0xd1bbd5, true)
		if locked {
			g.stroke(path[:], width*.36, alpha*.8, 0xffe6e1, true)
			g.shard(path[0], v3(0, 1, 0), .087, .23, alpha*.84, 0xc4a8d1)
		}
	}
}
