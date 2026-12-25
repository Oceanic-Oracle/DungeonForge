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

func TestTrainingFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Training")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	SetLanguage("ru")
	defer SetLanguage("en")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		rl.SetWindowSize(size[0], size[1])
		rl.PollInputEvents()
		r := New()
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err = w.AddPlayer(1, "Hero", p.Cleric); err != nil {
			t.Fatal(err)
		}
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		r.Run.Mode = "training"
		ui := Menu{}
		for _, name := range []string{"hub", "map", "menu", "skills", "relics", "fight"} {
			if name == "fight" {
				if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: "boss", Choice: 1, Sequence: 1, Epoch: 1}); err != nil {
					t.Fatal(err)
				}
				for pass := 0; pass < 2; pass++ {
					if pass == 1 {
						if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Command: "center", Sequence: 2, Epoch: 1}); err != nil {
							t.Fatal(err)
						}
					}
					w.Players[1].Position = p.Vec2{X: -12}
					r.cameraInitialized = false
					r.UpdateCamera(w.Snapshot(), 1, config.FixedDelta)
					w.Players[1].Position = p.Vec2{X: -16}
					rl.SetTargetFPS(30)
					for frame := 0; frame < 24; frame++ {
						w.Step(config.FixedDelta)
						shot := w.Snapshot()
						shot.RunID = 1
						r.UpdateCamera(shot, 1, config.FixedDelta)
						r.Draw(shot, 1, w.Players[1].Position, nil, func() {
							if frame == 10 || frame == 20 {
								suffix := ""
								if pass == 1 {
									suffix = "-voxel"
								}
								captureMenu(t, fmt.Sprintf("transformation-%d-%d%s", size[0], frame, suffix))
							}
						}, "")
					}
					rl.SetTargetFPS(0)
					r.ToggleMode("")
				}
			}
			s := w.Snapshot()
			s.RunID = 1
			if name == "fight" && (s.King == nil || s.King.Phase != 2 || s.King.Action != p.Roar) {
				t.Fatal("missing transformation")
			}
			for range 2 {
				r.cameraInitialized = false
				r.UpdateCamera(s, 1, config.FixedDelta)
				r.Draw(s, 1, w.Players[1].Position, nil, func() {
					drawPanel := func() {
						switch name {
						case "map":
							r.trainingMap(s.Players[0])
						case "menu", "skills", "relics":
							ui.trainingPage = map[string]int{"skills": 1, "relics": 2}[name]
							ui.TrainingPanel(s, s.Players[0], func(p.Action) {})
						}
					}
					drawPanel()
					captureMenu(t, fmt.Sprintf("training-%d-%s-%s", size[0], name, r.Mode()))
					if name != "fight" && name != "hub" {
						SetLanguage("en")
						drawPanel()
						captureMenu(t, fmt.Sprintf("training-%d-%s-en-%s", size[0], name, r.Mode()))
						SetLanguage("ru")
					}
				}, "")
				r.ToggleMode("")
			}
		}
		r.Close()
	}
}
