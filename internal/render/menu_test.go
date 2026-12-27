package render

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestHeroMenuBounds(t *testing.T) {
	for _, size := range []image.Point{{800, 540}, {1280, 720}} {
		x, y := size.X/2, size.Y/2
		// Include panel shadows, which extend two pixels sideways and three below.
		panel := func(left, top, w, h int) image.Rectangle {
			return image.Rect(x+left-2, y+top, x+left+w+2, y+top+h+3)
		}
		rects := []image.Rectangle{panel(-215, heroCopyTop, 430, seedButtonHeight), panel(-100, heroBackTop, 200, 40)}
		for i := 0; i < 3; i++ {
			rects = append(rects, panel(-340+i*232, heroTop, 216, heroHeight))
		}
		for i, r := range rects {
			if !r.In(image.Rectangle{Max: size}) {
				t.Fatal("clipped", r)
			}
			for _, other := range rects[:i] {
				if r.Overlaps(other) {
					t.Fatal("overlap", r, other)
				}
			}
		}
	}
}

func TestMenuFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable | rl.FlagMsaa4xHint)
	rl.InitWindow(1000, 600, "Menu check")
	defer rl.CloseWindow()
	rl.ToggleBorderlessWindowed()
	if !rl.IsWindowState(rl.FlagBorderlessWindowedMode) {
		t.Fatal("borderless mode unavailable")
	}
	rl.ToggleBorderlessWindowed()
	if rl.IsWindowState(rl.FlagBorderlessWindowedMode) {
		t.Fatal("windowed mode unavailable")
	}
	ui := Menu{Settings: config.DefaultClientSettings()}
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	SetLanguage(ui.Settings.Language)
	if Text("Language") != "Язык" {
		t.Fatal("Cyrillic font missing")
	}
	for _, name := range []string{"main", "loading", "create", "lobbies", "heroes", "start", "settings", "abilities", "offers", "slots", "replace", "equipped", "skills-menu", "english"} {
		rl.BeginDrawing()
		switch name {
		case "skills-menu":
			rl.ClearBackground(uiSlate)
			ui.options = false
			ui.inventory = true
			ui.Overlay(protocol.PlayerState{
				Class: protocol.Ranger, Level: 7,
				Skills:        map[protocol.AbilitySlot]protocol.SkillID{"Q": protocol.Hunters, "R": protocol.Rain},
				RewardHistory: []protocol.Reward{{Skill: protocol.Snare}, {Stat: "health"}, {Skill: protocol.Rain}, {Upgrade: protocol.Upgrade{Ability: protocol.Dash, Rarity: "Epic"}}, {Stat: "resource"}, {Skill: protocol.Hunters}},
			}, func(protocol.Action) {})
		case "create":
			ui.Server = protocol.LobbySettings{Mode: "maze"}
			ui.seed.random()
			ui.screen = createScreen
			ui.drawFront("")
		case "lobbies":
			ui.screen = lobbyListScreen
			ui.Lobbies = []protocol.LobbyInfo{{ID: 1, Host: "Мария", Count: 1, Limit: 3}, {ID: 2, Host: "Ranger", Count: 2, Limit: 2}}
			ui.drawFront("")
		case "heroes":
			ui.Party = protocol.LobbyInfo{ID: 1, HasSeed: true, Seed: -9223372036854775808, Taken: []protocol.ClassID{protocol.Ranger}}
			ui.drawFront("")
			if !rl.IsTextureValid(motion.portraits) || motion.portraits.Width != int32(len(heroPortraitIndex))*motion.portraits.Height {
				t.Fatal("invalid hero portrait atlas")
			}
		case "start":
			rl.ClearBackground(uiSlate)
			StartPanel(protocol.Snapshot{WaitingHost: 1, LobbyLimit: 3, Players: []protocol.PlayerState{{ID: 1}}}, 1, func() {})
		case "abilities":
			rl.ClearBackground(uiSlate)
			r := Renderer{}
			r.drawAbilities(protocol.PlayerState{Class: protocol.Ranger}, 0)
		case "offers", "slots", "replace", "equipped":
			rl.ClearBackground(ink)
			p := protocol.PlayerState{Class: protocol.Ranger, Skills: map[protocol.AbilitySlot]protocol.SkillID{"Q": protocol.Rain, "R": protocol.PowerShot}, Offer: protocol.Offer{Token: 1, Choices: [3]protocol.Reward{{Skill: protocol.Snare}, {Skill: protocol.Hunters}, {Stat: "health"}}}}
			r := Renderer{}
			if name == "equipped" {
				rl.ClearBackground(uiSlate)
				r.drawAbilities(p, 0)
				break
			}
			if name != "offers" {
				r.reward = rewardSelection{token: 1, choice: 2}
			}
			if name == "replace" {
				r.reward.slot = "R"
			}
			r.drawUpgrade(p)
			if name == "replace" && (!r.CancelReward(p) || r.reward.choice != 0) {
				t.Fatal("cancel replacement")
			}
		case "loading":
			ui.drawFront(Text("Connecting to server"))
		case "english":
			ui.Settings.Language = "en"
			SetLanguage("en")
			ui.options = true
			ui.drawFront("")
		default:
			ui.options = name == "settings"
			ui.drawFront("")
		}
		captureMenu(t, name)
		rl.EndDrawing()
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		rl.SetWindowSize(w, h)
		rl.PollInputEvents()
		if int(rl.GetScreenWidth()) != w || int(rl.GetScreenHeight()) != h {
			t.Fatal("wrong viewport", size)
		}
		for _, lang := range []string{"ru", "en"} {
			ui.Settings.Language = lang
			SetLanguage(lang)
			form := Menu{screen: createScreen, Server: protocol.LobbySettings{Mode: "maze"}}
			for _, value := range []string{"-9223372036854775808", "9223372036854775808"} {
				form.seed = seedEditor{value: value, focus: true, all: true}
				for frame := 0; frame < 2; frame++ {
					rl.BeginDrawing()
					form.drawFront("")
					if frame == 1 {
						captureMenu(t, fmt.Sprintf("seed-%s-%d-%s", lang, w, value))
					}
					rl.EndDrawing()
					if form.seed.value != value {
						t.Fatal("redraw changed seed")
					}
				}
			}
			form.Server.Fixed = true
			form.Server.Seed = 42
			form.seed = seedEditor{}
			rl.BeginDrawing()
			form.drawFront("")
			captureMenu(t, fmt.Sprintf("seed-fixed-%s-%d", lang, w))
			rl.EndDrawing()
			ui.Party = protocol.LobbyInfo{ID: 1, HasSeed: true, Seed: -9223372036854775808}
			form.Party = ui.Party
			form.Party.Taken = []protocol.ClassID{protocol.Ranger}
			rl.BeginDrawing()
			form.drawFront("")
			captureMenu(t, fmt.Sprintf("heroes-%s-%d", lang, w))
			rl.EndDrawing()
			for _, local := range []protocol.EntityID{1, 2} {
				rl.BeginDrawing()
				rl.ClearBackground(uiSlate)
				StartPanel(protocol.Snapshot{WaitingHost: 1, LobbyLimit: 3, Players: []protocol.PlayerState{{ID: 1}, {ID: 2}}}, local, func() { t.Fatal("unexpected start") })
				form.WaitingSeed()
				captureMenu(t, fmt.Sprintf("waiting-%d-%s-%d", local, lang, w))
				rl.EndDrawing()
			}
			p := protocol.PlayerState{Class: protocol.Ranger, Level: 16, RewardHistory: make([]protocol.Reward, 15)}
			for i := range p.RewardHistory {
				p.RewardHistory[i].Stat = "health"
			}
			p.RewardHistory[14] = protocol.Reward{Upgrade: protocol.Upgrade{Ability: protocol.Dash, Rarity: "Epic"}}
			draw := func(label string) {
				rl.BeginDrawing()
				rl.ClearBackground(uiSlate)
				ui.options = false
				ui.inventory = true
				ui.Overlay(p, func(protocol.Action) { t.Fatal("unexpected action") })
				captureMenu(t, fmt.Sprintf("history-%dx%d-%s-%s", w, h, lang, label))
				rl.EndDrawing()
			}
			ui.ResetRewardHistory()
			draw("first")
			ui.historyRange(15, 1)
			ui.historyRange(15, 1)
			draw("last")
			// Offset raylib's input locally without moving the system cursor.
			mouse := rl.GetMousePosition()
			target := rl.Vector2{X: float32(w/2 + 230), Y: float32(historyRowY(int32(h/2-192), 2) + 8)}
			offsetMouse(rl.SetMouseOffset, target.X-mouse.X, target.Y-mouse.Y)
			draw("tooltip")
			rl.SetMouseOffset(0, 0)
			p.Level = 7
			p.RewardHistory = p.RewardHistory[:6]
			p.Deal = protocol.Deal{Accepted: true, Upgrade: protocol.Upgrade{Ability: protocol.BasicAttack, Rarity: "Epic"}}
			draw("deal")
			if ui.historyPage != 0 {
				t.Fatal("stale page")
			}
		}
	}
}

// raylib-go uses int32 on purego and int on CGO builds.
func offsetMouse[T int | int32](set func(T, T), x, y float32) { set(T(x), T(y)) }

func captureMenu(t *testing.T, name string) {
	t.Helper()
	captureMenuSize(t, name, rl.GetRenderWidth(), rl.GetRenderHeight())
}

func captureMenuSize(t *testing.T, name string, width, height int) {
	t.Helper()
	rl.DrawRenderBatchActive()
	img := captureFramebuffer()
	if img == nil || img.Data == nil {
		t.Fatal(name)
	}
	defer rl.UnloadImage(img)
	if int(img.Width) != width || int(img.Height) != height {
		t.Fatalf("%s: expected %dx%d, got %dx%d (window %dx%d, render %dx%d, DPI %v)",
			name, width, height, img.Width, img.Height, rl.GetScreenWidth(), rl.GetScreenHeight(),
			rl.GetRenderWidth(), rl.GetRenderHeight(), rl.GetWindowScaleDPI())
	}
	if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if !rl.ExportImage(*img, filepath.Join(dir, name+".png")) {
			t.Error(name)
		}
	}
}

func TestRewardHistoryPages(t *testing.T) {
	for _, count := range []int{0, 6, 7, 12, 15} {
		for _, height := range []int32{540, 720} {
			var ui Menu
			y := height/2 - 204
			first, end, pages := ui.historyRange(count, -1)
			if first != 0 || pages != max(1, (count+5)/6) {
				t.Fatal(count, first, pages)
			}
			seen := 0
			for page := 0; page < pages; page++ {
				if first != seen || end-first > 6 || count > 0 && first == end {
					t.Fatal("gap", count, page)
				}
				hit := func(row int32) int { return historyHover(first, end, 0, y, 296, rl.Vector2{X: 50, Y: float32(row)}) }
				for i := first; i < end; i++ {
					row := historyRowY(y, i-first)
					if row-1 < y+228+16 || row+18 >= y+historyNav || y+historyNav+28 > min(height, y+408) {
						t.Fatal("clipped", count, i)
					}
					if hit(row-1) != i || hit(row+18) != i {
						t.Fatal("unreachable row", i)
					}
					seen++
				}
				if hit(y+historyTop-2) != -1 || hit(historyRowY(y, end-first)-1) != -1 || hit(y+historyNav) != -1 {
					t.Fatal("hidden hover")
				}
				first, end, _ = ui.historyRange(count, 1)
			}
			if seen != count || end != count || ui.historyPage != pages-1 {
				t.Fatal("last page", count)
			}
			for range pages {
				first, _, _ = ui.historyRange(count, -1)
			}
			if first != 0 {
				t.Fatal("first page")
			}
			ui.historyRange(count, 2)
			ui.ResetRewardHistory()
			if ui.historyPage != 0 {
				t.Fatal("new run")
			}
			ui.historyRange(count, 2)
			if first, end, _ = ui.historyRange(0, 0); first != 0 || end != 0 {
				t.Fatal("empty list")
			}
		}
	}
}
