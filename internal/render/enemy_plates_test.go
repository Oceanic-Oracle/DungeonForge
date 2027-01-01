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

func TestEnemyPlateActionPriority49C(t *testing.T) {
	for _, v := range []struct {
		kind  p.EnemyKind
		state string
		want  int
	}{
		{p.Necromancer, p.RaiseDead, plateAction}, {p.Necromancer, p.LifeDrain, plateAction},
		{p.Necromancer, p.CorpseBlast, plateThreat}, {p.Necromancer, p.SickleCast, plateThreat},
		{p.Mimic, p.MimicSwallow, plateAction}, {p.Mimic, p.MimicReel, plateThreat},
		{p.Mimic, p.MimicLeap, plateThreat}, {p.SkeletonCleric, "heal", plateAction},
		{p.LichPrison, "", plateAction}, {p.LichCrystal, "", plateObjective},
		{p.ExplodingSkull, "fuse", plateThreat}, {p.Spirit, "scream", plateThreat}, {p.Ghoul, "leap", plateThreat},
		{p.Necromancer, "move", plateState}, {p.BoneRat, "move", plateOrdinary},
	} {
		if got, _ := enemyPlateStyle(p.EnemyState{Kind: v.kind, State: v.state}); got != v.want {
			t.Errorf("%s/%s priority %d want %d", v.kind, v.state, got, v.want)
		}
	}
	if !(plateThreat > plateAction && plateAction > plateObjective && plateObjective > plateFocus && plateFocus > plateState && plateState > plateOrdinary) {
		t.Fatal("priority order")
	}
	spear := p.EnemyState{Kind: p.Spearman, State: "thrust", PhaseTick: 100}
	if !activeSpearPlate(spear, 102) || activeSpearPlate(spear, 99) || activeSpearPlate(spear, 1000) {
		t.Fatal("spear priority outlived its real committed action window")
	}
}

func TestEnemyPlateCameraHysteresis49C(t *testing.T) {
	var l plateLayout
	spec := enemyPlateSpec{id: 1, anchor: rl.Vector2{X: 401, Y: 270}, width: 100, above: 18, below: 7, priority: plateAction}
	reserved := []rl.Rectangle{{X: 453, Y: 248, Width: 30, Height: 30}}
	out := l.pack([]enemyPlateSpec{spec}, reserved, 800, 540, nil)
	if len(out) != 1 || out[0].point == spec.anchor {
		t.Fatal("fixture did not displace")
	}
	first := rl.Vector2Subtract(out[0].point, spec.anchor)
	for i := range 80 {
		spec.anchor.X = 399 + float32(i%2)*2
		out = l.pack([]enemyPlateSpec{spec}, reserved, 800, 540, nil)
		if len(out) != 1 || rl.Vector2Subtract(out[0].point, spec.anchor) != first || overlapPlate(out[0].box, reserved[0]) {
			t.Fatalf("camera jitter changed slot at %d: %+v", i, out)
		}
	}
	spec.anchor.X = 390 // the natural slot is now safely clear
	out = l.pack([]enemyPlateSpec{spec}, reserved, 800, 540, nil)
	if len(out) != 1 || out[0].point != spec.anchor {
		t.Fatal("did not reclaim natural slot after clearing the obstacle")
	}
	l.pack(nil, reserved, 800, 540, nil)
	if len(l.previous) != 0 || len(l.out) != 0 {
		t.Fatal("absent ID still has a label")
	}
}

func TestEnemyPlateViewportAndSeparateNumbers49C(t *testing.T) {
	for _, size := range [][2]float32{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		for _, edge := range []rl.Vector2{{X: 0, Y: h / 2}, {X: w, Y: h / 2}, {X: w / 2, Y: 0}, {X: w / 2, Y: h}, {X: 0, Y: 0}} {
			spec := enemyPlateSpec{id: 1, anchor: edge, width: 126, above: 18, below: 7, priority: plateState}
			out := placeEnemyPlates([]enemyPlateSpec{spec}, nil, w, h)
			if len(out) != 1 {
				t.Fatalf("long label lost at visible edge %+v", edge)
			}
			assertPlateGeometry49C(t, out, w, h, nil)
		}
		// Clipping the tall label is allowed only for a body whose feet
		// are still on-screen. It is not a new directional marker.
		visible := visibleActorAnchor(rl.Vector2{X: w + 24, Y: 210}, rl.Vector2{X: w - 20, Y: 280}, w, h)
		if visible.X != w || visible.Y <= 210 || visible.Y >= 280 {
			t.Fatal("invalid body projection", visible)
		}
		hidden := visibleActorAnchor(rl.Vector2{X: w + 24, Y: 210}, rl.Vector2{X: w + 20, Y: 280}, w, h)
		if onPlateScreen(hidden, w, h) {
			t.Fatal("offscreen creature leaked")
		}
		center := rl.Vector2{X: w / 2, Y: h / 2}
		world := []enemyPlateSpec{{id: 1, anchor: center, width: 134, above: 18, below: 7, priority: plateAction}, {id: 2, anchor: center, width: 134, above: 18, below: 7, priority: plateAction}}
		var layout, numbers plateLayout
		placed := layout.pack(world, nil, w, h, nil)
		if len(placed) != 2 || placed[0].spec.id != 1 || placed[1].spec.id != 2 || placed[0].compact || placed[1].compact {
			t.Fatal("distinct critical actions merged or lost", placed)
		}
		assertPlateGeometry49C(t, placed, w, h, nil)
		feedback := []enemyPlateSpec{{id: 1, anchor: center, width: 29, below: 24, priority: plateHero}, {id: 2, anchor: center, width: 34, below: 30, leftExtra: 20, priority: plateFocus}, {id: 3, anchor: center, width: 34, below: 30, priority: plateOrdinary}}
		shown := numbers.pack(feedback, layout.used, w, h, nil)
		if len(shown) < 2 {
			t.Fatal("available feedback hidden", shown)
		}
		assertPlateGeometry49C(t, shown, w, h, layout.used)
		// Authoritative interruption updates priority on the next frame;
		// an absent second ID cannot remain in the cache.
		world[0].priority = plateState
		layout.pack(world[:1], nil, w, h, nil)
		if len(layout.previous) != 1 || layout.previous[1].spec.priority != plateState || len(layout.out) != 1 {
			t.Fatal("stale action")
		}
	}
}

func assertPlateGeometry49C(t *testing.T, shown []enemyPlatePlacement, w, h float32, reserved []rl.Rectangle) {
	t.Helper()
	for i, a := range shown {
		if a.box.X < 3.99 || a.box.Y < 3.99 || a.box.X+a.box.Width > w-3.99 || a.box.Y+a.box.Height > h-3.99 {
			t.Fatalf("clipped label: %+v", a)
		}
		if rl.Vector2Distance(a.point, a.spec.anchor) > plateReach+.001 {
			t.Fatalf("label detached: %+v", a)
		}
		for _, b := range reserved {
			if overlapPlate(a.box, b) {
				t.Fatalf("label overlaps HUD or prior label: %+v %+v", a, b)
			}
		}
		for _, b := range shown[i+1:] {
			if overlapPlate(a.box, b.box) {
				t.Fatalf("label overlap: %+v %+v", a, b)
			}
		}
	}
}
