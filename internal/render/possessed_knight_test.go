package render

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	sim "dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"runtime"
	"testing"
)

func TestKnightRigAndContact50C(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		parts := carveKnight(voxel)
		n := 0
		for i, q := range parts {
			if len(q.vertices) < 9 || len(q.vertices) != len(q.normals) || len(q.paint) != 4*len(q.vertices)/3 {
				t.Fatal(i)
			}
			n += len(q.vertices) / 9
			for _, v := range q.vertices {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatal("nonfinite", i)
				}
			}
		}
		t.Logf("voxel=%t mesh triangles=%d", voxel, n)
	}
	maxarm := float32(0)
	for _, state := range []string{c.KnightAdvance, c.KnightGuard, c.KnightFirst, c.KnightSecond, c.KnightRiposte, c.KnightOpen, c.KnightMiss} {
		for i := 0; i <= 36*4; i++ {
			t0 := float32(i) / 4
			e := p.EnemyState{ID: 91, State: state, Velocity: p.Vec2{Y: 2.5}, PhaseTick: 125, Aim: p.Vec2{Y: 1}}
			k := knightPose(e, float64(t0)+125)
			for j := 0; j < 2; j++ {
				target := jointPoint(k.sword, 0, float32(j*2-1)*.128, 0)
				if rl.Vector3Distance(target, k.hands[j]) > .00001 {
					t.Fatal("hovering hand", state, i, j)
				}
				maxarm = max(maxarm, rl.Vector3Distance(k.shoulders[j], k.hands[j]))
				if d := rl.Vector3Distance(k.hands[j], k.elbows[j]); d > .488 {
					t.Fatal("overextended hand", state, i, j, d)
				}
			}
			for _, at := range []float32{c.KnightBladeBase, c.KnightBladeTip} {
				pos := p.Vec2{X: 13, Y: -11}
				dir := p.Vec2{X: .51, Y: .86}.Normalize()
				m := jointAt(worldPosition(pos, 0), float32(math.Atan2(float64(dir.X), float64(dir.Y))), 0)
				pt := rl.Vector3Transform(jointPoint(k.sword, 0, at, 0), m)
				ground := p.Vec2{X: pt.X, Y: pt.Z}
				if d := ground.Distance(c.KnightSword(state, t0).Ground(pos, dir, at)); d > .000005 {
					t.Fatal("collision/render split", state, i, d)
				}
			}
		}
	}
	t.Logf("1015 poses, max shoulder-grip %.4fm", maxarm)
}

// Real authoritative public snapshots in an ordinary training leaf. The artistic
// close-up changes only camera pose; actor, lights, fog, contacts and geometry remain real.
func TestKnightDuelFrames50C(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "Knight 50C")
	defer rl.CloseWindow()
	rl.SetTargetFPS(0)
	defer LoadUIFont()()
	w, err := sim.NewWorldWithLayout(15, d.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Duelist", p.Ranger); err != nil {
		t.Fatal(err)
	}
	hall := w.Dungeon.Room("possessed_knight")
	h := w.Players[1]
	h.Position = hall.Bounds.Center().Add(p.Vec2{X: 1.55, Y: 1.23})
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	frames := map[string]p.Snapshot{}
	order := []string{"gather-guard", "parry", "first-gather", "first-cut", "second-gather", "second-cut", "recovery", "counter-tell", "lunge", "fallen"}
	for i := 0; i < 1400; i++ {
		w.Step(c.FixedDelta)
		s := w.Snapshot()
		if len(s.Enemies) != 1 {
			t.Fatalf("expected one knight %v", s.Enemies)
		}
		e := s.Enemies[0]
		age := int(s.Tick - e.PhaseTick)
		key := ""
		switch e.State {
		case c.KnightGuard:
			if age == 8 {
				key = "gather-guard"
			}
			if age == 21 {
				key = "parry"
			}
		case c.KnightFirst:
			if age == 16 {
				key = "first-gather"
			}
			if age == 23 {
				key = "first-cut"
			}
		case c.KnightSecond:
			if age == 15 {
				key = "second-gather"
			}
			if age == 21 {
				key = "second-cut"
			}
		case c.KnightMiss, c.KnightOpen:
			if age == 9 {
				key = "recovery"
			}
		case c.KnightRiposte:
			if age == 12 {
				key = "counter-tell"
			}
			if age == 22 {
				key = "lunge"
			}
		}
		if e.Dead && age >= 17 {
			key = "fallen"
		}
		if key != "" {
			if _, ok := frames[key]; !ok {
				frames[key] = s
			}
		}
		if len(frames) == len(order) {
			break
		}
		if h.Dead {
			t.Fatal("fixture died", w.Tick, len(frames))
		}
		dir := e.Position.Sub(h.Position).Normalize()
		if err = w.ApplyInput(h.ID, p.Input{Epoch: 1, Sequence: h.Input.Sequence + 1, Aim: dir}); err != nil {
			t.Fatal(err)
		}
		// Wait through the first guard and full paired cuts; shoot into the second
		// guard on its visible tell. After recording its response, finish normally.
		if (!e.Dead && e.State == c.KnightGuard && age == 13 && frames["second-cut"].Tick > 0) || frames["lunge"].Tick > 0 && !e.Dead && !h.AttackPending && h.AttackCooldown <= 0 {
			_ = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Epoch: 1, Sequence: h.LastActionSequence + 1})
		}
	}
	if len(frames) != len(order) {
		for _, k := range order {
			if frames[k].Tick == 0 {
				t.Log("missing", k)
			}
		}
		t.Fatal("incomplete authoritative series", len(frames))
	}
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			r.InstallMap(1, m)
			r.Run.Mode = "training"
			for _, key := range order {
				s := frames[key]
				s.RunID = 1
				e := s.Enemies[0]
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				for _, closeup := range []bool{false, true} {
					suffix := "game"
					if closeup {
						suffix = "detail"
						r.cameraTarget = worldPosition(e.Position, .98)
						r.camera.Target = r.cameraTarget
						r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.50, 1.51, 3.37))
						r.camera.Fovy = 42
					}
					r.Draw(s, 1, hall.Bounds.Center(), nil, func() { captureMenuSize(t, fmt.Sprintf("50C-%s-%s-%s", mode, key, suffix), 800, 540) }, "")
				}
				if key == "first-gather" || key == "parry" || key == "lunge" || key == "recovery" {
					// Actor inspection, explicitly separate from the untouched play and detail
					// captures: shift only the diagnostic copy of the shooter out of the lens.
					hero := s.Players[0]
					face := e.Aim.Sub(e.Position).Normalize()
					hero.Position = e.Position.Add(face.Mul(7))
					portrait := s
					portrait.Players = []p.PlayerState{hero}
					r.cameraTarget = worldPosition(e.Position, .77)
					r.camera.Target = r.cameraTarget
					eye := face.Mul(4.65).Add(p.Vec2{X: face.Y, Y: -face.X}.Mul(-1.3))
					r.camera.Position = rl.Vector3Add(r.camera.Target, worldPosition(eye, 1.61))
					r.camera.Fovy = 42
					r.Draw(portrait, 1, e.Position, nil, func() { captureMenuSize(t, fmt.Sprintf("50C-%s-%s-studio", mode, key), 800, 540) }, "")
				}
				if key == "parry" || key == "fallen" || key == "second-cut" {
					r.cameraTarget = worldPosition(e.Position, .91)
					r.camera.Target = r.cameraTarget
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(-3.65, 2.13, -1.7))
					r.camera.Fovy = 42
					r.Draw(s, 1, hall.Bounds.Center(), nil, func() { captureMenuSize(t, fmt.Sprintf("50C-%s-%s-back", mode, key), 800, 540) }, "")
				}

			}
			// Check the two supported languages at both working resolutions;
			// this is the in-game camera, not the inspection portrait.
			ss := frames["parry"]
			ss.RunID = 1
			for _, width := range []int{800, 1280} {
				height := 540
				if width == 1280 {
					height = 720
				}
				resizeCaptureWindow(t, width, height)
				r.cameraInitialized = false
				r.UpdateCamera(ss, 1, 1)
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.Draw(ss, 1, hall.Bounds.Center(), nil, func() { captureMenuSize(t, fmt.Sprintf("50C-%s-parry-%s-%d", mode, lang, width), width, height) }, "")
				}
			}
			resizeCaptureWindow(t, 800, 540)
			SetLanguage("en")
		}()
	}
}
