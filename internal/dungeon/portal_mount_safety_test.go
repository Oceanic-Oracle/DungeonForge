package dungeon

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func TestPortalMountRepairsRealSeedMinus644WithoutChangingMap(t *testing.T) {
	g, err := GenerateMaze(-644)
	if err != nil {
		t.Fatal(err)
	}
	world, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	r := world.Room("m24")
	if r == nil || r.Portal != 3 {
		t.Fatal("known site's identity changed")
	}
	old := world.referencePortalWall(r)
	if old != (p.Vec2{X: 39.475, Y: 144.4}) || world.CanOccupy(old.Add(p.Vec2{Y: portalArrivalOffset}), config.PlayerRadius) {
		t.Fatalf("missing unsafe historical mount %v", old)
	}
	wall, landing := world.PortalWall(r), world.PortalPosition(r)
	if wall != (p.Vec2{X: 30.775, Y: 144.4}) || !world.staticPortalMountSafe(r, wall) || world.FindRoom(landing) != r.ID || wall.Distance(landing) > config.InteractionRange {
		t.Fatalf("invalid repaired portal wall=%v landing=%v", wall, landing)
	}
	// The entire arrival disk fits, unlike the old east-side cardinal probe.
	if landing.X-config.PlayerRadius < r.Bounds.Min.X || landing.X+config.PlayerRadius > r.Bounds.Max.X {
		t.Fatal("arrival still overlaps side wall")
	}
	_, hash, err := world.Public().Encode()
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", hash) != "3eb6da7c33fea12174a178facd49ba9b2dc8fcc62ef0d9678fc68d563508bb9f" {
		t.Fatalf("portal derivation changed public layout hash %x", hash)
	}
	view, err := world.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	if view.PortalWall(view.Room(r.ID)) != wall || view.PortalPosition(view.Room(r.ID)) != landing {
		t.Fatal("peer mount differs")
	}
	// Every door lock remains orthogonal to the shared static placement.
	for _, gate := range world.RoomDoors(r) {
		gate.Closed = true
	}
	if world.PortalWall(r) != wall || world.PortalPosition(r) != landing || !world.CanOccupy(landing, config.PlayerRadius) {
		t.Fatal("portal shifted or became invalid with closed doors")
	}
	// From the repaired landing, leave the north wall into ordinary safe floor
	// (the central fountain basin is intentionally solid).
	q := p.Vec2{X: landing.X, Y: landing.Y + 2.5}
	if got := world.Move(landing, q.Sub(landing), config.PlayerRadius); got.Distance(q) > .02 {
		t.Fatalf("repaired landing is trapped %v -> %v (got %v)", landing, q, got)
	}
}

func TestStaticPortalMountFallbackAndStablePreferred(t *testing.T) {
	r := &Room{ID: "rest", Role: RoleRest, Bounds: Rect{Min: p.Vec2{X: -7, Y: -7}, Max: p.Vec2{X: 7, Y: 7}}, DoorIDs: []string{"north"}}
	gate := &Door{ID: "north", Position: p.Vec2{Y: -7}, Inward: p.Vec2{Y: 1}, Width: 4}
	w := &Dungeon{Rooms: []*Room{r}, Doors: map[string]*Door{"north": gate}}
	if old := w.referencePortalWall(r); w.PortalWall(r) != old || !w.staticPortalMountSafe(r, old) {
		t.Fatal("safe historical mount was changed", old)
	}
	// Both authored offsets are physically obstructed, but usable north-wall
	// space exists farther to the side. Search fallback must find it without
	// ever depending on the runtime door flag.
	for _, x := range []float32{-4.35, 4.35} {
		w.Props = append(w.Props, Prop{Kind: Cage, Position: p.Vec2{X: x, Y: -5.05}, Radius: .55})
	}
	old := w.referencePortalWall(r)
	other := p.Vec2{X: -old.X, Y: old.Y}
	if w.staticPortalMountSafe(r, old) || w.staticPortalMountSafe(r, other) {
		t.Fatal("both authored mounts should be obstructed")
	}
	wall, land := w.PortalWall(r), w.PortalPosition(r)
	if wall == old || wall == other || !w.staticPortalMountSafe(r, wall) || !w.CanOccupy(land, config.PlayerRadius) {
		t.Fatalf("fallback didn't find static safe floor %v", wall)
	}
	gate.Closed = true
	if w.PortalWall(r) != wall || w.PortalPosition(r) != land || !w.CanOccupy(land, config.PlayerRadius) {
		t.Fatal("fallback depends on door lock")
	}
}

func TestPortalStaticMountRetainsSafeSitesAcrossSignedSeeds(t *testing.T) {
	for seed := int64(-1024); seed < 0; seed += 4 {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(seed, err)
		}
		w, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(seed, err)
		}
		v, err := w.Public().Install()
		if err != nil {
			t.Fatal(seed, err)
		}
		for _, r := range w.Rooms {
			if r.Portal == 0 {
				continue
			}
			old := w.referencePortalWall(r)
			wall, land := w.PortalWall(r), w.PortalPosition(r)
			if w.staticPortalMountSafe(r, old) && wall != old {
				t.Fatalf("seed %d room %s changed a safe mount", seed, r.ID)
			}
			if !(w.staticPortalMountSafe(r, wall) && w.CanOccupy(land, config.PlayerRadius)) || w.FindRoom(land) != r.ID || v.PortalWall(v.Room(r.ID)) != wall || v.PortalPosition(v.Room(r.ID)) != land {
				t.Fatalf("seed %d invalid/shared portal %s wall=%v landing=%v", seed, r.ID, wall, land)
			}
		}
	}
}
