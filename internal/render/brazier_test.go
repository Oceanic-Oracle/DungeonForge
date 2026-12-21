package render

import (
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestBrazierFallback(t *testing.T) {
	d := &dungeon.Dungeon{
		Rooms: []*dungeon.Room{{ID: "dark", Bounds: dungeon.Rect{Min: p.Vec2{X: 3}, Max: p.Vec2{X: 5, Y: 2}}}},
		Props: []dungeon.Prop{
			{Kind: dungeon.Cage},
			{Kind: dungeon.Brazier, Position: p.Vec2{X: 4, Y: 1}},
			{Kind: dungeon.Brazier, Position: p.Vec2{X: 26}},
			{Kind: dungeon.Brazier, Position: p.Vec2{X: 2}},
		},
	}
	r := Renderer{dungeon: d}
	r.flames.clock = -1
	for _, tc := range []struct {
		scene *StylizedScene
		top   float32
	}{{nil, 1.05}, {&StylizedScene{}, 1.448}} {
		r.stylized = tc.scene
		r.flames.items = nil
		r.drawBraziers(1)
		if len(r.flames.items) != 1 {
			t.Fatalf("expected one lit nearby brazier, got %v", r.flames.items)
		}
		f := r.flames.items[0]
		if f.root.X != 2 || f.root.Y < tc.top || f.root.Y > tc.top+.01 || f.palette != ember {
			t.Errorf("wrong flame at fuel height %v: %+v", tc.top, f)
		}
	}
}
