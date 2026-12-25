package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectedGroundContacts(t *testing.T) {
	for _, hz := range []float64{30, 60, 144} {
		for _, dir := range []p.Vec2{{Y: 1}, {Y: -1}, {X: 1}, {X: -1}, {X: .7071, Y: .7071}} {
			var w groundWalk
			var touches [2]int
			for j := 0; j < int(2.2*hz); j++ {
				x := float64(j) / hz
				v := dir.Mul(4)
				at := v.Mul(float32(x))
				tick := 90 + x*p.TickRate
				old := w
				yaw := float32(.20 * math.Sin(x*3))
				w.sample(2, tick, at, v, yaw, .16, 1.98, .17)
				same := w
				w.sample(2, tick, at, v, yaw, .16, 1.98, .17)
				if same != w {
					t.Fatalf("shadow advanced feet: hz=%v", hz)
				}
				for i := range w.sole {
					if w.swing[i] || w.weight != 1 || old.weight != 1 {
						continue
					}
					if old.swing[i] {
						touches[i]++
						continue
					}
					if w.plant[i] != old.plant[i] || w.soleYaw[i] != old.soleYaw[i] || w.height[i] != 0 {
						t.Fatal("stance skated or twisted", hz, dir, j, i, w, old)
					}
					q := w.local(i, at, yaw, .013)
					if spearWorldFoot(at, yaw, q).Distance(w.plant[i]) > .0001 {
						t.Fatal("floor transform", hz, dir)
					}
				}
			}
			if touches[0] < 3 || touches[1] < 3 || abs32(float32(touches[1]-touches[0])) > 1 {
				t.Fatal("unbalanced walk", hz, dir, touches)
			}
			last := w
			w.sample(2, w.tick+1, w.at.Add(p.Vec2{X: 6}), p.Vec2{}, 0, .16, 1.98, .17)
			if w.weight != 0 || w.sole[0].Distance(last.sole[0]) < 4 {
				t.Fatal("teleport dragged the legs")
			}
		}
	}
}

func TestGroundWalkActualActorFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 495, "47e ground contacts")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	w, e := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if e != nil {
		t.Fatal(e)
	}
	w.EnableTraining("")
	if e = w.AddPlayer(1, "Walker", p.Guardian); e != nil {
		t.Fatal(e)
	}
	center := w.Dungeon.Room("spears").Bounds.Center()
	w.Players[1].Position = center
	w.Step(config.FixedDelta)
	r := New()
	defer r.Close()
	m, e := w.Dungeon.Public().Install()
	if e != nil {
		t.Fatal(e)
	}
	r.InstallMap(1, m)
	baseline := w.Snapshot()
	dir := os.Getenv("DUNGEONFORGE_GAIT_FRAMES")
	if dir != "" {
		if e = os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
	}
	for mode := 0; mode < 2; mode++ {
		for j := 0; j < 20; j++ {
			v := p.Vec2{Y: 3.3}
			at := center.Add(v.Mul(float32(j) / 30))
			s := baseline
			s.Players = nil
			s.Enemies = nil
			s.Tick = uint64(100 + j)
			s.SwarmTick = float64(s.Tick)
			for i, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
				h := baseline.Players[0]
				h.ID = p.EntityID(i + 1)
				h.Class = c
				h.Position = at.Add(p.Vec2{X: float32(i-1) * 1.6})
				h.Velocity = v
				h.Aim = p.Vec2{X: .64, Y: 1}.Normalize()
				s.Players = append(s.Players, h)
			}
			for i, k := range []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher, p.Spearman, p.SkeletonCleric} {
				en := baseline.Enemies[0]
				en.ID = p.EntityID(20 + i)
				en.Kind = k
				en.Position = at.Add(p.Vec2{X: (float32(i) - 1.5) * 1.55, Y: -2.3})
				en.Aim = en.Position.Add(s.Players[0].Aim)
				en.Velocity = v
				en.State = "move"
				s.Enemies = append(s.Enemies, en)
			}
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.cameraTarget = worldPosition(at.Add(p.Vec2{Y: -1.3}), .75)
			r.camera.Target = r.cameraTarget
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.8, 4.4, 8.2))
			r.camera.Fovy = 42
			r.Draw(s, 1, at, nil, func() {
				if dir != "" && (j%3 == 0 || j == 19) {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("gait-%d-%02d.png", mode, j))) {
						t.Fatal("capture")
					}
				}
			}, "")
		}
		if r.stylized != nil {
			for _, id := range []p.EntityID{1, 2, 3, 20, 21, 23} {
				pose := r.stylized.actorPoses[id]
				if pose == nil || pose.walk.weight < .99 {
					t.Fatal("missing rendered walk", id)
				}
			}
		} else {
			for _, id := range []p.EntityID{1, 2, 3, 20, 21, 23} {
				if w := r.geometry.walks[id]; w == nil || w.weight < .99 {
					t.Fatal("voxel walk missing", id)
				}
			}
		}
		if r.geometry.spearGaits[22].last < 0 {
			t.Fatal("spear never planted")
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
