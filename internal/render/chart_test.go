package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestMapInput(t *testing.T) {
	var r Renderer
	m := &r.chart
	if m.capture(false, false, true) || !m.capture(false, true, false) || !m.open || m.scale != 10 {
		t.Fatal("opening")
	}
	if !m.capture(false, false, false) {
		t.Fatal("gameplay input leaked")
	}
	axes := floorAxes{forward: protocol.Vec2{Y: 1}, right: protocol.Vec2{X: 1}}
	m.move(1, rl.Vector2{X: 12, Y: 24}, false, axes)
	if !m.detached || m.scale != 12 || m.center != (protocol.Vec2{X: -1, Y: 2}) {
		t.Fatal(m)
	}
	m.move(0, rl.Vector2{}, true, axes)
	if m.detached || !m.capture(false, false, true) || m.open {
		t.Fatal("home or Esc")
	}
	m.capture(false, true, false)
	if !m.capture(false, true, false) || m.open {
		t.Fatal("closing click not captured")
	}
	m.capture(false, true, false)
	if m.capture(true, true, false) || m.open {
		t.Fatal("modal priority")
	}
	m.capture(false, true, false)
	r.InstallMap(2, dungeon.Standard())
	if *m != (chartCamera{}) {
		t.Fatal("stale camera")
	}
	m.capture(false, true, false)
	if r.MapOverlay(protocol.Snapshot{RunID: 1}, 1) != nil {
		t.Fatal("stale snapshot")
	}
}

func TestMapFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "Map check")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	maze, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	world, err := simulation.NewWorldWithLayout(15, maze.Layout)
	if err != nil {
		t.Fatal(err)
	}
	d := world.Dungeon
	if len(d.Rooms) < dungeon.MinMazeRooms || len(d.Rooms) > dungeon.MaxMazeRooms {
		t.Fatal(len(d.Rooms))
	}
	raw, _, err := d.Public().Encode()
	if err != nil {
		t.Fatal(err)
	}
	installed, err := dungeon.DecodeMap(raw)
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, installed)
	if err := world.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	if err := world.AddPlayer(2, "Tank", protocol.Guardian); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, stage := range []string{"start", "route"} {
		r.chart = chartCamera{open: true, scale: 10}
		if stage == "route" {
			// Connected breadth-first exploration, leaving the last branches hidden.
			rooms := d.AllRooms()[:len(d.Rooms)*4/5]
			for _, room := range rooms {
				room.Visited = true
				room.State = dungeon.RoomCleared
			}
			world.Players[1].Position = rooms[len(rooms)-1].Bounds.Center()
			world.Players[2].Position = rooms[len(rooms)-2].Bounds.Center()
			world.Players[1].Used[d.Fountains[0].ID] = true
			r.chart.detached = true
			lo, hi := d.Start, d.Start
			for _, room := range rooms {
				b := room.Bounds
				lo.X = min(lo.X, b.Min.X)
				lo.Y = min(lo.Y, b.Min.Y)
				hi.X = max(hi.X, b.Max.X)
				hi.Y = max(hi.Y, b.Max.Y)
			}
			r.chart.center = lo.Add(hi).Mul(.5)
			r.chart.scale = min(520/(hi.X-lo.X), 350/(hi.Y-lo.Y))
		}
		s := world.Snapshot()
		s.RunID = 1
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			rl.SetWindowSize(size[0], size[1])
			rl.BeginDrawing()
			rl.ClearBackground(rl.Black)
			rl.EndDrawing()
			SetLanguage("ru")
			if !russian {
				t.Fatal("font")
			}
			if size[0] > 800 {
				SetLanguage("en")
			}
			for range 2 {
				r.UpdateCamera(s, 1, 1)
				overlay := r.MapOverlay(s, 1)
				r.Draw(s, 1, d.Start, nil, func() {
					overlay()
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if int(im.Width) != size[0] || int(im.Height) != size[1] {
						t.Error(im.Width, im.Height)
					}
					name := fmt.Sprintf("map-%s-%s-%d.png", stage, r.Mode(), size[0])
					if dir != "" && !rl.ExportImage(*im, filepath.Join(dir, name)) {
						t.Error(name)
					}
				}, "")
				r.ToggleMode("")
			}
		}
	}
}
