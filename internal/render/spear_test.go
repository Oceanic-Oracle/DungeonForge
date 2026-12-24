package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"math"
	"os"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSpearPoseContact(t *testing.T) {
	for _, state := range []string{"thrust", "spear_lunge", "brace", "sweep"} {
		t.Run(state, func(t *testing.T) {
			wind, n := config.SpearTiming(state)
			e := p.EnemyState{ID: 52, State: state, PhaseTick: 314}
			g := new(PrimitiveGeometry)
			root := jointAt(point3{}, 1.13, 0)
			dir := p.Vec2{X: root.M8, Y: root.M10}
			for frame := 0; frame < 4*(wind+n+11); frame++ {
				age := float32(frame) / 4
				tick := float64(e.PhaseTick) + float64(age)
				if age >= float32(wind+n) {
					e.State = "recover"
				}
				action := g.spearMotion(e, tick)
				pose := poseSpear(e, action, tick, rigReaction{})
				if age < float32(wind+n) {
					tip := rl.Vector3Transform(pose.tip, root)
					expected := config.SpearTip(state, dir, age)
					if d := (p.Vec2{X: tip.X, Y: tip.Z}).Distance(expected); !(d < .0001) {
						t.Fatalf("age %.2f tip error %.5f", age, d)
					}
				} else if age < float32(wind+n+10) && action.state != state {
					t.Fatal("lost recovery")
				}
				for i, hand := range pose.hands {
					for _, end := range []point3{hand, pose.shoulders[i]} {
						if d := rl.Vector3Distance(end, pose.elbows[i]); !(abs32(d-.358) < .0001) {
							t.Fatalf("arm %d at %.2f: %.3f", i, age, d)
						}
					}
					if y := pose.feet[i].Y; y < .118 || math.IsNaN(float64(y)) {
						t.Fatalf("foot %d underground %.3f", i, y)
					}
				}
				if d := rl.Vector3Distance(pose.hands[0], pose.tip); !(d > .61 && d < 2.77) {
					t.Fatalf("grip off shaft %.2f at %.2f", d, age)
				}
			}
			if len(g.spearActions) != 0 {
				t.Fatal("action retained after recovery")
			}
		})
	}
}

func checkSpearDeath(t *testing.T, s *StylizedScene) {
	t.Helper()
	e := p.EnemyState{ID: 52, Kind: p.Spearman, State: "sweep", PhaseTick: 82}
	live := poseSpear(e, spearAction{e.State, e.PhaseTick}, 100, rigReaction{})
	g := PrimitiveGeometry{spearStances: map[p.EntityID]spearPose{e.ID: live}}
	e.Dead, e.State, e.PhaseTick = true, "dead", 100
	if start, fall := g.spearDeath(s, e, 100); start != live || fall != 0 {
		t.Fatal("death did not start in the interrupted sweep")
	}
	for i := 0; i <= 60; i++ {
		tick := 100 + float64(i)*.5
		a, fall := g.spearDeath(s, e, tick)
		b, repeat := g.spearDeath(s, e, tick)
		if a != b || fall != repeat {
			t.Fatalf("duplicate draw changed death at tick %.1f", tick)
		}
		if i == 18 && !(a.head.M13 > .52 && a.head.M13 < live.head.M13) {
			t.Fatalf("expected mid-fall at tick %.1f, head height %.2f", tick, a.head.M13)
		}
		for j, foot := range a.feet {
			if foot.Y < .119 || a.knees[j].Y < .072 {
				t.Fatalf("leg below floor at tick %.1f", tick)
			}
		}
	}
	final, fall := g.spearDeath(s, e, 130)
	late, _ := new(PrimitiveGeometry).spearDeath(s, e, 400)
	if len(g.spearStances) != 0 || fall != 1 || final != late || final.head.M13 > .44 || final.tip.Y > .12 || final.shield.M13 > .12 {
		t.Fatal("late snapshot did not preserve the fallen body and equipment")
	}
}

func TestSpearDeath(t *testing.T) { checkSpearDeath(t, nil) }

func TestSpearPoseFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 620, "Spearman")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	SetLanguage("ru")
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Ariadne", p.Ranger); err != nil {
		t.Fatal(err)
	}
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	if r.stylized == nil || r.stylized.cryptActors["skeleton_warrior"] == nil || r.stylized.animations["skeleton_warrior"]["death_a"].FrameCount < 2 {
		t.Fatal("missing warrior death clip")
	}
	center := m.Room("spears").Bounds.Center()
	checkSpearDeath(t, r.stylized)
	w.Players[1].Position = center.Add(p.Vec2{X: -3.67})
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	s.RunID = 1
	if len(s.Enemies) != 2 {
		t.Fatal("missing training pair")
	}
	s.Enemies = s.Enemies[:1]
	s.Tick, s.SwarmTick = 100, 100
	side := v3(-5.5, 1.65, 1)
	for range 2 {
		for _, f := range []struct {
			name, state string
			age         uint64
			eye         point3
			dist        float32
		}{
			{"front", "idle", 0, v3(2.15, 1.34, 3.9), 5},
			{"guard", "idle", 0, v3(-3.52, 1.38, 2.64), 5},
			{"profile", "spear_lunge", 22, side, 5},
			{"extension", "spear_lunge", 30, side, 5},
			{"thrust", "thrust", 15, v3(-4.4, 1.88, 2.1), 5},
			{"sweep-start", "sweep", 13, v3(-3.6, 2.1, 3.4), 5},
			{"sweep-mid", "sweep", 18, v3(-4.6, 1.8, 1.8), 5},
			{"sweep-end", "sweep", 22, v3(-3.6, 2.1, 3.4), 5},
			{"brace", "brace", 10, v3(-5.5, 2.3, 1), 5},
			{"death-00", "dead", 0, v3(-3.8, 2.45, 2.4), 5},
			{"death-04", "dead", 4, v3(-3.8, 2.45, 2.4), 5},
			{"death-09", "dead", 9, v3(-3.8, 2.45, 2.4), 5},
			{"death-14", "dead", 14, v3(-3.8, 2.45, 2.4), 5},
			{"fallen", "dead", 32, v3(-3.8, 2.45, 2.4), 5},
			{"play-sweep", "sweep", 12, point3{}, 1.13},
			{"play-thrust", "thrust", 10, point3{}, 2.25},
			{"play-brace", "brace", 4, point3{}, 2.39},
		} {
			s.Players[0].Position = center.Add(p.Vec2{Y: f.dist})
			e := &s.Enemies[0]
			e.Position = center
			e.State = f.state
			e.PhaseTick = s.Tick - f.age
			e.Dead = f.state == "dead"
			e.Aim = e.Position.Add(p.Vec2{Y: 1})
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			if f.eye.Z > 0 {
				r.cameraTarget = worldPosition(center.Add(p.Vec2{Y: .63}), .88)
				if f.name == "front" || e.Dead {
					r.cameraTarget = worldPosition(center, .88)
				}
				r.camera.Target = r.cameraTarget
				r.camera.Position = rl.Vector3Add(r.camera.Target, f.eye)
			}
			r.Draw(s, 1, center, nil, func() { captureMenuSize(t, f.name+"-"+string(r.Mode()), 1100, 620) }, "")
		}
		r.ToggleMode("")
	}
}
