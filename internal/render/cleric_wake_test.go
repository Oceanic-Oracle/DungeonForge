package render

import (
	"image/color"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestWakeResamplingAndClipping(t *testing.T) {
	f := firePath{path: []p.Vec2{{}, {X: 2}, {X: 2, Y: 2}}, radius: .9}
	a := wakeTongues(nil, f)
	segmented := f
	segmented.path = []p.Vec2{{}, {}, {X: 1}, {X: 2}, {X: 2}, {X: 2, Y: 2}}
	b := wakeTongues(nil, segmented)
	if len(a) != len(b) || len(a) < 8 {
		t.Fatal("segments changed flame count", len(a), len(b))
	}
	for i, q := range a {
		if q.at.Distance(b[i].at) > .00001 || q.phase != b[i].phase || f.sample(nil, q.at).R < 150 {
			t.Fatal("gap at corner", i, q)
		}
	}
	// The low resolution mask still clips both the bed and its tongues. Local
	// door changes invalidate it, while combat in a distant room must not.
	near := &dungeon.Door{Closed: true, Width: 5, Position: p.Vec2{X: 2.55, Y: 1}, Inward: p.Vec2{X: 1}}
	far := &dungeon.Door{Closed: false, Position: p.Vec2{X: 72, Y: 10}, Width: 4, Inward: p.Vec2{Y: 1}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{{Bounds: dungeon.Rect{Min: p.Vec2{X: -5, Y: -2}, Max: p.Vec2{X: 6, Y: 5}}}}, Doors: map[string]*dungeon.Door{"near": near, "far": far}}
	var m trailMask
	pix := make([]color.RGBA, wakeMaskSize*wakeMaskSize)
	m.buildAt(d, f, pix, wakeMaskSize)
	sample := func(q p.Vec2) byte {
		x := int((q.X - m.origin.X) * wakeMaskSize / m.span.X)
		y := int((q.Y - m.origin.Y) * wakeMaskSize / m.span.Y)
		return pix[y*wakeMaskSize+x].R
	}
	if sample(p.Vec2{X: 2.82, Y: 1}) != 0 || sample(p.Vec2{X: 2, Y: 1}) < 200 {
		t.Fatal("closed-door mask")
	}
	far.Closed = true
	if !m.matches(d, f) {
		t.Fatal("remote door invalidated mask")
	}
	near.Closed = false
	if m.matches(d, f) {
		t.Fatal("opened door retained closed footprint")
	}
	m.buildAt(d, f, pix, wakeMaskSize)
	if sample(p.Vec2{X: 2.82, Y: 1}) == 0 {
		t.Fatal("open-door footprint stayed clipped")
	}
}

func BenchmarkClericWakeDoorMask(b *testing.B) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		b.Fatal(err)
	}
	d, err := g.Layout.NewDungeon()
	if err != nil {
		b.Fatal(err)
	}
	if len(d.Transitions) == 0 || d.Transitions[0].Exit == "" {
		b.Fatal("missing door fixture")
	}
	door := d.Doors[d.Transitions[0].Exit]
	door.Closed = true
	start := door.Position.Add(door.Inward.Mul(.6)).Add(door.Inward.Perp().Mul(-2))
	path := firePath{path: []p.Vec2{start, start.Add(door.Inward.Perp().Mul(4))}, radius: .9}
	var m trailMask
	pix := make([]color.RGBA, wakeMaskSize*wakeMaskSize)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.buildAt(d, path, pix, wakeMaskSize)
	}
}
