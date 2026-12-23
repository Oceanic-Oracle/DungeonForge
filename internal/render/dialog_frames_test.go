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

// Exercise the live UI clock. Static gallery tests intentionally draw each
// screen fully open. Check the camera inside Draw as well as after it returns.
func TestDialogFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Dialog transitions")
	defer rl.CloseWindow()
	defer CloseUI()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.InstallMap(1, dungeon.Standard())
	world := simulation.NewWorld(42)
	if err := world.AddPlayer(1, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(1, 0)
	var menu Menu
	menu.Settings = config.DefaultClientSettings()
	for range 2 {
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			w, h := size[0], size[1]
			rl.SetWindowSize(w, h)
			rl.PollInputEvents()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				for _, kind := range []string{"reward", "chest", "deal"} {
					r.ResetRunWindows()
					s := world.Snapshot()
					s.RunID = 1
					hero := &s.Players[0]
					pos := hero.Position.Add(p.Vec2{Y: -1.75})
					clock := float64(1)
					r.chest.clock = func() float64 { return clock }
					switch kind {
					case "chest":
						s.Chests = []p.Chest{{Room: hero.RoomID, Position: pos}}
						hero.Relics = &p.Relics{OfferToken: 9, Nearby: p.RelicDrop{Room: hero.RoomID, Kind: p.Feather, Rank: 1}}
					case "deal":
						s.Curse = p.Curse{Room: hero.RoomID, Open: true, Position: pos}
						hero.Deal = p.Deal{Token: 44, Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Epic"}}
					case "reward":
						s.Fountains = []p.FountainState{{Active: true, ID: "spring", Position: pos}}
					}
					r.cameraInitialized = false
					r.UpdateCamera(s, 1, 1)
					camera, target, distance := r.Camera(), r.cameraTarget, r.distance
					check := func() {
						if camera != r.Camera() || target != r.cameraTarget || distance != r.distance {
							t.Fatalf("%s changed camera %+v to %+v", kind, camera, r.Camera())
						}
					}
					frame := func(ms int, phase string, open bool) {
						menu.BeginUIFrame(start.Add(time.Duration(ms)*time.Millisecond), true)
						r.UpdateCamera(s, 1, config.FixedDelta)
						captured := false
						capture := func() {
							captured = true
							check()
							if phase != "" {
								captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%s-%d", kind, phase, r.Mode(), lang, w), w, h)
							}
						}
						if open && kind == "deal" {
							r.DrawDealScene(s, 1, capture)
						} else {
							r.Draw(s, 1, hero.Position, nil, func() {
								if open && kind == "chest" {
									r.DrawChest(*hero, func(p.Action) { t.Fatal("unexpected claim") })
								}
								if r.HideRunDialogs {
									menu.Overlay(*hero, nil)
								}
								if !open {
									finishUI()
								}
								capture()
							}, "")
						}
						if !captured || r.dealVisible {
							t.Fatal(kind, phase)
						}
						check()
					}
					frame(0, "before", false)
					delay := 0
					switch kind {
					case "reward":
						hero.Offer = p.Offer{Token: 4, Choices: [3]p.Reward{{Stat: "health"}, {Skill: p.Shout}, {Skill: p.Cleave}}}
						s.WaitingForReward = true
					case "chest":
						if !r.OpenChest(*hero) {
							t.Fatal("chest")
						}
						clock++
						if !r.LidRaised() {
							t.Fatal("lid")
						}
					case "deal":
						r.OpenDeal()
						delay = 100
					}
					frame(0, "", true)
					if !UIBlocksAttack() {
						t.Fatal("opening click")
					}
					frame(delay+90, "half", true)
					if motion.opacity.at(motion.now) != .5 {
						t.Fatal(kind, "half")
					}
					frame(delay+180, "open", true)
					if motion.layer.Texture.Width != int32(w) || motion.layer.Texture.Height != int32(h) {
						t.Fatal("stale UI resolution")
					}
					if w == 800 && lang == "ru" {
						// Keep the same open dialog and camera through a live resize
						// and language change, then switch to immediate rendering.
						rl.SetWindowSize(1280, 720)
						rl.PollInputEvents()
						SetLanguage("en")
						frame(delay+181, "", true)
						if motion.layer.Texture.Width != 1280 || motion.layer.Texture.Height != 720 || motion.opacity.at(motion.now) != 1 {
							t.Fatal(kind, "resize restarted the transition or reused the old buffer")
						}
						rl.SetWindowSize(w, h)
						rl.PollInputEvents()
						SetLanguage(lang)
						menu.Settings.ReducedMotion = true
						frame(delay+182, "", true)
						if !motion.instant() || !UIBlocksAttack() || motion.opacity.at(motion.now) != 1 {
							t.Fatal(kind, "reduced motion lost the active dialog")
						}
						menu.Settings.ReducedMotion = false
						frame(delay+183, "", true)
						if motion.opacity.at(motion.now) != 1 || motion.layer.Texture.Width != int32(w) {
							t.Fatal(kind, "enabling animation replayed the reveal")
						}
					}
					if kind == "reward" {
						r.HideRunDialogs = true
						frame(200, "pause", true)
						r.HideRunDialogs = false
						frame(230, "", true)
						frame(420, "", true)
						s.WaitingForReward = false
						hero.Offer = p.Offer{}
					}
					if kind == "chest" {
						r.CloseChest()
						clock++
					}
					frame(500, "", false)
					frame(560, "closing", false)
					if !UIBlocksAttack() {
						t.Fatal("closing click")
					}
					frame(620, "after", false)
					if UIBlocksAttack() {
						t.Fatal("stuck input")
					}
					start = start.Add(time.Second)
				}
			}
		}
		r.ToggleMode("")
	}
}
