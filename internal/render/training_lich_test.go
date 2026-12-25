package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestLichCastLabels(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	seen := map[string]bool{}
	for _, a := range []p.LichAction{p.LichVolley, p.LichCurse, p.LichTeleport, p.LichSummon, p.LichCrystals, p.LichDrain, p.LichRaise, p.LichPrisonCast, p.LichReap, p.LichCollapse, p.LichGrasp, p.LichThread, p.LichGlide} {
		russian = false
		en := lichCastLabel(a)
		russian = true
		ru := lichCastLabel(a)
		if en == "" || ru == en || seen[en] || seen[ru] {
			t.Fatalf("cast %s, %q, %q", a, en, ru)
		}
		seen[en], seen[ru] = true, true
	}
	if lichCastLabel(p.LichIdle) != "" || lichCastLabel(p.LichRecover) != "" {
		t.Fatal("idle is not a cast")
	}
	for _, key := range []string{"Lich   /   start fight", "I · Full fight", "Phase III", "Hero and bosses"} {
		if Text(key) == key {
			t.Fatal(key)
		}
	}
}

// Capture both the hub control the player will use and the result of its real
// server action. Ordinary 3D + voxel, RU + EN, at minimum and desktop sizes.
func TestTrainingLichUIFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Lich training")
	defer rl.CloseWindow()
	defer CloseUI()
	defer LoadUIFont()()
	defer SetLanguage("en")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		width, height := size[0], size[1]
		rl.SetWindowSize(width, height)
		rl.PollInputEvents()
		r := New()
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		if err = w.AddPlayer(1, "Echo", p.Guardian); err != nil {
			t.Fatal(err)
		}
		public, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, public)
		r.Run.Mode = "training"
		ui := Menu{TrainingOpen: true}
		ui.Settings.ReducedMotion = true
		ui.BeginUIFrame(time.Unix(1, 0), true)
		for _, scene := range []string{"panel", "map", "phase3"} {
			if scene == "phase3" {
				// Raylib 5.5 rcore AutomationEventType: up=5, down=6, position=7.
				// Click all three actual controls, then feed the last reliable
				// action into the server just as the client would.
				var a p.Action
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					for i := 1; i <= 3; i++ {
						x := int32(width/2 - 368 + 16 + 236*(i-1) + 114)
						y := int32(height/2 - 246 + 283 + 18)
						ui.TrainingOpen = true
						rl.BeginDrawing()
						rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{x, y}})
						rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
						count := 0
						ui.TrainingPanel(w.Snapshot(), w.Snapshot().Players[0], func(cmd p.Action) { count++; a = cmd })
						rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
						rl.EndDrawing()
						if count != 1 || ui.TrainingOpen || a.Command != "lich" || a.Choice != i || a.Kind != p.ActionTraining {
							t.Fatalf("phase button %d produced %d actions: %+v", i, count, a)
						}
					}
				}
				a.Sequence, a.Epoch = 1, w.Snapshot().Training.Epoch
				if err := w.ApplyAction(1, a); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 8; i++ {
					w.Step(config.FixedDelta)
				}
			}
			s := w.Snapshot()
			s.RunID = 1
			if scene == "phase3" && (s.Lich == nil || s.Lich.Phase != 3) {
				t.Fatalf("authoritative entry %+v", s.Lich)
			}
			for range 2 {
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					if (lang == "ru") != russian {
						t.Fatal("font or locale unavailable", lang)
					}
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					if scene == "phase3" {
						for _, foe := range s.Enemies {
							if foe.Kind != p.Lich {
								continue
							}
							point := rl.GetWorldToScreen(worldPosition(foe.Position, 1.6), r.camera)
							if point.X < 18 || point.X > float32(width-18) || point.Y < 86 || point.Y > float32(height-88) {
								t.Fatalf("boss not visible from default preset at %dx%d in %s: %v", width, height, r.Mode(), point)
							}
						}
					}
					r.Draw(s, 1, s.Players[0].Position, nil, func() {
						switch scene {
						case "panel":
							ui.TrainingPanel(s, s.Players[0], func(p.Action) { t.Fatal("unexpected action") })
						case "map":
							r.trainingMap(s.Players[0])
						}
						captureMenuSize(t, fmt.Sprintf("lich-%s-%s-%d-%s", scene, lang, width, r.Mode()), width, height)
					}, "")
				}
				r.ToggleMode("")
			}
		}
		r.Close()
	}
}
