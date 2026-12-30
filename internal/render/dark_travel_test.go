package render

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"testing"
	"time"
)

func TestDarkPoseTurn(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.Mimic, p.Necromancer} {
		var g PrimitiveGeometry
		e := p.EnemyState{ID: 1, Kind: kind, Aim: p.Vec2{Y: 5}, State: "move"}
		prev := g.darkPose(e, 10)
		e.Aim.Y = -5
		for i := 1; i <= 38; i++ {
			tick := 10 + .5*float64(i)
			next := g.darkPose(e, tick)
			if math.Abs(float64(next.yaw-prev.yaw)) > .166 {
				t.Fatal("turn snapped", kind, prev.yaw, next.yaw)
			}
			if g.darkPose(e, tick) != next {
				t.Fatal("depth pass advanced pose twice")
			}
			prev = next
		}
		if math.Cos(float64(prev.yaw)) > -.97 {
			t.Fatal("failed to face target", prev.yaw)
		}
	}
}

func TestWaterDropsMoveWithinPool(t *testing.T) {
	for layout := range d.PoolLayouts {
		for _, q := range d.Pools(layout) {
			last := waterDrop(q, 0, .8)
			for i := 1; i < 200; i++ {
				at := waterDrop(q, i, .8)
				if !q.Contains(at.X, at.Y) || at.Distance(last) < .2 {
					t.Fatal(layout, i, last, at)
				}
				last = at
			}
		}
	}
}

func TestPortalMapAndTransit(t *testing.T) {
	r := Renderer{mode: ModeStylized}
	r.OpenPortalMap(1)
	m := &r.chart
	m.active = 1<<1 | 1<<3
	c := view.Chart{}
	for i, at := range []p.Vec2{{}, {X: 80, Y: -92}, {X: -133, Y: 48}} {
		c.Rooms = append(c.Rooms, view.ChartRoom{Portal: i + 1, Bounds: d.Rect{Min: at.Sub(p.Vec2{X: 10, Y: 10}), Max: at.Add(p.Vec2{X: 10, Y: 10})}})
	}
	r.fitPortalMap(c, 800, 540)
	proj := r.chartProjection(800, 540)
	for i, room := range c.Rooms {
		pt := proj.point(room.Bounds.Center())
		if pt.X < 43 || pt.X > 591 || pt.Y < 80 || pt.Y > 460 {
			t.Fatal("offscreen", pt)
		}
		want := 0
		if i == 2 {
			want = 3
		}
		if m.portalHit(c, proj, pt, 800) != want || m.portalHit(c, proj, rl.Vector2{X: 701, Y: float32(133 + i*82)}, 800) != want {
			t.Fatal("invalid destination", i)
		}
	}
	now := time.Now()
	v := portalTransit{start: now, destination: 3, from: 1}
	h := p.PlayerState{Portal: 1}
	if v.request(h, true, now) != 0 || v.request(h, true, now.Add(time.Second/4)) != 3 || v.request(h, true, now.Add(time.Second/3)) != 0 {
		t.Fatal("travel request sent early or repeated")
	}
	h.Portal, h.PortalTick = 3, 50
	v.request(h, true, now.Add(time.Second/2))
	if v.arrival.IsZero() {
		t.Fatal("no arrival")
	}
	v.request(h, true, now.Add(time.Second))
	if v.destination != 0 {
		t.Fatal("input still blocked")
	}
}
