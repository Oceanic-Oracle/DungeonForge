package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

// Actual snapshots through both production shaders/camera paths. Test only
// sets the initial position inside the training leaf; no phase/ability forcing.
func TestCaveSpiderFrames50B(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL context")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 600, "Cave spider / 50B")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Guardian", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	room := w.Dungeon.Room("spider")
	h.Position = room.Bounds.Center().Add(p.Vec2{X: -2.7, Y: 1.2})
	scenes := map[string]p.Snapshot{}
	for i := 0; i < 620; i++ {
		if i >= 55 && i < 76 {
			if err := w.ApplyInput(1, p.Input{Sequence: uint32(i + 1), Epoch: 1, Move: p.Vec2{X: 1}, Aim: p.Vec2{X: -1}}); err != nil {
				t.Fatal(err)
			}
		} else if i >= 111 && i < 133 {
			if err := w.ApplyInput(1, p.Input{Sequence: uint32(i + 1), Epoch: 1, Move: p.Vec2{Y: 1}, Aim: p.Vec2{Y: -1}}); err != nil {
				t.Fatal(err)
			}
		} else if i == 76 || i == 133 {
			if err := w.ApplyInput(1, p.Input{Sequence: uint32(i + 1), Epoch: 1, Aim: p.Vec2{X: -1}}); err != nil {
				t.Fatal(err)
			}
		}
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		for _, e := range s.Enemies {
			if e.Kind != p.CaveSpider {
				continue
			}
			age := s.Tick - e.PhaseTick
			if _, ok := scenes[e.State]; !ok && ((e.State == p.SpiderCircle && s.Tick > 8) || (e.State == p.SpiderCrouch && age == 16) || (e.State == p.SpiderLeap && age == 8) || (e.State == p.SpiderLand && age == 2) || (e.State == p.SpiderSpit && age == 20) || (e.State == p.SpiderTraverse && age == 18) || (e.State == p.SpiderDescend && age == 8)) {
				scenes[e.State] = s
			}
		}
		for _, o := range s.Projectiles {
			if o.Kind == p.SilkWad && o.Height > .58 && o.Position.Distance(o.SpawnPosition) > .75 && scenes["wad"].Tick == 0 {
				scenes["wad"] = s
			}
			if o.Kind == p.FloorWeb && o.Life < 3.25 && scenes["net"].Tick == 0 {
				scenes["net"] = s
			}
		}
		if len(scenes) == 9 {
			break
		}
	}
	if len(scenes) != 9 {
		for k, s := range scenes {
			t.Log(k, s.Tick)
		}
		t.Fatalf("missing frames: %d/9", len(scenes))
	}
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			installed, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(1, installed)
			r.Run.Mode = "training"
			r.Run.Seed = 15
			for _, name := range []string{p.SpiderCircle, p.SpiderCrouch, p.SpiderLeap, p.SpiderLand, p.SpiderSpit, "wad", "net", p.SpiderTraverse, p.SpiderDescend} {
				s := scenes[name]
				e := s.Enemies[0]
				r.updateRoomLighting(s)
				r.UpdateCamera(s, 1, 1./30)
				// Inspection camera closer than HUD play view; preserve real walls, torches,
				// heroes, floor material, colours, projectiles, and directional shadow.
				target := e.Position
				if name == "wad" || name == "net" {
					for _, o := range s.Projectiles {
						if o.Kind == p.FloorWeb || o.Kind == p.SilkWad {
							target = spiderCameraBlend(e.Position, o.Position, .65)
							if name == "net" {
								target = o.Position
							}
							break
						}
					}
				}
				at := worldPosition(target, .60)
				if name == "net" {
					at.Y = -.29
				}
				r.camera.Target = at
				offset := v3(2.6, 4.0, 4.6)
				if e.Spider.Grip > .05 {
					n := e.Spider.Normal
					offset = v3(4.5*n.X+1.6*n.Y, 2.7, 4.5*n.Y-1.6*n.X)
				}
				r.camera.Position = rl.Vector3Add(at, offset)
				r.cameraTarget = at
				r.Draw(s, 1, s.Players[0].Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					pix := unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4)
					n := 0
					for i := 0; i < len(pix); i += 4 {
						if pix[i] > 24 && pix[i+1] > 20 {
							n++
						}
					}
					if n < 12000 {
						t.Fatalf("blank %s %s: %d", mode, name, n)
					}
					path := filepath.Join(dir, fmt.Sprintf("spider-%s-%s.png", mode, name))
					if !rl.ExportImage(*im, path) {
						t.Fatal(path)
					}
				}, "")
				t.Logf("%s %-16s tick=%d actor=(%.2f,%.2f) lift=%.2f", mode, name, s.Tick, e.Position.X, e.Position.Y, e.Spider.Lift)
			}
		}()
	}
}
func spiderCameraBlend(a, b p.Vec2, v float32) p.Vec2 { return a.Add(b.Sub(a).Mul(v)) }
