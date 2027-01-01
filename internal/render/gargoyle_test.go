package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"runtime"
	"testing"
)

func TestGargoyleCarvingsAndDisguise(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		kit := carveGargoyleActor(voxel)
		count := 0
		for i, b := range kit {
			if len(b.vertices) < 9 || len(b.vertices) != len(b.normals) || len(b.paint)*3 != len(b.vertices)*4 {
				t.Fatal(i)
			}
			count += len(b.vertices) / 9
			for _, v := range b.vertices {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatal(i, v)
				}
			}
		}
		t.Logf("voxel=%v, %d vertex-painted triangles, %d articulated meshes", voxel, count, len(kit))
	}
	if gargoyleHasPlate(p.EnemyState{Kind: p.Gargoyle, State: p.GargoyleStone}) || !gargoyleHasPlate(p.EnemyState{Kind: p.Gargoyle, State: p.GargoyleWake}) {
		t.Fatal("disguise leaked HP / wake suppressed")
	}
}
func TestGargoyleNativeFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const width, height = 896, 504
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(width, height, "Carved sentry / v20")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Test", p.Guardian); err != nil {
		t.Fatal(err)
	}
	public, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, public)
	room := w.Dungeon.Room("gargoyle")
	home := room.Spawns[0].Position
	c := room.Bounds.Center()
	h := w.Players[1]
	h.Position = c
	frames := map[string]p.Snapshot{}
	for range 520 {
		if w.Tick == 5 {
			h.Position = home.Add(p.Vec2{Y: 2.1})
		}
		if len(frames["flight"].Enemies) > 0 && len(frames["landing"].Enemies) == 0 {
			h.Position = home.Add(p.Vec2{X: -6.50, Y: 4.7})
		}
		if w.Tick == 91 {
			h.Position = home.Add(p.Vec2{X: -3.8, Y: 4.7})
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		if len(s.Enemies) != 1 {
			t.Fatal("missing actor", s.Tick)
		}
		e := s.Enemies[0]
		age := s.Tick - e.PhaseTick
		switch {
		case e.State == p.GargoyleStone:
			frames["stone"] = s
		case e.State == p.GargoyleWake && age == 17:
			frames["wake"] = s
		case e.State == p.GargoyleWing && age == 12:
			if _, ok := frames["wing"]; !ok {
				frames["wing"] = s
			}
		case e.State == p.GargoyleLeap && e.ImpactTick-s.Tick == 6:
			frames["flight"] = s
		case e.State == p.GargoyleLand && age == 4:
			frames["landing"] = s
		}
		if len(frames) == 5 {
			break
		}
	}
	if len(frames) != 5 {
		for k := range frames {
			t.Log(k)
		}
		t.Fatal("missing action")
	}
	for range 2 {
		for _, name := range []string{"gameplay", "gameplay-revealed", "court", "stone", "wake", "wing", "flight", "landing"} {
			s := frames[name]
			if name == "gameplay-revealed" {
				s = frames["wing"]
			}
			if name == "court" || name == "gameplay" {
				s = frames["stone"]
			}
			gameplay := name == "gameplay" || name == "gameplay-revealed"
			r.camera.Fovy = 48
			if r.stylized != nil {
				r.camera.Fovy = 43
			}
			r.UpdateCamera(s, 1, 1)
			r.updateRoomLighting(s)
			e := s.Enemies[0]
			if !gameplay {
				r.cameraTarget = worldPosition(e.Position, 0)
				r.camera.Target = worldPosition(e.Position, 1.21+1.50*gargoylePose(e, swarmTime(s)).flight)
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(4.0, 2.15, 5.25))
				r.camera.Fovy = 34
				if name == "flight" || name == "landing" {
					dir := e.Aim.Sub(e.Position).Normalize()
					view := dir.Mul(5.2).Add(dir.Perp().Mul(3.1))
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(view.X, 2.1, view.Y))
				}
			}
			if name == "court" {
				r.camera.Target = worldPosition(c, .36)
				r.cameraTarget = worldPosition(c, 0)
				r.camera.Position = rl.Vector3Add(r.camera.Target, v3(-4.2, 11.0, 12.4))
				r.camera.Fovy = 53
			}
			if a := r.stylized; a != nil {
				a.Update(s, r.camera, r.cameraTarget, config.FixedDelta)
				a.RenderShadows(s, r.cameraTarget, r.geometry)
			}
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x282731))
			rl.BeginMode3D(r.camera)
			r.drawDungeon(s)
			r.drawTelegraphs(s)
			r.drawEntities(s)
			rl.EndMode3D()
			if gameplay {
				r.drawHealthBars(s, 1)
			}
			rl.DrawRenderBatchActive()
			captureMenuSize(t, "gargoyle-"+name+"-"+string(r.Mode()), width, height)
			rl.EndDrawing()
		}
		r.ToggleMode("")
	}
}
