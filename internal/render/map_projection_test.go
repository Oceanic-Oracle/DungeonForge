package render

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func keysPressed(keys ...int32) func(int32) bool {
	return func(k int32) bool { return slices.Contains(keys, k) }
}

func TestMapDirections(t *testing.T) {
	d, err := dungeon.TrainingLayout(15).NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		r := Renderer{mode: mode, dungeon: d, chart: chartCamera{scale: 10, center: protocol.Vec2{X: 17, Y: -31}}}
		// Independent reference from the two game camera offsets.
		forward := protocol.Vec2{X: -.34, Y: -.72}.Normalize()
		if mode == ModeVoxel {
			forward = protocol.Vec2{X: -.48, Y: -.67}.Normalize()
		}
		if r.movement(keysPressed(rl.KeyW)).Distance(forward) > 1e-5 {
			t.Fatal(mode, "initial direction")
		}
		for _, size := range [][2]float32{{800, 540}, {1280, 720}, {1920, 1080}, {800, 1000}} {
			w, h := size[0], size[1]
			tr := r.trainingProjection(w, h)
			for _, m := range []mapProjection{tr, r.chartProjection(w, h)} {
				for _, k := range []struct {
					keys []int32
					x, y float32
				}{
					{[]int32{rl.KeyW}, 0, -1}, {[]int32{rl.KeyS}, 0, 1}, {[]int32{rl.KeyA}, -1, 0}, {[]int32{rl.KeyD}, 1, 0},
					{[]int32{rl.KeyW, rl.KeyD}, 1, -1}, {[]int32{rl.KeyS, rl.KeyD}, 1, 1},
					{[]int32{rl.KeyW, rl.KeyA}, -1, -1}, {[]int32{rl.KeyS, rl.KeyA}, -1, 1},
				} {
					step := r.movement(keysPressed(k.keys...))
					want := protocol.Vec2{X: k.x, Y: k.y}.Normalize().Mul(m.scale)
					got := rl.Vector2Subtract(m.point(m.center.Add(step)), m.origin)
					if math.Abs(float64(got.X-want.X)) > 1e-3 || math.Abs(float64(got.Y-want.Y)) > 1e-3 {
						t.Fatal(mode, k, got, want)
					}
				}
			}
			check := func(b dungeon.Rect) {
				q := tr.corners(b)
				for i, v := range q {
					if v.X < 27.99 || v.X > w-299.99 || v.Y < 65.99 || v.Y > h-27.99 {
						t.Fatal(mode, size, "clipped", v)
					}
					a, b := rl.Vector2Subtract(q[(i+1)%4], v), rl.Vector2Subtract(q[(i+3)%4], v)
					if a.X*b.Y-a.Y*b.X >= 0 || math.Abs(float64(a.X*b.X+a.Y*b.Y)) > .02 {
						t.Fatal(mode, "winding or distortion", q)
					}
				}
			}
			for _, room := range d.Rooms {
				check(room.Bounds)
			}
			for _, c := range d.Corridors {
				check(c)
			}
			hub := tr.point(d.Start)
			for id, sign := range map[protocol.RoomID]rl.Vector2{"spring1": {X: 1, Y: -1}, "king": {X: -1, Y: -1}, "east0": {X: 1, Y: 1}, "south0": {X: -1, Y: 1}} {
				delta := rl.Vector2Subtract(tr.point(d.Room(id).Bounds.Center()), hub)
				if delta.X*sign.X <= 0 || delta.Y*sign.Y <= 0 {
					t.Fatal(mode, id, delta)
				}
			}
		}
		for _, scale := range []float32{.6, 10, 24} {
			r.chart.scale = scale
			before := r.chartProjection(800, 540).point(d.Start)
			drag := rl.Vector2{X: -33, Y: 68}
			r.chart.move(0, drag, false, r.floorAxes())
			after := r.chartProjection(800, 540).point(d.Start)
			if rl.Vector2Distance(rl.Vector2Subtract(after, before), drag) > .001 {
				t.Fatal(mode, scale, after, before)
			}
		}
	}
}

func TestMazeProjectionIgnoresUnseenBounds(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	r := Renderer{mode: ModeStylized, dungeon: w.Dungeon, chart: chartCamera{open: true, scale: 10}}
	s := w.Snapshot()
	before := view.Discover(r.dungeon, s, 1)
	projection := r.chartProjection(800, 540)
	changed := 0
	for _, room := range r.dungeon.Rooms {
		if !room.Visited && len(r.dungeon.Neighbors(room.ID)) == 1 {
			room.Bounds.Max.X += 10000
			changed++
		}
	}
	if changed == 0 || len(before.Rooms) != 1 || !reflect.DeepEqual(before, view.Discover(r.dungeon, s, 1)) || projection != r.chartProjection(800, 540) {
		t.Fatal("hidden geometry affected map")
	}
}

func TestOrientationFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "Map orientation")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	SetLanguage("ru")
	defer SetLanguage("en")
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	r := New()
	defer r.Close()
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		rl.SetWindowSize(size[0], size[1])
		rl.PollInputEvents()
		for range 2 {
			for _, name := range []string{"training", "maze"} {
				layout := g.Layout
				if name == "training" {
					layout = dungeon.TrainingLayout(15)
				}
				w, err := simulation.NewWorldWithLayout(15, layout)
				if err != nil {
					t.Fatal(err)
				}
				if name == "training" {
					w.EnableTraining("")
				}
				if err = w.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
					t.Fatal(err)
				}
				m, err := w.Dungeon.Public().Install()
				if err != nil {
					t.Fatal(err)
				}
				r.InstallMap(1, m)
				r.Run = protocol.Welcome{Mode: name, Seed: 15, RunID: 1}
				hero := w.Players[1]
				hero.Position = w.Dungeon.Start
				start := hero.Position
				stages := []string{"start", "walk"}
				if name == "maze" {
					stages = append(stages, "exits")
				}
				var seq uint32
				epoch := w.Snapshot().Training.Epoch
				for _, stage := range stages {
					if stage != "start" {
						key, steps := int32(rl.KeyW), 24
						if stage == "exits" {
							key, steps = rl.KeyS, 69
						}
						for range steps {
							seq++
							move := r.movement(keysPressed(key))
							if err = w.ApplyInput(1, protocol.Input{Sequence: seq, Epoch: epoch, Move: move, Aim: move}); err != nil {
								t.Fatal(err)
							}
							w.Step(config.FixedDelta)
							r.UpdateCamera(w.Snapshot(), 1, config.FixedDelta)
						}
					}
					s := w.Snapshot()
					s.RunID = 1
					r.UpdateCamera(s, 1, 1)
					cam := r.Camera()
					direction := protocol.Vec2{X: cam.Target.X - cam.Position.X, Y: cam.Target.Z - cam.Position.Z}.Normalize()
					if direction.Distance(r.movement(keysPressed(rl.KeyW))) > 1e-5 || direction.Perp().Distance(r.movement(keysPressed(rl.KeyD))) > 1e-5 {
						t.Fatal("camera mismatch", r.Mode())
					}
					r.chart.capture(false, true, false)
					overlay := r.MapOverlay(s, 1)
					if stage == "walk" {
						proj := r.chartProjection(float32(size[0]), float32(size[1]))
						if name == "training" {
							proj = r.trainingProjection(float32(size[0]), float32(size[1]))
						}
						delta := rl.Vector2Subtract(proj.point(hero.Position), proj.point(start))
						if delta.Y > -3*proj.scale || math.Abs(float64(delta.X)) > .01 {
							t.Fatal(name, r.Mode(), delta)
						}
						t.Logf("%s %s %d W %.2fm, relative displacement %.2f %.2f px", name, r.Mode(), size[0], start.Distance(hero.Position), delta.X, delta.Y)
					}
					for _, screen := range []string{"game", "map"} {
						r.Draw(s, 1, hero.Position, nil, func() {
							if screen == "map" {
								overlay()
							}
							captureMenu(t, fmt.Sprintf("%s-%d-%s-%s-%s", name, size[0], r.Mode(), stage, screen))
						}, "")
					}
					r.chart.capture(false, true, false)
				}
			}
			r.ToggleMode("")
		}
	}
}
