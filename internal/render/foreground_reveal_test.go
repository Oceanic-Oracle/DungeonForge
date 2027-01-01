package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func revealTestLayout() (*dungeon.Dungeon, p.Snapshot, p.PlayerState, p.PlayerState) {
	a := &dungeon.Room{ID: "a", Visited: true, Bounds: dungeon.Rect{Min: p.Vec2{X: 80, Y: 98}, Max: p.Vec2{X: 98, Y: 110}}, DoorIDs: []string{"a-in", "a-out"}}
	b := &dungeon.Room{ID: "b", Visited: true, Bounds: dungeon.Rect{Min: p.Vec2{X: 102, Y: 98}, Max: p.Vec2{X: 120, Y: 110}}, DoorIDs: []string{"b-in"}}
	c := &dungeon.Room{ID: "c", Bounds: dungeon.Rect{Min: p.Vec2{X: 124, Y: 98}, Max: p.Vec2{X: 142, Y: 110}}}
	layout := &dungeon.Dungeon{Rooms: []*dungeon.Room{a, b, c}}
	h := p.PlayerState{ID: 1, RoomID: "a", Position: p.Vec2{X: 86.79027, Y: 108.78568}}
	ally := p.PlayerState{ID: 2, RoomID: "b", Position: p.Vec2{X: 110, Y: 108}}
	s := p.Snapshot{Players: []p.PlayerState{h, ally}, Rooms: []p.RoomState{
		{ID: "a", Visited: true, State: dungeon.RoomActive},
		{ID: "b", Visited: true, State: dungeon.RoomActive},
		{ID: "c", Visited: false, State: dungeon.RoomActive},
	}}
	return layout, s, h, ally
}

func TestForegroundRevealUsesOnlyPublicViewedRoom(t *testing.T) {
	layout, snap, local, ally := revealTestLayout()
	room, subject, active := foregroundSubject(snap, local, layout, false)
	if room != layout.Room("a") || subject.ID != local.ID || !active {
		t.Fatal("live local hero should see the local combat room")
	}
	local.Dead = true
	snap.Players[0] = local
	room, subject, active = foregroundSubject(snap, local, layout, false)
	if room != layout.Room("b") || subject.ID != ally.ID || !active {
		t.Fatal("spectator must follow the actual live ally, not the dead hero")
	}
	snap.Players[1].Dead = true
	if room, _, _ := foregroundSubject(snap, local, layout, false); room != nil {
		t.Fatal("all dead")
	}
	// Every independent blocker fails closed. Public visited confirmation is
	// required even if a stale installed map still has Room.Visited=true.
	for _, tc := range []struct {
		name string
		hide bool
		edit func(*dungeon.Dungeon, *p.Snapshot, *p.PlayerState)
	}{
		{"modal or transit", true, nil},
		{"outside room", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { h.Position.X = 100 }},
		{"passage", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { h.RoomID = "" }},
		{"unvisited", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { h.RoomID = "c"; h.Position.X = 130 }},
		{"stale installed visit", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Rooms[0].Visited = false }},
		{"missing public room", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Rooms = s.Rooms[1:] }},
		{"boss room", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Rooms[0].Boss = p.Lich }},
		{"boss snapshot", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.King = &p.KingState{} }},
		{"training", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Training.Epoch = 1 }},
		{"waiting lobby", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.WaitingHost = 1 }},
		{"reward", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.WaitingForReward = true }},
		{"victory", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Victory = true }},
		{"defeat", false, func(_ *dungeon.Dungeon, s *p.Snapshot, h *p.PlayerState) { s.Defeat = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, s, h, _ := revealTestLayout()
			if tc.edit != nil {
				tc.edit(l, &s, &h)
			}
			if room, _, active := foregroundSubject(s, h, l, tc.hide); room != nil || active {
				t.Fatal("ineligible subject enabled reveal", room)
			}
		})
	}
}

func TestForegroundRevealEaseAndReset(t *testing.T) {
	layout, snap, local, ally := revealTestLayout()
	var reveal foregroundReveal
	for i := 0; i < 4; i++ {
		prior := reveal.strength
		reveal.update(snap, local, layout, false, false, 1./30)
		if reveal.strength <= prior {
			t.Fatal("reveal failed to ease in", prior, reveal.strength)
		}
	}
	if reveal.strength != 1 {
		t.Fatal("did not reach clear core", reveal.strength)
	}
	snap.Rooms[0].State = dungeon.RoomCleared
	reveal.update(snap, local, layout, false, false, 1./30)
	if reveal.strength <= 0 || reveal.strength >= 1 {
		t.Fatal("restore should ease in the same still-visited room")
	}
	for range 8 {
		reveal.update(snap, local, layout, false, false, 1./30)
	}
	if reveal.strength != 0 {
		t.Fatal("did not restore full opacity", reveal.strength)
	}
	snap.Rooms[0].State = dungeon.RoomActive
	reveal.update(snap, local, layout, false, true, 0)
	if reveal.strength != 1 {
		t.Fatal("reduced motion removed visibility aid")
	}
	snap.Rooms[0].State = dungeon.RoomCleared
	reveal.update(snap, local, layout, false, true, 0)
	if reveal.strength != 0 {
		t.Fatal("reduced motion retained a temporal transition")
	}
	// Changing room/subject or entering a passage cannot leave the previous
	// mask behind. New live subject starts a fresh normal-motion reveal.
	snap.Rooms[0].State = dungeon.RoomActive
	reveal.update(snap, local, layout, false, true, 0)
	local.Dead = true
	snap.Players[0] = local
	reveal.projected = true
	reveal.update(snap, local, layout, false, false, 1./30)
	if reveal.room != layout.Room("b") || reveal.subject != ally.ID || reveal.strength >= 1 || reveal.projected {
		t.Fatal("old spectator mask survived a subject switch", reveal)
	}
	snap.Players[1].RoomID = ""
	reveal.update(snap, local, layout, false, false, 1./30)
	if reveal != (foregroundReveal{}) {
		t.Fatal("passage retained a prior room's opening", reveal)
	}
}

func TestForegroundRevealOnlyUpperLocalWallAndStandardDoor(t *testing.T) {
	layout, snap, local, _ := revealTestLayout()
	var v foregroundReveal
	v.update(snap, local, layout, false, true, 0)
	v.projected = true
	a, b := layout.Room("a"), layout.Room("b")
	if !v.wall(a.Bounds, false, false) || !v.door("a-in", "", false) {
		t.Fatal("eligible stone did not receive mask")
	}
	if v.wall(b.Bounds, false, false) || v.wall(a.Bounds, true, false) || v.wall(a.Bounds, false, true) ||
		v.door("b-in", "", false) || v.door("a-in", "boss", false) || v.door("a-in", "", true) || v.door("", "", false) {
		t.Fatal("mask escaped local colour wall or standard arch/post")
	}
	a.Visited = false
	if v.wall(a.Bounds, false, false) || v.door("a-in", "", false) {
		t.Fatal("unvisited layout cannot reveal stone")
	}
}

func revealTestCamera() rl.Camera3D {
	return rl.Camera3D{Position: v3(92.03095, 14.1, 118.80469), Target: v3(86.930954, 0, 108.004684), Up: v3(0, 1, 0), Fovy: 43, Projection: rl.CameraPerspective}
}

func revealViewProjection(camera rl.Camera3D, w, h int32) rl.Matrix {
	// Construct the standard native view/projection as BeginMode3D does.
	// The production path reads these matrices directly from active GL.
	z := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, camera.Target))
	x := rl.Vector3Normalize(rl.Vector3CrossProduct(camera.Up, z))
	y := rl.Vector3CrossProduct(z, x)
	view := rl.NewMatrix(x.X, x.Y, x.Z, -rl.Vector3DotProduct(x, camera.Position),
		y.X, y.Y, y.Z, -rl.Vector3DotProduct(y, camera.Position),
		z.X, z.Y, z.Z, -rl.Vector3DotProduct(z, camera.Position),
		0, 0, 0, 1)
	f := float32(1 / math.Tan(float64(camera.Fovy)*math.Pi/360))
	const near, far = float32(.01), float32(1000)
	proj := rl.NewMatrix(f*float32(h)/float32(w), 0, 0, 0, 0, f, 0, 0,
		0, 0, -(far+near)/(far-near), -2*far*near/(far-near), 0, 0, -1, 0)
	return rl.MatrixMultiply(view, proj)
}

func TestForegroundRevealActualProjectionScalesAndFailsClosed(t *testing.T) {
	layout, snap, local, _ := revealTestLayout()
	var v foregroundReveal
	v.update(snap, local, layout, false, true, 0)
	camera := revealTestCamera()
	vp := revealViewProjection(camera, 1280, 720)
	v.project(local, camera, vp, 1280, 720)
	if !v.projected {
		t.Fatal("valid subject did not project")
	}
	// Target frame from the real seed-6 ordinary combat trace. The proof
	// used the camera's true screen projection; this is its framebuffer
	// counterpart with bottom origin, not a second approximate camera.
	want := [4]float32{616.9581, 332.8991, 122.18545, 98.464806}
	for i, x := range v.mask {
		if abs32(x-want[i]) > .12 {
			t.Fatalf("projected mask[%d] = %g, want %g", i, x, want[i])
		}
	}
	base := v.mask
	v.project(local, camera, revealViewProjection(camera, 1920, 1080), 1920, 1080)
	if !v.projected {
		t.Fatal("larger framebuffer")
	}
	for i, x := range v.mask {
		if abs32(x-1.5*base[i]) > .12 {
			t.Fatalf("framebuffer scaling[%d] = %g vs %g", i, x, 1.5*base[i])
		}
	}
	v.project(local, camera, revealViewProjection(camera, 800, 540), 800, 540)
	if !v.projected || v.mask[2] <= 0 || v.mask[3] <= 0 {
		t.Fatal("small viewport")
	}
	v.project(local, camera, vp, 0, 720)
	if v.projected {
		t.Fatal("zero framebuffer")
	}
	invalid := vp
	invalid.M15 = float32(math.NaN())
	v.project(local, camera, invalid, 1280, 720)
	if v.projected {
		t.Fatal("invalid projection")
	}
	far := local
	far.Position = p.Vec2{X: 1e5, Y: 1e5}
	v.project(far, camera, vp, 1280, 720)
	if v.projected {
		t.Fatal("offscreen or behind-camera subject")
	}
	if n := testing.AllocsPerRun(100, func() { v.project(local, camera, vp, 1280, 720) }); n != 0 {
		t.Fatalf("focus projection added per-frame allocations: %g", n)
	}
}
