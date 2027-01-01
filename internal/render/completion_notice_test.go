package render

import (
	"fmt"
	"image/color"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestVictoryCompletionNoticeOwnership(t *testing.T) {
	for _, s := range []p.Snapshot{{}, {Defeat: true}, {Victory: true, Defeat: true}, {Victory: true, Training: p.TrainingState{Epoch: 1}}} {
		if victoryCompletionNotice(s, "stale") != "" {
			t.Fatal("non-campaign victory completion notice")
		}
	}
	if victoryCompletionNotice(p.Snapshot{Victory: true}, "Training unlocked") != "Training unlocked" {
		t.Fatal("confirmed completion text lost")
	}
}

// Draw the actual game HUD title and result panel in every supported locale
// and small/large resolution. Read the framebuffer and verify that adding a
// completion notice changes only its own row, not existing text, skill
// pagination, other rows, or defeat/training screens.
func TestVictoryCompletionNoticeFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		for _, lang := range []string{"ru", "en"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], lang), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				rl.SetConfigFlags(rl.FlagWindowHidden)
				bindTestWindow(rl.InitWindow, size[0], size[1])
				defer rl.CloseWindow()
				defer LoadUIFont()()
				defer CloseUI()
				defer SetLanguage("en")
				SetLanguage(lang)
				if int(rl.GetScreenWidth()) != size[0] || int(rl.GetScreenHeight()) != size[1] {
					t.Fatal("wrong actual window", rl.GetScreenWidth(), rl.GetScreenHeight())
				}
				rl.SetMousePosition(0, 0)
				w, h := size[0], size[1]
				x, y := int32(w/2), h/2
				var heroes []p.HeroStats
				for i, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
					h := p.HeroStats{ID: p.EntityID(i + 1), Class: class, Name: string(class), SkillStats: p.SkillStats{Damage: 1234, Kills: 18}, Skills: map[p.SkillID]p.SkillStats{p.BasicAttack: {Casts: 47, Damage: 500}, p.Dash: {Casts: 12}}}
					for id := range config.Classes[class].Abilities {
						h.Skills[id] = p.SkillStats{Casts: 8, Damage: 13}
					}
					heroes = append(heroes, h)
				}
				win := p.Snapshot{Victory: true, Stats: &p.RunStats{Seconds: 950, Rooms: 24, Heroes: heroes}}
				r := Renderer{Run: p.Welcome{Mode: "maze", Seed: 15}}
				frame := func(name string, draw func()) []color.RGBA {
					t.Helper()
					motion = uiMotion{}
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					draw()
					if name != "" {
						captureMenuSize(t, fmt.Sprintf("completion-%s-%s-%d", name, lang, w), w, h)
					}
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					pixels := rl.LoadImageColors(im)
					copyPixels := append([]color.RGBA(nil), pixels...)
					rl.UnloadImageColors(pixels)
					rl.UnloadImage(im)
					rl.EndDrawing()
					return copyPixels
				}
				changedOnly := func(a, b []color.RGBA, lo, hi int, want bool) {
					t.Helper()
					if len(a) != w*h || len(b) != len(a) {
						t.Fatal("incorrect framebuffer dimensions")
					}
					changed := 0
					for i := range a {
						if a[i] == b[i] {
							continue
						}
						changed++
						if i/w < lo || i/w >= hi {
							t.Fatalf("notice changed unrelated row y=%d, allowed [%d,%d)", i/w, lo, hi)
						}
					}
					if (changed > 0) != want {
						t.Fatal("unexpected completion caption changes", changed, want)
					}
				}
				baseTitle := frame("", func() { drawVictoryTitle(x, "") })
				failureTitle := frame("cinematic-failure", func() { drawVictoryTitle(x, "Could not save completion") })
				changedOnly(baseTitle, failureTitle, 146, 166, true)
				base := frame("", func() { r.drawResultsWithCompletion(win, "") })
				failure := frame("results-failure", func() { r.drawResultsWithCompletion(win, "Could not save completion") })
				changedOnly(base, failure, y+222, y+245, true)
				unlocked := frame("results-unlocked", func() { r.drawResultsWithCompletion(win, "Training unlocked") })
				changedOnly(base, unlocked, y+222, y+245, true)
				// Use a hero skill details page with more than eight entries so
				// the actual page controls coexist with the new footer notice.
				r.results = resultView{selected: 1, page: 1}
				baseSkills := frame("", func() { r.drawResultsWithCompletion(win, "") })
				success := frame("skills-success", func() { r.drawResultsWithCompletion(win, fmt.Sprintf(Text("Class completion saved (%d/3)"), 2)) })
				changedOnly(baseSkills, success, y+222, y+245, true)
				unlock := frame("skills-training-unlocked", func() { r.drawResultsWithCompletion(win, "Training unlocked") })
				changedOnly(baseSkills, unlock, y+222, y+245, true)
				defeat := win
				defeat.Victory, defeat.Defeat = false, true
				a := frame("", func() { r.drawResultsWithCompletion(defeat, "") })
				b := frame("defeat-no-stale", func() { r.drawResultsWithCompletion(defeat, "Training unlocked") })
				changedOnly(a, b, 0, 0, false)
				fallback := p.Snapshot{Victory: true}
				a = frame("", func() { r.drawResultsWithCompletion(fallback, "") })
				b = frame("fallback-success", func() { r.drawResultsWithCompletion(fallback, "Training unlocked") })
				changedOnly(a, b, y+63, y+94, true)
			})
		}
	}
}
