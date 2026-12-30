package render

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Carve one hollow crescent with a hot cutting edge and a fading green wake.
func (g *lichSpellMesh) sickle(at point3, phase, scale float32) {
	var outer, inner, ridge [25]point3
	for i := range outer {
		t := float32(i) / 24
		a := phase + (t-.5)*4.34
		r := lichAxis(a)
		edge := func(radius float32) point3 {
			return v3(at.X+radius*scale*r.X, at.Y+.29*scale*r.X, at.Z+radius*scale*r.Y)
		}
		w := animSin(t * math.Pi)
		outer[i], ridge[i], inner[i] = edge(1), edge(1-.15*w), edge(1-.61*w)
		if i > 0 {
			g.quad(lichV(outer[i-1], 0xfff1ad, 1), lichV(outer[i], 0xfff1ad, 1), lichV(ridge[i], 0xa7ff73, 1), lichV(ridge[i-1], 0xa7ff73, 1))
			g.quad(lichV(ridge[i-1], 0x58fc85, 1), lichV(ridge[i], 0x58fc85, 1), lichV(inner[i], 0x2fb379, .46), lichV(inner[i-1], 0x2fb379, .46))
		}
	}
	g.stroke(outer[:], scale*.18, .85, 0xb7ff98, true)
	g.glow(outer[len(outer)-2], scale*.39, scale*.39, .85, 0xeaffb0)
}

func (r *Renderer) drawSickle(q p.ProjectileState, tick float64) {
	g := newLichSpellMesh(&r.kingWake, r.camera, r.dungeon, "", q.Position, true)
	g.scene, g.mode = r.stylized, r.mode
	t := float32(tick) / p.TickRate
	at := worldPosition(q.Position, q.Height)
	g.sickle(at, t*17, .73)
	dir := q.Velocity.Normalize()
	var path [10]point3
	for i := range path {
		f := float32(i) / 9
		pos := q.Position.Sub(dir.Mul(min(1.75, q.Position.Distance(q.SpawnPosition)) * f))
		path[i] = worldPosition(pos, q.Height+.12*animSin(t*17-f*6))
	}
	g.stroke(path[:], .16, .63, 0x77ed85, true)
	g.flush()
}
