package render

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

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
			ui.Overlay(protocol.PlayerState{
				Class: protocol.Ranger, Level: 7,
				Skills:        map[protocol.AbilitySlot]protocol.SkillID{"Q": protocol.Hunters, "R": protocol.Rain},
				RewardHistory: []protocol.Reward{{Skill: protocol.Snare}, {Stat: "health"}, {Skill: protocol.Rain}, {Upgrade: protocol.Upgrade{Ability: protocol.Dash, Rarity: "Epic"}}, {Stat: "resource"}, {Skill: protocol.Hunters}},
			}, func(protocol.Action) {})
		case "create":
			ui.screen = createScreen
			ui.drawFront("")
		case "lobbies":
			ui.screen = lobbyListScreen
			ui.Lobbies = []protocol.LobbyInfo{{ID: 1, Host: "Мария", Count: 1, Limit: 3}, {ID: 2, Host: "Ranger", Count: 2, Limit: 2}}
			ui.drawFront("")
		case "heroes":
			ui.Party = protocol.LobbyInfo{ID: 1, Taken: []protocol.ClassID{protocol.Ranger}}
			ui.drawFront("")
		case "start":
			rl.ClearBackground(uiSlate)
			StartPanel(protocol.Snapshot{WaitingHost: 1, LobbyLimit: 3, Players: []protocol.PlayerState{{ID: 1}}}, 1, func() {})
		case "abilities":
			rl.ClearBackground(uiSlate)
			r := Renderer{}
			r.drawAbilities(protocol.PlayerState{Class: protocol.Ranger})
		case "offers", "slots", "replace", "equipped":
			rl.ClearBackground(ink)
			p := protocol.PlayerState{Class: protocol.Ranger, Skills: map[protocol.AbilitySlot]protocol.SkillID{"Q": protocol.Rain, "R": protocol.PowerShot}, Offer: protocol.Offer{Token: 1, Choices: [3]protocol.Reward{{Skill: protocol.Snare}, {Skill: protocol.Hunters}, {Stat: "health"}}}}
			r := Renderer{}
			if name == "equipped" {
				rl.ClearBackground(uiSlate)
				r.drawAbilities(p)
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
		rl.DrawRenderBatchActive()
		img := rl.LoadImageFromScreen()
		if img == nil || img.Data == nil {
			t.Fatal(name)
		}
		if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if !rl.ExportImage(*img, filepath.Join(dir, name+".png")) {
				t.Error(name)
			}
		}
		rl.UnloadImage(img)
		rl.EndDrawing()
	}
}
