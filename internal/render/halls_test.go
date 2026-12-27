package render

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestDiagonalFloorAndWallCuts(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	d := (*dungeon.Dungeon)(&g.Layout)
	checked := 0
	for _, r := range d.Rooms {
		for _, edge := range d.Neighbors(r.ID) {
			c := d.Corridors[edge.Corridor]
			if c.ShiftX == 0 && c.ShiftY == 0 {
				continue
			}
			gate := d.Opening(edge)
			vertical := gate.Inward.X != 0
			wallSegments(d, r.Bounds, vertical, func(x, y, w float32) {
				diff := p.Vec2{X: x, Y: y}.Sub(gate.Position)
				if diff.Dot(gate.Inward) == 0 && abs32(diff.Dot(gate.Inward.Perp())) < w/2+gate.Width/2-.001 {
					t.Fatal("wall across gate", gate, x, y, w)
				}
			})
			m := hallTransform(c, worldPosition(c.Center(), 0), v3(1, 1, 1), 0)
			nominal := c.Center().Add(gate.Inward.Mul(abs32(c.Center().Sub(gate.Position).Dot(gate.Inward))))
			at := rl.Vector3Transform(worldPosition(nominal.Sub(c.Center()), 0), m)
			if (p.Vec2{X: at.X, Y: at.Z}).Distance(gate.Position) > .001 {
				t.Fatal("mesh and gate disagree", gate, at)
			}
			state := p.DoorState{ID: edge.Exit, Position: gate.Position, Width: gate.Width}
			arch := gateArchTransform(d, state)
			far := rl.Vector3Transform(v3(0, 0, -gateRecessLength), arch)
			if !c.Contains(p.Vec2{X: far.X, Y: far.Z}) {
				t.Fatal("arch missed corridor", gate, far)
			}
			for _, leaf := range gateTransforms(d, state, 1) {
				tip := rl.Vector3Transform(v3(2, 0, 0), leaf)
				side := (p.Vec2{X: tip.X, Y: tip.Z}).Sub(c.Project(nominal.Sub(gate.Inward.Mul(2))))
				if abs32(side.Dot(gate.Inward)) > .001 || abs32(side.Length()-2) > .001 {
					t.Fatal("open leaf not aligned", gate, tip)
				}
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("missing diagonals")
	}
}

func TestMazeHallFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Discover(d, w.Snapshot(), 1).Columns) > 0 {
		t.Fatal("unvisited cover leaked")
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 660, "DungeonForge halls")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	r.InstallMap(1, d)
	r.Run.Mode = "maze"
	r.Run.Seed = 15
	SetLanguage("ru")
	defer SetLanguage("en")
	var hall, passage p.Vec2
	var best float32
	for _, room := range w.Dungeon.Rooms {
		room.Visited = true
		for _, prop := range d.Props {
			if prop.Kind != dungeon.Column || !room.Bounds.Contains(prop.Position) {
				continue
			}
			for _, edge := range d.Neighbors(room.ID) {
				c := d.Corridors[edge.Corridor]
				if c.Shear().Length() > best {
					hall, passage, best = room.Bounds.Center(), c.Center(), c.Shear().Length()
				}
			}
		}
	}
	if best == 0 {
		t.Fatal("no columned hall on a diagonal")
	}
	for range 2 {
		r.distance = 20
		for _, f := range []struct {
			name string
			pos  p.Vec2
		}{{"columns", hall}, {"passage", passage}} {
			h := w.Players[1]
			h.Position, h.RoomID = f.pos, d.FindRoom(f.pos)
			s := w.Snapshot()
			s.RunID = 1
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, f.pos, nil, func() {
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				defer rl.UnloadImage(im)
				if im.Width != 1100 || im.Height != 660 || dir != "" && !rl.ExportImage(*im, filepath.Join(dir, f.name+"-"+string(r.Mode())+".png")) {
					t.Error("capture", f.name)
				}
			}, "")
		}
		r.ToggleMode("")
	}
}
