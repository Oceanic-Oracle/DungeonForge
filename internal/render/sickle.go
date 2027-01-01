package render

import (
	p "dungeonforge/internal/protocol"
	"math"
)

// Carve one hollow crescent with a hot cutting edge and a fading green wake.
func (g *lichSpellMesh) sickle(at point3, phase, scale float32) {
	g.sickleShape(at, phase, scale, false)
}

// The returning blade banks into a vertical hook. One crescent and one hot
// edge remain throughout the flight; never spawn a second copy at the turn.
func (g *lichSpellMesh) sickleShape(at point3, phase, scale float32, returning bool) {
	var outer, inner, ridge [25]point3
	for i := range outer {
		t := float32(i) / 24
		a := phase + (t-.5)*4.34
		r := lichAxis(a)
		edge := func(radius float32) point3 {
			if returning {
				axis := lichAxis(phase)
				forward, side := r.Dot(axis), r.Dot(axis.Perp())
				hook := axis.Mul(forward).Add(axis.Perp().Mul(.47 * side)).Mul(radius * scale)
				return v3(at.X+hook.X, at.Y+.72*radius*scale*side, at.Z+hook.Y)
			}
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
	if r.dungeon != nil && !r.dungeon.Lit(q.Position) {
		return
	}
	g := newLichSpellMesh(&r.kingWake, r.camera, r.dungeon, "", q.Position, true)
	g.scene, g.mode = r.stylized, r.mode
	t := float32(tick) / p.TickRate
	at := worldPosition(q.Position, q.Height)
	dir := q.Velocity.Normalize()
	back := sickleReturning(q)
	phase := float32(math.Atan2(float64(dir.Y), float64(dir.X)))
	if !motion.reduced {
		roll := .55 * animSin(t*12)
		if back {
			roll = -roll
		}
		phase += roll
	}
	g.sickleShape(at, phase, .73, back)
	reach := threatWakeLength(r.dungeon, q, 1.05, sickleWakeTravel(q, back))
	if reach > .025 {
		var path [5]point3
		for i := range path {
			f := float32(i) / float32(len(path)-1)
			pos := q.Position.Sub(dir.Mul(reach * f))
			path[i] = worldPosition(pos, q.Height)
			if !motion.reduced {
				path[i].Y += .055 * animSin(t*10-f*4) * animSin(f*math.Pi)
			}
		}
		g.stroke(path[:], .095, .72, 0x9bfdab, true)
	}
	g.flush()
}
