package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"runtime"
	"testing"
)

func TestTrainingPassiveFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Training altar")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		rl.SetWindowSize(size[0], size[1])
		rl.PollInputEvents()
		r := New()
		w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err = w.AddPlayer(1, "Hero", p.Cleric); err != nil {
			t.Fatal(err)
		}
		if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Sequence: 1, Epoch: 1, Command: "passive", Passive: p.Passive{ID: config.Blessing, Level: 2}}); err != nil {
			t.Fatal(err)
		}
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		r.Run.Mode = "training"
		ui := Menu{trainingPage: 3}
		for _, scene := range []struct {
			name string
			pos  p.Vec2
		}{
			{"T", p.Vec2{}}, {"map", p.Vec2{}}, {"path", p.Vec2{X: -3, Y: -36}}, {"mosaic", p.Vec2{X: -16, Y: -36}}, {"F", p.Vec2{X: -16, Y: -36}},
		} {
			w.Players[1].Position = scene.pos
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			s.RunID = 1
			h := s.Players[0]
			for range 2 {
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, config.FixedDelta)
					if scene.name == "F" {
						if r.Interaction(s, h) != p.ActionAwaken {
							t.Fatal("missing altar interaction")
						}
						r.OpenAltar(h)
						if !r.AltarOpen(s, h) {
							t.Fatal("closed")
						}
					}
					r.Draw(s, 1, h.Position, nil, func() {
						switch scene.name {
						case "T":
							ui.TrainingPanel(s, h, func(p.Action) {})
						case "map":
							r.trainingMap(h)
						case "F":
							r.DrawAltar(func(p.Action) {})
						}
						captureMenuSize(t, fmt.Sprintf("%s-%s-%d-%s", scene.name, lang, size[0], r.Mode()), size[0], size[1])
					}, "")
					r.CloseAltar()
				}
				r.ToggleMode("")
			}
		}
		r.Close()
	}
}
