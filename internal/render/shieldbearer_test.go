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

func TestGuardPoseContact50A(t *testing.T) {
	for _, st := range []string{config.GuardRaised, config.GuardBash, config.GuardBreak, config.GuardOpen} {
		for i := 0; i <= 224; i++ {
			tick := float64(50) + float64(i)/4
			e := p.EnemyState{ID: 52, State: st, PhaseTick: 50, Aim: p.Vec2{Y: 1}}
			a := guardPose(e, tick, rigReaction{}, spearFootTargets(e, spearAction{}, tick))
			for j := 0; j < 2; j++ {
				if d := rl.Vector3Distance(a.hands[j], a.elbows[j]); math.Abs(float64(d-.386)) > .0001 {
					t.Fatal(st, tick, "floating grip", j, d)
				}
			}
			if d := rl.Vector3Distance(a.hands[0], a.tip); abs32(d-.60) > .0001 {
				t.Fatal(st, "mace not gripped", d)
			}
			if st == config.GuardRaised || st == config.GuardBash && i == 4*(config.GuardWindTicks+config.GuardDriveTicks-1) {
				face := jointPoint(a.shield, 0, 0, boardZ)
				want := float32(config.GuardFront)
				if st == config.GuardBash {
					want = config.GuardBashReach
				}
				if abs32(face.Z-want) > .002 || abs32(face.X-config.GuardOffset) > .002 {
					t.Fatalf("%s age %.2f model board %v vs. collider X %.3f Z %.3f", st, tick-50, face, config.GuardOffset, want)
				}
			}
		}
	}
}

// All captures are immutable public snapshots generated in the ordinary room.
// The camera alone is moved for detail views; enemy poses, hits and HP aren't injected.
func TestGuardFrames50A(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1100, 620, "Watch")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	SetLanguage("ru")
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	frames := make(map[string]p.Snapshot)
	for _, class := range []p.ClassID{p.Guardian, p.Ranger} {
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err := w.AddPlayer(1, "Ariadne", class); err != nil {
			t.Fatal(err)
		}
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		h := w.Players[1]
		r0 := w.Dungeon.Room("shieldbearer")
		h.Position = r0.Bounds.Center().Add(p.Vec2{X: 5})
		for i := 0; i < 30*36; i++ {
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			s.RunID = 1
			s.SwarmTick = float64(s.Tick)
			var e p.EnemyState
			for _, it := range s.Enemies {
				if it.Kind == p.Shieldbearer {
					e = it
				}
			}
			if e.ID == 0 {
				break
			}
			age := s.Tick - e.PhaseTick
			save := func(name string) {
				if _, ok := frames[name]; !ok {
					frames[name] = s
					t.Logf("%s: %s tick %d age %d", name, class, s.Tick, age)
				}
			}
			if e.State == config.GuardRaised && age >= 4 && class == p.Guardian {
				save("raised")
			}
			if e.State == config.GuardBash && age == config.GuardWindTicks-2 {
				save("windup")
			}
			if e.State == config.GuardBash && age == config.GuardWindTicks+config.GuardDriveTicks-1 {
				save("impact")
			}
			if e.State == config.GuardOpen && age == 10 {
				save("open")
			}
			if e.State == config.GuardBreak && age == 8 {
				save("broken")
			}
			if e.Dead && age >= 36 {
				save("fallen")
				break
			}
			for _, hit := range s.Hits {
				if hit.TargetID == e.ID && hit.Absorbed > 0 && hit.Tick == s.Tick {
					save("block")
				}
			}
			h = w.Players[1]
			if h == nil || h.Dead {
				break
			}
			delta := e.Position.Sub(h.Position)
			dir := delta.Normalize()
			move := p.Vec2{}
			if class == p.Guardian {
				if delta.Length() > 1.12 {
					move = dir
				}
			} else if delta.Length() > 5 {
				move = dir
			}
			if err := w.ApplyInput(1, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: dir, Epoch: s.Training.Epoch}); err != nil {
				t.Fatal(err)
			}
			if h.AttackCooldown <= 0 && !e.Dead && (class == p.Ranger || i > 80 && delta.Length() < 1.55) {
				_ = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1, Epoch: s.Training.Epoch})
			}
		}
	}
	for range 2 {
		for _, isolated := range []bool{false, true} {
			for _, name := range []string{"raised", "windup", "impact", "open", "block", "broken", "fallen", "play"} {
				s, ok := frames[name]
				if name == "play" && isolated {
					continue
				}
				if name == "play" {
					s, ok = frames["raised"]
				}
				if !ok {
					t.Fatalf("missing live state %s", name)
				}
				var e p.EnemyState
				for _, enemy := range s.Enemies {
					if enemy.Kind == p.Shieldbearer {
						e = enemy
					}
				}
				prefix := "shield-"
				if isolated {
					// Optional model inspection render: suppress other actors only.
					// Keep the room lit and the player's HUD/room identity by moving
					// its diagnostic copy behind the lens, outside the frustum.
					// The seven paired unsuppressed frames are captured separately.
					prefix = "detail-"
					s.Players = append([]p.PlayerState(nil), s.Players...)
					hero := &s.Players[0]
					hero.Position = e.Position.Add(e.Aim.Sub(e.Position).Normalize().Mul(6))
					s.Enemies = []p.EnemyState{e}
					s.Projectiles = nil
					s.Traps = nil
				}
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				if name != "play" {
					f := e.Aim.Sub(e.Position).Normalize()
					side := p.Vec2{X: f.Y, Y: -f.X}
					// Do not line up the QA camera with the front hero: a closed
					// shield is supposed to screen its owner, not the camera.
					towardHero := s.Players[0].Position.Sub(e.Position)
					sign := float32(-1)
					if towardHero.Dot(side) < 0 {
						sign = 1
					}
					eye := f.Mul(1.30).Add(side.Mul(3.77 * sign))
					if name == "raised" || name == "broken" {
						eye = f.Mul(3.1).Add(side.Mul(2.65 * sign))
					}
					if isolated {
						eye = f.Mul(2.95).Add(side.Mul(-3.28))
					}
					r.cameraTarget = worldPosition(e.Position, .89)
					r.camera.Target = r.cameraTarget
					r.camera.Position = rl.Vector3Add(r.camera.Target, worldPosition(eye, 1.34))
					r.camera.Projection = rl.CameraPerspective
					r.camera.Fovy = 38
				}
				r.Draw(s, 1, e.Position, nil, func() { captureMenuSize(t, prefix+name+"-"+string(r.Mode()), 1100, 620) }, "")
			}
		}
		r.ToggleMode("")
	}
}
