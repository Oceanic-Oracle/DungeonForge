package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSpiritFrames(t *testing.T) { captureEncounter(t, "spirits") }
func TestSpearFrames(t *testing.T)  { captureEncounter(t, "spears") }
func captureEncounter(t *testing.T, room p.RoomID) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Spirits")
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
	center := m.Room(room).Bounds.Center()
	w.Players[1].Position = center.Add(p.Vec2{X: 1.5, Y: 3.6})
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
						if name == "map" {
							r.trainingMap(s.Players[0])
						}
						if name == "panel" {
							ui := Menu{}
							ui.TrainingPanel(s, s.Players[0], func(p.Action) {})
						}
						captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%d", name, r.Mode(), lang, size[0]), size[0], size[1])
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
	if room == "spears" {
		w.Players[1].Position = center.Add(p.Vec2{X: -3.67})
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		if len(s.Enemies) != 2 {
			t.Fatal(s.Enemies)
		}
		frame("map", s)
		wind, active := config.SpearTiming("spear_lunge")
		for range 80 {
			w.Step(config.FixedDelta)
			s = w.Snapshot()
			for _, e := range s.Enemies {
				if e.State == "spear_lunge" && w.Tick == e.PhaseTick+uint64(wind)-1 {
					frame("windup", s)
				}
				if e.State == "spear_lunge" && w.Tick == e.PhaseTick+uint64(wind+active)-1 {
					frame("strike", s)
					return
				}
			}
		}
		t.Fatal("no lunge")
	}
	seen := map[string]bool{}
	for range 150 {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		if len(s.Enemies) != 2 {
			t.Fatal(s.Enemies)
		}
		e := s.Enemies[0]
		if e.State == "scream" && w.Tick == e.ImpactTick-7 {
			frame("scream", s)
			frame("map", s)
			seen["scream"] = true
		}
		if !seen["fear"] && s.Players[0].Conditions.Active(p.Fear, s.Tick) {
			frame("fear", s)
			frame("panel", s)
			seen["fear"] = true
		}
		// At impact the wave still has zero radius. Capture it mid-expansion.
		if !seen["wave"] && e.State == "scream_end" && w.Tick == e.PhaseTick+4 {
			frame("wave", s)
			seen["wave"] = true
		}
		if w.Tick == config.SpiritScreamWindup+9 {
			if err := w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: "cleanse", Epoch: 1, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
		}
		if e.State == "cast_orb" && e.ImpactTick == w.Tick+3 {
			frame("cast", s)
		}
		if !seen["orb"] && len(s.Projectiles) > 0 && s.Projectiles[0].Life < 2.6 {
			frame("orb", s)
			seen["orb"] = true
		}
		if e.State == "veil" && w.Tick == e.PhaseTick+10 {
			frame("veil", s)
			seen["veil"] = true
		}
	}
	if len(seen) != 5 {
		t.Fatal(seen)
	}
	// Stage close combat and the passing front at a fixed camera distance.
	s := w.Snapshot()
	s.Projectiles = nil
	s.Players[0].Position = center.Add(p.Vec2{Y: 1.4})
	s.Enemies = s.Enemies[:1]
	e := &s.Enemies[0]
	e.State, e.Position, e.Aim = "touch", center, s.Players[0].Position
	e.PhaseTick, e.ImpactTick = s.Tick+2-config.SpiritTouchWindup, s.Tick+2
	frame("touch", s)
	e.Dead, e.State, e.HP, e.PhaseTick, e.ImpactTick = true, "dead", 0, s.Tick-16, 0
	frame("cold", s)
}
