package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Scripted public snapshots through the client renderer, not a balance playtest.
// The fixed poses and camera offsets are shared by both revisions.
func TestHeroFocusFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Local hero visibility")
	defer rl.CloseWindow()
	rl.SetTargetFPS(0)
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	previous := motion
	defer func() { motion = previous }()
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			for i, scene := range []string{"carpet", "water", "slabs", "glass", "trio", "crowd", "shield-status", "lich-seal", "column-before", "column-behind", "spectating", "fallen", "reduced-motion"} {
				layout := dungeon.Standard()
				room := layout.Room("warrior")
				room.Role = dungeon.RoleCombat
				room.Region = dungeon.Fortress
				at := room.Bounds.Center()
				switch scene {
				case "water":
					room.Region = dungeon.Cistern
					pool := dungeon.Pools(room.PoolLayout())[0]
					at = at.Add(p.Vec2{X: pool.X, Y: pool.Y * room.InlayScale()})
				case "slabs":
					room.Region = dungeon.Catacombs
					at.X += 3.7
				case "glass":
					room.Region = dungeon.Chapel
					at.X += 2.6
				case "column-before", "column-behind":
					layout.Props = append(layout.Props, dungeon.Prop{Kind: dungeon.Column, Position: at, Radius: .72})
					if scene == "column-before" {
						at.X -= 2.2
					} else {
						off := r.mode.cameraOffset(1)
						at = at.Sub(p.Vec2{X: off.X, Y: off.Z}.Normalize().Mul(1.05))
					}
				}
				run := uint64(i + 1)
				r.InstallMap(run, layout)
				motion.reduced = scene == "reduced-motion"
				r.cameraInitialized = false
				h := p.PlayerState{ID: 1, Name: "Hero", Class: p.Guardian, RoomID: room.ID, Position: at, Aim: p.Vec2{X: .4, Y: 1}, Resources: p.Resources{HP: 110, MaxHP: 110}}
				s := p.Snapshot{RunID: run, Tick: 100, SwarmTick: 100, Players: []p.PlayerState{h}, Rooms: []p.RoomState{{ID: room.ID, State: dungeon.RoomActive, Visited: true}}}
				switch scene {
				case "trio", "spectating", "fallen", "reduced-motion", "crowd":
					ally := h
					ally.ID = 2
					ally.Name = "Bow"
					ally.Class = p.Ranger
					ally.Position = at.Add(p.Vec2{X: .65, Y: .27})
					third := h
					third.ID = 3
					third.Name = "Light"
					third.Class = p.Cleric
					third.Position = at.Add(p.Vec2{X: -.72, Y: -.25})
					s.Players = append(s.Players, ally, third)
					if scene == "spectating" || scene == "fallen" {
						s.Players[0].Dead = true
						s.Players[0].Resources.HP = 0
						s.Players[0].Position.X -= 2
						if scene == "fallen" {
							s.Defeat = true
						}
					}
					if scene == "crowd" {
						for j, pos := range []p.Vec2{{X: -1.3, Y: 1.1}, {X: .5, Y: 1.3}, {X: 1.45}, {X: -1.1, Y: -1}, {X: .6, Y: -1.4}} {
							s.Enemies = append(s.Enemies, p.EnemyState{ID: p.EntityID(20 + j), Kind: p.SkeletonWarrior, RoomID: room.ID, Position: at.Add(pos), Aim: at, HP: 40, MaxHP: 50})
						}
					}
				case "shield-status":
					s.Players[0].ShieldUntil = 6
					s.Players[0].StunnedUntil = 4
					s.Players[0].RootedUntil = 4
					s.Areas = []p.Area{{Skill: p.Aegis, Center: at, Radius: 2, Until: 5}}
				case "lich-seal":
					s.Enemies = []p.EnemyState{{ID: 19, Kind: p.Lich, RoomID: room.ID, Position: at.Add(p.Vec2{Y: -4}), HP: 300, MaxHP: 500}}
					s.Lich = &p.LichState{ID: 19, Phase: 2, Action: p.LichCurse, Start: 60, Contact: 110, End: 130, Zones: []p.LichZone{{Kind: p.LichCurse, Position: at.Add(p.Vec2{X: 1}), Radius: 2.6, Start: 70, Impact: 110, End: 165}}}
				case "column-before", "column-behind":
					s.Dashes = []p.DashEffect{{EntityID: 1, From: at.Add(p.Vec2{X: -2}), To: at, StartTick: 97}}
				}
				r.UpdateCamera(s, h.ID, 1./30)
				aim := at.Add(p.Vec2{X: 1.35, Y: .25})
				r.Draw(s, h.ID, aim, nil, nil, "")
				r.Draw(s, h.ID, aim, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					if im == nil || im.Data == nil || im.Width != 800 || im.Height != 540 {
						t.Fatal("invalid framebuffer")
					}
					defer rl.UnloadImage(im)
					if dir != "" && !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("hero-%s-%s.png", mode, scene))) {
						t.Fatal("capture failed")
					}
				}, "")
				if scene == "crowd" && os.Getenv("DUNGEONFORGE_HERO_TIMING") == "1" {
					var times []float64
					for j := 0; j < 35; j++ {
						start := time.Now()
						r.Draw(s, h.ID, aim, nil, nil, "")
						if j >= 5 {
							times = append(times, float64(time.Since(start))/float64(time.Millisecond))
						}
					}
					sort.Float64s(times)
					t.Logf("%s full client frame (5 warmup, n=%d) p50 %.2fms p95 %.2fms", mode, len(times), times[len(times)/2], times[len(times)*95/100])
				}
			}
		}()
	}
}
