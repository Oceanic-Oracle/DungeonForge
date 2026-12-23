package render

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestUndeadIdleContinuity(t *testing.T) {
	for _, rate := range []float32{.17, .67, .69, .77, .95, 1} {
		for _, phase := range []float64{600, 200 * math.Pi} {
			left := animSin(rate * undeadIdlePhase(phase-.001))
			right := animSin(rate * undeadIdlePhase(phase+.001))
			if math.Abs(float64(right-left)) > .0022 {
				t.Fatalf("idle jump at phase %v, rate %v: %v -> %v", phase, rate, left, right)
			}
		}
	}
}

func TestGhoulFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Ghoul")
	defer rl.CloseWindow()
	defer LoadUIFont()()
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
	center := m.Room("ghoul").Bounds.Center()
	w.Players[1].Position = center.Add(p.Vec2{Y: 5})
	cmd := func(command string, seq uint32) {
		if err := w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: command, Epoch: 1, Sequence: seq}); err != nil {
			t.Fatal(err)
		}
	}
	cmd("immortal", 1)
	frame := func(name string, s p.Snapshot) {
		s.RunID = 1
		for range 2 {
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, 1)
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.Draw(s, 1, center, nil, func() {
						if name == "panel" {
							ui := Menu{}
							ui.TrainingPanel(s, s.Players[0], func(p.Action) {})
						}
						if name == "infection" {
							for _, b := range badges(s.Players[0], frameTime(s)) {
								if b.kind == p.Infection {
									drawConditionHint(b, int32(badgeRect(0).Y))
								}
							}
						}
						captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%d", name, r.Mode(), lang, size[0]), size[0], size[1])
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
	const bite = 1 + config.GhoulWindup + config.GhoulFlight
	for i := 1; i <= bite+245; i++ {
		w.Step(config.FixedDelta)
		switch i {
		case 1 + config.GhoulTrackTicks + 2:
			frame("warning", w.Snapshot())
			frame("panel", w.Snapshot())
		case 1 + config.GhoulWindup + config.GhoulFlight/2:
			frame("jump", w.Snapshot())
		case bite + 2:
			if !w.Snapshot().Players[0].Conditions.Active(p.Infection, w.Tick) {
				t.Fatal("bite missed")
			}
			cmd("infect_ally", 2)
			frame("infection", w.Snapshot())
		case bite + 245:
			s := w.Snapshot()
			if !transformed(s, s.Players[1].ID) {
				t.Fatal("no zombie")
			}
			frame("turned", s)
			for i := range s.Enemies {
				if s.Enemies[i].Kind == p.Ghoul {
					e := s.Enemies[i]
					e.State = "devour"
					e.Position = center
					e.Aim = center.Add(p.Vec2{Y: 1})
					e.PhaseTick = s.Tick - config.GhoulDevourTicks/2
					e.ImpactTick = e.PhaseTick + config.GhoulDevourTicks
					e.HP = 19
					meal := s
					e.HealTargetID = 800
					meal.Enemies = []p.EnemyState{e, {ID: e.HealTargetID, Kind: p.BoneRat, Dead: true, State: "dead", Position: e.Aim, Aim: e.Aim.Add(p.Vec2{X: 1}), PhaseTick: e.PhaseTick - 10}}
					frame("devour", meal)
				}
			}
			// Stage a lineup to compare the three sets of recovered gear.
			s.Enemies = nil
			for i, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
				pos := center.Add(p.Vec2{X: float32(i-1) * 3, Y: 1})
				s.Enemies = append(s.Enemies, p.EnemyState{ID: p.EntityID(501 + i), Kind: p.Zombie, FormerID: s.Players[1].ID, FormerName: string(class), FormerClass: class, Position: pos, Aim: pos.Add(p.Vec2{Y: 1}), HP: 48, MaxHP: 48})
			}
			frame("gear", s)
		}
	}
}
