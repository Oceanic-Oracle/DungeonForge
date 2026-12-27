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

func TestInterfaceFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Interface")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		w, h := size[0], size[1]
		rl.SetWindowSize(w, h)
		rl.PollInputEvents()
		g, err := dungeon.GenerateMaze(15)
		if err != nil {
			t.Fatal(err)
		}
		world, err := simulation.NewWorldWithLayout(15, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = world.AddPlayer(1, "Eldric", p.Ranger); err != nil {
			t.Fatal(err)
		}
		layout, err := world.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		renderer := New()
		renderer.InstallMap(1, layout)
		renderer.Run.Mode = "maze"
		renderer.Run.Seed = 15
		s := world.Snapshot()
		s.RunID = 1
		renderer.UpdateCamera(s, 1, 1)
		for _, lang := range []string{"ru", "en"} {
			SetLanguage(lang)
			for _, name := range []string{"home", "retry", "loading", "list", "create", "class", "waiting", "esc", "settings", "hero", "relics"} {
				m := Menu{Settings: config.DefaultClientSettings(), Server: p.LobbySettings{Mode: "maze"}, seed: seedEditor{value: "-9223372036854775808"}}
				m.Settings.Language = lang
				hero := p.PlayerState{ID: 1, Name: "Eldric", Class: p.Ranger, Level: 7, Resources: p.Resources{HP: 86, MaxHP: 110, Mana: 90, MaxMana: 100}, Skills: map[p.AbilitySlot]p.SkillID{"Q": p.Rain, "E": p.Snare, "R": p.Hunters}, RewardHistory: []p.Reward{{Skill: p.Rain}, {Skill: p.Snare}, {Skill: p.Hunters}, {Stat: "health"}}, Relics: &p.Relics{Shards: 5, Slots: [3]p.Relic{p.Feather, p.HunterTip}}}
				hero.Relics.Best[p.Feather] = 2
				hero.Relics.Best[p.HunterTip] = 1
				hero.Relics.Best[p.Feather+1] = 1
				party := p.LobbyInfo{ID: 1, HasSeed: true, Seed: -9223372036854775808, Taken: []p.ClassID{p.Guardian}}
				if name == "hero" || name == "relics" || name == "esc" || name == "settings" || name == "waiting" {
					scene := s
					if name == "waiting" {
						scene.WaitingHost = 1
						scene.LobbyLimit = 3
					}
					game := Menu{Party: party, inventory: name == "hero" || name == "relics", showRelics: name == "relics", options: name == "settings", Settings: m.Settings}
					hstate := hero
					hstate.Awakening = &p.Awakening{Current: p.Passive{ID: config.FarAim, Level: 2}}
					hstate.Deal = p.Deal{Chains: true}
					hstate.Upgrades = p.Upgrades{{Ability: p.Dash, Rarity: "Rare"}: true}
					for range 2 {
						game.Party.Seed = renderer.Run.Seed
						game.Settings.Renderer = string(renderer.Mode())
						renderer.Draw(scene, 1, scene.Players[0].Position, nil, func() {
							if scene.WaitingHost != 0 {
								StartPanel(scene, 1, func() {})
								game.WaitingSeed()
							} else {
								game.Overlay(hstate, func(p.Action) {})
							}
							captureMenuSize(t, fmt.Sprintf("scene-%s-%s-%s-%d", name, renderer.Mode(), lang, w), w, h)
						}, "")
						renderer.ToggleMode("")
					}
				}
				for frame := 0; frame < 2; frame++ {
					rl.BeginDrawing()
					rl.ClearBackground(uiSlate)
					switch name {
					case "retry", "loading":
						m.screen = lobbyListScreen
						m.RetryAvailable = name == "retry"
						if m.RetryAvailable {
							m.drawFront(Text("Connection lost") + fmt.Sprintf(Text("  /  Retry in %ds"), 3))
						} else {
							m.drawFront(Text("Preparing the dungeon"))
						}
					case "waiting":
						m.Party = party
						StartPanel(p.Snapshot{WaitingHost: 1, LobbyLimit: 3, Players: []p.PlayerState{hero}}, 1, func() {})
						m.WaitingSeed()
					case "esc", "hero", "relics":
						m.Party = party
						m.inventory = name != "esc"
						m.showRelics = name == "relics"
						m.Overlay(hero, func(p.Action) {})
					default:
						switch name {
						case "list":
							m.screen = lobbyListScreen
							m.Lobbies = []p.LobbyInfo{{ID: 1, Host: "Bartholomew the Unreasonably Long Named Knight", Count: 1, Limit: 3}, {ID: 2, Host: "Eldric", Count: 2, Limit: 2}}
						case "class":
							m.Party = party
						case "create":
							m.screen = createScreen
						case "settings":
							m.options = true
						}
						m.drawFront("")
					}
					if frame == 1 {
						captureMenuSize(t, fmt.Sprintf("%s-%s-%d", name, lang, w), w, h)
					}
					rl.EndDrawing()
				}
			}
		}
		renderer.Close()
	}
}
