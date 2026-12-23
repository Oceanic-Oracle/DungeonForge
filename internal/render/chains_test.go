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

func TestChainsFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Chains")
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

		g := w.Dungeon.Opening(w.Dungeon.Neighbors("curse")[0])
		hero := w.Players[1]
		hero.Position = g.Position.Add(g.Inward.Mul(2))
		w.Step(config.FixedDelta)
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
		hero.Position = w.Snapshot().Curse.Position.Add(p.Vec2{Y: 1.75})
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, m)
		r.Run.Mode = "training"
		for _, scene := range []string{"deal", "exhausted", "low-hp", "chains"} {
			if scene == "exhausted" {
				for {
					u := w.Snapshot().Players[0].Deal.Upgrade
					if u.Ability == "" {
						break
					}
					if hero.Upgrades[u] {
						t.Fatal("repeated upgrade")
					}
					hero.Upgrades[u] = true
				}
			}
			if scene == "low-hp" {
				clear(hero.Upgrades)
				hero.Resources.MaxHP = 20
				hero.Resources.HP = 20
			}
			if scene == "chains" {
				if err := w.ApplyAction(1, p.Action{Kind: p.ActionDeal, Epoch: 1, Sequence: 1, Choice: 3, OfferToken: w.Snapshot().Players[0].Deal.Token}); err != nil {
					t.Fatal(err)
				}
			}
			s := w.Snapshot()
			s.RunID = 1
			h := s.Players[0]
			if scene != "chains" && !DealOpen(s, h, h.Deal.Token) {
				t.Fatal(scene)
			}
			if scene == "chains" {
				r.deal.observe(s, h)
				s.Tick += 14
			}
			for range 2 {
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, config.FixedDelta)
					if scene == "deal" && lang == "ru" {
						pair := s
						pair.Tick = 30
						pair.Curse.Position.X += 1.85
						ordinary := s.Curse.Position
						ordinary.X -= 1.85
						pair.Fountains = []p.FountainState{{ID: "comparison", Position: ordinary}}
						r.Draw(pair, 1, h.Position, nil, func() {
							captureMenuSize(t, fmt.Sprintf("fountains-%d-%s", size[0], r.Mode()), size[0], size[1])
						}, "")
					}
					capture := func() {
						captureMenuSize(t, fmt.Sprintf("%s-%s-%d-%s", scene, lang, size[0], r.Mode()), size[0], size[1])
					}
					if scene == "chains" {
						if lang == "ru" {
							r.Draw(s, 1, h.Position, nil, func() {
								if !r.deal.burst {
									t.Fatal("missing confirmation effect")
								}
								captureMenuSize(t, fmt.Sprintf("accepted-%d-%s", size[0], r.Mode()), size[0], size[1])
							}, "")
						}
						ui := Menu{inventory: true, showRelics: true}
						r.Draw(s, 1, h.Position, nil, func() { ui.Overlay(h, func(p.Action) {}); capture() }, "")
					} else {
						before := r.camera
						r.DrawDealScene(s, 1, func() {
							if r.camera != before || r.deal.burst {
								t.Fatal("camera changed or effect started before confirmation")
							}
							capture()
						})
						if r.camera != before || r.dealVisible {
							t.Fatal("deal changed the camera or left the dialog open")
						}
					}
				}
				r.ToggleMode("")
			}
		}
		r.Close()
	}
}
