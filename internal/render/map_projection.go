package render

import (
	"image/color"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type mapProjection struct {
	axes   floorAxes
	center protocol.Vec2
	origin rl.Vector2
	scale  float32
}

func (m mapProjection) point(p protocol.Vec2) rl.Vector2 {
	d := p.Sub(m.center)
	return rl.Vector2{X: m.origin.X + m.scale*d.Dot(m.axes.right), Y: m.origin.Y - m.scale*d.Dot(m.axes.forward)}
}

func (a floorAxes) unproject(delta rl.Vector2, scale float32) protocol.Vec2 {
	return a.right.Mul(delta.X / scale).Sub(a.forward.Mul(delta.Y / scale))
}

// Counterclockwise winding in screen space for raylib's triangle rasterizer.
func (m mapProjection) corners(b dungeon.Rect) [4]rl.Vector2 {
	return [4]rl.Vector2{
		m.point(b.Project(b.Min)), m.point(b.Project(protocol.Vec2{X: b.Min.X, Y: b.Max.Y})),
		m.point(b.Project(b.Max)), m.point(b.Project(protocol.Vec2{X: b.Max.X, Y: b.Min.Y})),
	}
}

func (m mapProjection) drawRect(b dungeon.Rect, fill, edge color.RGBA, width float32) {
	v := m.corners(b)
	rl.DrawTriangle(v[0], v[1], v[2], fill)
	rl.DrawTriangle(v[0], v[2], v[3], fill)
	for i, a := range v {
		rl.DrawLineEx(a, v[(i+1)%4], width, edge)
	}
}

func (r *Renderer) chartProjection(w, h float32) mapProjection {
	return mapProjection{axes: r.floorAxes(), center: r.chart.center, origin: rl.Vector2{X: (w - 190 + 26) / 2, Y: h / 2}, scale: r.chart.scale}
}

// Only the fully revealed training layout can be fitted using its outer bounds.
func (r *Renderer) trainingProjection(w, h float32) mapProjection {
	m := mapProjection{axes: r.floorAxes(), scale: 1}
	var lo, hi rl.Vector2
	for i, room := range r.dungeon.Rooms {
		if i == 0 {
			lo = m.point(room.Bounds.Min)
			hi = lo
		}
		for _, p := range m.corners(room.Bounds) {
			lo.X = min(lo.X, p.X)
			lo.Y = min(lo.Y, p.Y)
			hi.X = max(hi.X, p.X)
			hi.Y = max(hi.Y, p.Y)
		}
	}
	// Corridors join facing room edges, so their corners are inside these bounds.
	left, top, right, bottom := float32(28), float32(66), w-300, h-28
	m.origin = rl.Vector2{X: (left + right) / 2, Y: (top + bottom) / 2}
	m.center = m.axes.unproject(rl.Vector2{X: (lo.X + hi.X) / 2, Y: (lo.Y + hi.Y) / 2}, 1)
	m.scale = min((right-left)/max(1, hi.X-lo.X), (bottom-top)/max(1, hi.Y-lo.Y))
	return m
}
