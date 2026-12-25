package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestMenu47aFrontFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	for _, viewport := range [][2]int{{800, 540}, {1280, 720}} {
		for _, lang := range []string{"ru", "en"} {
			t.Run(fmt.Sprintf("%dx%d-%s", viewport[0], viewport[1], lang), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				// Offscreen SDL cannot resize framebuffer reliably; use a
				// fresh real drawable and no MSAA resolve artifact per case.
				rl.SetConfigFlags(rl.FlagWindowHidden)
				bindTestWindow(rl.InitWindow, viewport[0], viewport[1])
				defer rl.CloseWindow()
				defer LoadUIFont()()
				defer CloseUI()
				SetLanguage(lang)
				if lang == "ru" && Text("Solo game") == "Solo game" {
					t.Fatal("missing Cyrillic UI")
				}
				settings := config.DefaultClientSettings()
				settings.ReducedMotion = true
				settings.Language = lang
				m := Menu{Settings: settings, Progression: config.Progression{Guardian: true, Ranger: true}}
				frame := func(name string) {
					m.BeginUIFrame(time.Now(), true)
					rl.BeginDrawing()
					m.drawFront("")
					capture47aMenu(t, fmt.Sprintf("47a-%s-%d-%s", lang, viewport[0], name))
					rl.EndDrawing()
				}
				frame("home-locked")
				m.Progression.Cleric = true
				frame("home-unlocked")
				m.pickHome(0)
				m.Server = p.LobbySettings{Mode: "maze"}
				m.seed = seedEditor{value: "-41"}
				frame("solo")
				m.Home()
				m.pickHome(1)
				m.Server = p.LobbySettings{Mode: "maze"}
				m.limit = 2
				frame("coop-2")
				m.limit = 3
				frame("coop-3")
				m.Home()
				m.pickHome(2)
				m.SetManualAddress("26.4.3.2:7777")
				m.DiscoveryBusy = false
				m.Lobbies = []p.LobbyInfo{
					{ID: 1, ServerID: "first", Endpoint: "26.4.3.2:7777", Host: "DungeonRanger", Count: 1, Limit: 3},
					{ID: 1, ServerID: "second", Endpoint: "26.4.3.5:7777", Host: "Second host", Count: 2, Limit: 2},
					{ID: 1, ServerID: "third", Endpoint: "26.4.3.7:37021", Host: "Мария", Count: 2, Limit: 3},
				}
				frame("browser")
				m.Home()
				m.pickHome(3)
				m.Server = p.LobbySettings{Mode: "maze"}
				if !m.tryTraining() {
					t.Fatal(m.trainingReason())
				}
				frame("training-pending")
				m.Request = ""
				m.Party = p.LobbyInfo{ID: 3, Training: true, Limit: 1}
				frame("training-hero")
				if m.CanCopySeed() {
					t.Fatal("training seed exposed")
				}
				m.Home()
				m.pickHome(0)
				m.Party = p.LobbyInfo{ID: 4, Limit: 1, HasSeed: true, Seed: 15}
				frame("solo-hero")
				m.Home()
				m.BeginUIFrame(time.Now(), true)
				rl.BeginDrawing()
				rl.ClearBackground(uiSlate)
				StartPanel(p.Snapshot{WaitingHost: 1, LobbyLimit: 1}, 1, func() { t.Fatal("unexpected solo Start button") })
				capture47aMenu(t, fmt.Sprintf("47a-%s-%d-auto-start", lang, viewport[0]))
				rl.EndDrawing()
				// Real animated front texture must not become a closing
				// overlay on first world frame, precisely the reported bug.
				m.Settings.ReducedMotion = false
				m.selectFront(trainingScreen)
				m.Request = p.MessageCreate
				m.Target = p.LobbyInfo{Training: true, Limit: 1}
				m.BeginUIFrame(time.Now(), true)
				rl.BeginDrawing()
				m.drawFront("")
				rl.EndDrawing()
				m.BeginUIFrame(time.Now().Add(200*time.Millisecond), true)
				rl.BeginDrawing()
				m.drawFront("")
				rl.EndDrawing()
				if motion.window != "loading" || !UIBlocksAttack() {
					t.Fatal("expected genuine front loading layer")
				}
				m.EnterGameplay()
				rl.BeginDrawing()
				rl.ClearBackground(uiSlate)
				finishUI()
				if motion.window != "" || UIBlocksAttack() {
					t.Fatal("front layer leaked into world")
				}
				capture47aMenu(t, fmt.Sprintf("47a-%s-%d-no-flash", lang, viewport[0]))
				rl.EndDrawing()
			})
		}
	}
}

func capture47aMenu(t *testing.T, name string) {
	t.Helper()
	rl.DrawRenderBatchActive()
	img := captureFramebuffer()
	if img == nil || img.Data == nil {
		t.Fatal(name, "missing framebuffer")
	}
	// Offscreen tests must fail rather than accepting a black image of
	// the correct resolution. Check actual sample values.
	visible := 0
	for y := int32(20); y < img.Height-10; y += 88 {
		for x := int32(20); x < img.Width-10; x += 92 {
			c := rl.GetImageColor(*img, x, y)
			if int(c.R)+int(c.G)+int(c.B) > 0 {
				visible++
			}
		}
	}
	defer rl.UnloadImage(img)
	if visible < 8 {
		t.Fatal(name, "black frame")
	}
	if int(img.Width) != rl.GetRenderWidth() || int(img.Height) != rl.GetRenderHeight() {
		t.Fatal(name, "wrong framebuffer", img.Width, img.Height)
	}
	if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if !rl.ExportImage(*img, filepath.Join(dir, name+".png")) {
			t.Fatal(name, "export failed")
		}
	}
}
