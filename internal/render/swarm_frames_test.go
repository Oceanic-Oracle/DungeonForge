package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"encoding/gob"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSwarmFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(960, 540, "Swarm")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	s := protocol.Snapshot{Tick: 20}
	for i := 0; i < 8; i++ {
		k := protocol.BoneRat
		if i >= 6 {
			k = protocol.ExplodingSkull
		}
		pos := protocol.Vec2{X: float32(i%3)*1.5 - 1.5, Y: float32(i/3)*1.65 - 1.65}
		s.Enemies = append(s.Enemies, protocol.EnemyState{ID: protocol.EntityID(i + 10), Kind: k, Position: pos, Aim: pos.Add(protocol.Vec2{X: .4, Y: 1})})
	}
	frame := func(name string) {
		r.updateRoomLighting(s)
		if a := r.stylized; a != nil {
			a.Update(s, r.camera, r.cameraTarget, 1.0/30)
			a.RenderShadows(s, r.cameraTarget, r.geometry)
		}
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		rl.BeginMode3D(r.camera)
		r.drawDungeon(s)
		r.drawTelegraphs(s)
		r.drawEntities(s)
		rl.EndMode3D()
		if dir != "" && name != "" {
			rl.DrawText(fmt.Sprintf("%s   %.3f s", name, float32(s.Tick)/30), 14, 14, 20, rl.White)
			rl.DrawRenderBatchActive()
			im := rl.LoadImageFromScreen()
			if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%s-%s-%03d.png", r.Mode(), name, s.Tick))) {
				t.Fatal(name)
			}
			rl.UnloadImage(im)
		}
		rl.EndDrawing()
	}
	for pass := 0; pass < 2; pass++ {
		r.UpdateCamera(protocol.Snapshot{Players: []protocol.PlayerState{{ID: 1}}}, 1, 1)
		for range 5 {
			frame("")
		}
		start := time.Now()
		for range 40 {
			frame("")
		}
		t.Logf("%s %.2f ms/frame", r.Mode(), float64(time.Since(start).Microseconds())/40000)
		frame("wave")
		fov := r.camera.Fovy
		saved := s
		if dir != "" {
			center := r.dungeon.Room("start").Bounds.Center()
			center.X = r.dungeon.Room("start").Bounds.Min.X + 2.35
			center.Y += 1.65
			r.cameraTarget = worldPosition(center, 0)
			r.camera.Target = worldPosition(center, .45)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2, 6, 6))
			r.camera.Fovy = 44
			for _, tick := range []uint64{6, 20, 25, 39, 43, 46, 52} {
				s = skullFrame(center, tick)
				frame("skull")
				if tick >= 43 {
					s.Enemies = append(s.Enemies, skullFrame(center.Add(protocol.Vec2{X: 1.55, Y: -1}), tick-9).Enemies[0])
					second := &s.Enemies[1]
					second.ID++
					second.PhaseTick += 9
					second.ImpactTick += 9
					frame("pack")
				}
			}
			s = saved
			r.cameraTarget = v3(0, 0, 0)
		}
		s.Enemies = []protocol.EnemyState{s.Enemies[0], s.Enemies[6]}
		for i := range s.Enemies {
			e := &s.Enemies[i]
			e.Position = protocol.Vec2{X: float32(i)*1.3 - .65}
			e.Aim = e.Position.Add(protocol.Vec2{X: .7, Y: 1})
		}
		r.camera.Position = v3(.1, 1.65, 4)
		r.camera.Target = v3(0, .68, 0)
		r.camera.Fovy = 24
		frame("close")
		if trace := os.Getenv("SWARM_REPLAY"); trace != "" {
			for _, name := range []string{"bite", "bone_rat", "exploding_skull", "pursuit", "maze"} {
				paths, err := filepath.Glob(filepath.Join(trace, name+"-*.gob"))
				if (name == "pursuit" || name == "maze") && len(paths) == 0 && err == nil {
					continue
				}
				if err != nil || len(paths) < 2 {
					t.Fatal(name, err)
				}
				d := dungeon.Standard()
				if name == "maze" {
					g, err := dungeon.GenerateMaze(1)
					if err != nil {
						t.Fatal(err)
					}
					d, err = g.Layout.NewDungeon()
					if err != nil {
						t.Fatal(err)
					}
				}
				r.InstallMap(0, d)
				r.camera.Fovy = fov

				r.cameraInitialized = false
				interp := view.NewInterpolator()
				for i, path := range paths {
					f, err := os.Open(path)
					if err != nil {
						t.Fatal(err)
					}
					var snap protocol.Snapshot
					err = gob.NewDecoder(f).Decode(&snap)
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
					now := time.Unix(0, int64(i)*int64(time.Second)/15)
					interp.Add(snap, now)
					if i == 0 {
						continue
					}
					for j := 0; j < 2; j++ {
						s = interp.Sample(1, now.Add(time.Duration(j)*time.Second/30))
						r.UpdateCamera(s, 1, 1.0/30)
						frame(fmt.Sprintf("%s-%03d", name, (i-1)*2+j))
					}
				}
			}
			r.InstallMap(0, dungeon.Standard())
		}
		if os.Getenv("SWARM_SEQUENCE") != "" {
			s.Enemies = s.Enemies[:1]
			e := &s.Enemies[0]
			e.Position = protocol.Vec2{}
			for i := 0; i <= 60; i++ {
				s.Tick = uint64(i)
				a := 2 * math.Pi * float64(i) / 60
				e.Aim = protocol.Vec2{X: float32(math.Sin(a)), Y: float32(math.Cos(a))}
				frame("spin")
			}
			r.camera.Position = v3(.2, 4, 5)
			r.camera.Fovy = 39
			for i := 0; i <= 90; i++ {
				s.Tick = uint64(i)
				a := 2 * math.Pi * float64(i) / 90
				e.Position = protocol.Vec2{X: float32(2 * math.Sin(a)), Y: float32(math.Sin(2 * a))}
				e.Velocity = protocol.Vec2{X: float32(4 * math.Cos(a)), Y: float32(4 * math.Cos(2*a))}
				e.Aim = e.Position.Add(e.Velocity.Normalize())
				frame("eight")
			}
			s.Enemies = []protocol.EnemyState{{Kind: protocol.ExplodingSkull, ID: 80, State: "dead", Dead: true, PhaseTick: 1}}
			for i := 1; i <= 21; i++ {
				s.Tick = uint64(i)
				frame("disarm")
			}
			if trace := os.Getenv("SWARM_TRACE"); trace != "" {
				paths, err := filepath.Glob(filepath.Join(trace, "*.gob"))
				if err != nil || len(paths) == 0 {
					t.Fatal("missing traces", err)
				}
				maze := false
				for _, path := range paths {
					f, err := os.Open(path)
					if err != nil {
						t.Fatal(err)
					}
					s = protocol.Snapshot{}
					err = gob.NewDecoder(f).Decode(&s)
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
					name := filepath.Base(path)
					name = name[:strings.LastIndex(name, "-")]
					if name == "maze" {
						if !maze {
							g, err := dungeon.GenerateMaze(1)
							if err != nil {
								t.Fatal(err)
							}
							d := dungeon.Dungeon(g.Layout)
							r.InstallMap(0, &d)
							maze = true
						}
						for _, q := range r.dungeon.Rooms {
							if len(q.Waves) > 0 {
								r.cameraTarget = worldPosition(q.Bounds.Center(), 0)
								break
							}
						}
						r.camera.Position = rl.Vector3Add(r.cameraTarget, v3(4, 17, 11))
						r.camera.Target = r.cameraTarget
						r.camera.Fovy = 50
					} else {
						// Recenter the open-lane recording on the standard floor.
						offset := s.Players[0].Position.Add(s.Enemies[0].Position).Mul(.5)
						for j := range s.Enemies {
							a := &s.Enemies[j]
							a.Position = a.Position.Sub(offset)
							a.Aim = a.Aim.Sub(offset)
							a.SwarmPoint = a.SwarmPoint.Sub(offset)
						}
						s.Players[0].Position = s.Players[0].Position.Sub(offset)
						s.Rooms = nil
						r.cameraTarget = v3(0, 0, 0)
						r.camera.Target = v3(0, .35, 0)
						r.camera.Position = v3(.1, 6, 6)
						r.camera.Fovy = 43
					}
					frame(name)
				}
				r.InstallMap(0, dungeon.Standard())
			}

		}
		s = saved
		r.ToggleMode("")
	}
}

// Staged at the west wall, with the same nine-tick spacing as the server queue.
func skullFrame(center protocol.Vec2, tick uint64) protocol.Snapshot {
	const start = 10
	const impact = start + config.SkullWindupTicks
	dir := protocol.Vec2{X: -.32, Y: .95}.Normalize()
	e := protocol.EnemyState{ID: 81, Kind: protocol.ExplodingSkull, State: "move", Position: center.Sub(dir.Mul(2)), Velocity: dir.Mul(5)}
	if tick >= start {
		e.PhaseTick, e.ImpactTick, e.SwarmPoint = start, impact, center
		e.State = "track"
		e.Velocity = dir.Mul(3)
		e.Position = center.Sub(dir.Mul(2 - .1*min(float32(tick-start), config.SkullTrackTicks)))
		if tick >= start+config.SkullTrackTicks {
			e.State = "fuse"
			e.Velocity = protocol.Vec2{}
		}
		if tick > impact-config.SkullFlightTicks {
			e.State = "dive"
			e.Velocity = dir.Mul(.6 * protocol.TickRate / config.SkullFlightTicks)
			e.Position = center.Sub(dir.Mul(.6 * max(0, float32(impact)-float32(tick)) / config.SkullFlightTicks))
		}
		if tick >= impact {
			e.State = "exploded"
			e.Dead = true
			e.Velocity = protocol.Vec2{}
		}
	}
	e.Aim = e.Position.Add(dir)
	return protocol.Snapshot{Tick: tick, Enemies: []protocol.EnemyState{e}, Players: []protocol.PlayerState{{ID: 1, Class: protocol.Guardian, Position: center.Add(protocol.Vec2{X: 1.15, Y: .4}), Aim: protocol.Vec2{X: -1}}}}
}
