package render

import (
	"slices"
	"testing"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestEnemyPlateCrowdLayout(t *testing.T) {
	for _, size := range [][2]float32{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		x, y := w/2, h/2
		reserved := []rl.Rectangle{{X: x - 35, Y: y + 12, Width: 70, Height: 8}}
		// Seven ordinary rats, the hero and a support caster all share a few
		// pixels. Retain the caster's full label; don't stack duplicate text.
		specs := []enemyPlateSpec{{id: 99, anchor: rl.Vector2{X: x, Y: y}, width: 134, above: 18, below: 7, priority: 4}}
		for i := range 7 {
			specs = append(specs, enemyPlateSpec{id: p.EntityID(i + 1), anchor: rl.Vector2{X: x + float32(i%3)*9 - 9, Y: y + float32(i%2)*7}, width: 120, above: 18, below: 7, canCompact: true})
		}
		out := placeEnemyPlates(specs, reserved, w, h)
		if len(out) < 2 || out[0].spec.id != 99 || out[0].compact || out[0].point != specs[0].anchor {
			t.Fatalf("priority placement: %+v", out)
		}
		compact := false
		for i, a := range out {
			compact = compact || a.compact
			for _, r := range reserved {
				if overlapPlate(a.box, r) {
					t.Fatalf("overlap reserved: %+v", a)
				}
			}
			if a.box.X < 4 || a.box.Y < 4 || a.box.X+a.box.Width > w-4 || a.box.Y+a.box.Height > h-4 {
				t.Fatalf("offscreen: %+v", a)
			}
			for _, b := range out[i+1:] {
				if overlapPlate(a.box, b.box) {
					t.Fatalf("overlap: %+v %+v", a, b)
				}
			}
		}
		if !compact {
			t.Fatal("ordinary crowd never compacted")
		}
		slices.Reverse(specs)
		other := placeEnemyPlates(specs, reserved, w, h)
		if !slices.Equal(out, other) {
			t.Fatal("unordered snapshot changes plate placement")
		}
	}
}
func TestEnemyPlateAnchorAndFocus(t *testing.T) {
	a := rl.Vector2{X: 400, Y: 260}
	near := map[p.EntityID]rl.Vector2{7: {X: 406, Y: 260}, 2: {X: 394, Y: 260}, 9: {X: 480, Y: 300}}
	if got := focusedPlate(near, a); got != 2 {
		t.Fatal(got)
	}
	if got := focusedPlate(near, rl.Vector2{X: 1, Y: 1}); got != 0 {
		t.Fatal(got)
	}
	s := enemyPlateSpec{id: 1, anchor: rl.Vector2{X: -20, Y: 200}, width: 56, below: 7, canCompact: true}
	if got := placeEnemyPlates([]enemyPlateSpec{s}, nil, 800, 540); len(got) != 0 {
		t.Fatal("offscreen marker", got)
	}
	normal := p.EnemyState{Kind: p.SkeletonCleric}
	healing := normal
	healing.State = "heal"
	priority, tint := enemyPlateStyle(normal)
	active, activeTint := enemyPlateStyle(healing)
	if priority == 0 || active <= priority || tint != activeTint {
		t.Fatal("healer priority was not elevated")
	}
}

// A player beside a ward used to make the fixed (critical) marker vanish
// even after lichObjectBarPoint accepted its anchor. Keep the whole label
// with a short leader-linked offset instead, provided the old visibility
// rule allows the new position.
func TestEnemyPlateLichWardNearHero(t *testing.T) {
	anchor := rl.Vector2{X: 400, Y: 270}
	spec := enemyPlateSpec{id: 19, anchor: anchor, width: 134, above: 18, below: 7, priority: 5, fixed: true, canCompact: true}
	hero := rl.Rectangle{X: 361, Y: 267, Width: 78, Height: 14}
	s := p.Snapshot{}
	visible := func(_ enemyPlateSpec, point rl.Vector2) bool {
		return visibleLichObjectBar(s, point, 124, 800, 540)
	}
	if !visible(spec, anchor) {
		t.Fatal("regression fixture: original anchor must be visible")
	}
	out := placeEnemyPlatesChecked([]enemyPlateSpec{spec}, []rl.Rectangle{hero}, 800, 540, visible)
	if len(out) != 1 || out[0].compact || out[0].point == anchor || overlapPlate(out[0].box, hero) || !visible(spec, out[0].point) {
		t.Fatalf("critical plate hidden or displaced unsafely: %+v", out)
	}
	if dx, dy := out[0].point.X-anchor.X, out[0].point.Y-anchor.Y; dx*dx+dy*dy > 75*75 {
		t.Fatal("relocation too far from creature", out[0])
	}
	if rejected := placeEnemyPlatesChecked([]enemyPlateSpec{spec}, []rl.Rectangle{hero}, 800, 540, func(_ enemyPlateSpec, point rl.Vector2) bool {
		return point == anchor
	}); len(rejected) != 0 {
		t.Fatal("critical label escaped old visibility bounds", rejected)
	}
}
