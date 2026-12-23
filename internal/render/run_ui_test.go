package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunUIFrames(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || dir == "" {
		t.Skip("requires GL and capture directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Forge")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.InstallMap(1, dungeon.Standard())
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Aster", p.Guardian); err != nil {
		t.Fatal(err)
	}
	s := w.Snapshot()
	s.RunID = 1
	s.LobbyLimit = 3
	r.Run = p.Welcome{Mode: "maze", Seed: math.MinInt64, Fallback: true}
	for pass := 0; pass < 2; pass++ {
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			width, height := size[0], size[1]
			rl.SetWindowSize(width, height)
			rl.PollInputEvents()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				h := &s.Players[0]
				*h = w.Snapshot().Players[0]
				r.UpdateCamera(s, 1, 1)
				r.Draw(s, 1, h.Position, nil, nil, "")
				frame := func(name string, overlay func()) {
					var notices []string
					if name == "revival" {
						notices = []string{"Aster revived at the fountain", "Aster gained a level"}
					}
					r.Draw(s, 1, h.Position, notices, func() {
						if overlay != nil {
							overlay()
						}
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						if int(im.Width) != width || int(im.Height) != height || !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%s-%s-%s-%d.png", name, r.Mode(), lang, width))) {
							t.Fatalf("%s %dx%d", name, im.Width, im.Height)
						}
					}, "")
				}
				frame("empty", nil)
				captureConditions(h, frame)
				captureIncoming(t, r, &s, frame)
				r.SetDebug(true)
				frame("debug", nil)
				r.SetDebug(false)
				frame("empty-hint", func() { r.hud.drawHotbar(*h, 0, 5) })
				original := *h
				for _, class := range []p.ClassID{p.Cleric, p.Ranger} {
					world := simulation.NewWorld(42)
					if err := world.AddPlayer(1, "Bartholomew", class); err != nil {
						t.Fatal(err)
					}
					*h = world.Snapshot().Players[0]
					if class == p.Cleric {
						h.Skills = map[p.AbilitySlot]p.SkillID{p.SlotQ: p.Sanctuary, p.SlotE: p.Wave, p.SlotR: p.HolyFire}
						h.Awakening = &p.Awakening{Current: p.Passive{ID: config.Hope, Level: 3}}
					} else {
						h.Skills = map[p.AbilitySlot]p.SkillID{p.SlotQ: p.PowerShot, p.SlotE: p.Snare, p.SlotR: p.Hunters}
						h.Awakening = &p.Awakening{Current: p.Passive{ID: config.Roll, Level: 1}}
					}
					frame(string(class), nil)
					frame(string(class)+"-hint", func() { r.hud.drawHotbar(*h, 0, 5) })
				}
				*h = original
				h.Skills = map[p.AbilitySlot]p.SkillID{p.SlotQ: p.Cleave, p.SlotE: p.Aegis, p.SlotR: p.Shout}
				h.Cooldowns = map[p.AbilitySlot]float32{p.SlotE: 3.2}
				h.DashCooldown = 1.3
				h.TemporaryHP = 32
				h.Awakening = &p.Awakening{Current: p.Passive{ID: config.Counter, Level: 1}}
				frame("hud", nil)
				frame("passive", func() { r.hud.drawHotbar(*h, 0, 5) })
				frame("q", func() { r.hud.drawHotbar(*h, 0, 2) })
				h.Awakening.Current.Level = 3
				h.Skills[p.SlotQ], h.Skills[p.SlotE] = h.Skills[p.SlotE], h.Skills[p.SlotQ]
				frame("swap", nil)
				frame("swapped-q", func() { r.hud.drawHotbar(*h, 0, 2) })
				frame("passive3", func() { r.hud.drawHotbar(*h, 0, 5) })
				captureHUDMotion(t, r, h, frame)
				r.chart = chartCamera{open: true, scale: 10}
				frame("map", r.MapOverlay(s, 1))
				s.Chests = []p.Chest{{Room: h.RoomID, Position: h.Position}}
				frame("chest-map", r.MapOverlay(s, 1))
				s.Chests = nil
				r.chart = chartCamera{}
				h.Offer = p.Offer{Token: 1, Choices: [3]p.Reward{{Skill: p.Shout}, {Upgrade: p.Upgrade{Ability: p.Cleave, Rarity: "Epic"}}, {Stat: "health"}}}
				s.WaitingForReward = true
				frame("reward", nil)
				r.HideRunDialogs = true
				pause := Menu{Settings: config.DefaultClientSettings(), InventoryBlocked: true}
				frame("pause-reward", func() { pause.Overlay(*h, func(p.Action) {}) })
				pause.confirm = true
				frame("leave", func() { pause.Overlay(*h, func(p.Action) {}) })
				r.HideRunDialogs = false
				r.reward = rewardSelection{token: 1, choice: 1}
				frame("slots", nil)
				r.reward.slot = p.SlotE
				frame("replace", nil)
				r.reward = rewardSelection{}
				s.WaitingForReward = false
				h.Offer = p.Offer{}
				h.RoomID = "hub"
				ui := Menu{trainingPage: 2}
				frame("training", func() { ui.TrainingPanel(s, *h, func(p.Action) {}) })
				h.RoomID = "yard"
				frame("yard", func() { ui.TrainingPanel(s, *h, func(p.Action) {}) })
				h.RoomID = "hub"
				ui.trainingReset = true
				frame("reset", func() { ui.TrainingPanel(s, *h, func(p.Action) {}) })
				h.RoomID = w.Snapshot().Players[0].RoomID
				h.RootedUntil = 3
				h.ShieldUntil = 4
				h.Resources.Mana = 10
				frame("effects", nil)
				h.RootedUntil, h.ShieldUntil = 0, 0
				ui.Party = p.LobbyInfo{ID: 1, HasSeed: true, Seed: r.Run.Seed}
				for _, host := range []p.EntityID{1, 2} {
					s.WaitingHost = host
					frame(fmt.Sprintf("waiting%d", host), func() { StartPanel(s, 1, func() {}); ui.WaitingSeed() })
				}
				s.WaitingHost = 0
				s.WaitingForReward = true
				frame("blocked", nil)
				s.WaitingForReward = false
				h.Resources.HP = 0
				h.TemporaryHP = 0
				h.Dead = true
				ally := *h
				ally.Resources.HP = 70
				ally.Dead = false
				ally.ID = 2
				ally.Name = "Ariadne"
				ally.Position.X += 2
				s.Players = append(s.Players, ally)
				r.UpdateCamera(s, 1, 1)
				frame("spectate", nil)
				s.Players = s.Players[:1]
				h = &s.Players[0]
				h.Dead = false
				h.Resources.HP = 90
				r.UpdateCamera(s, 1, 1)
				frame("revival", nil)
				s.Victory = true
				frame("victory", nil)
				r.HideRunDialogs = true
				frame("training-win", func() { ui.trainingReset = false; ui.TrainingPanel(s, *h, func(p.Action) {}) })
				r.HideRunDialogs = false
				s.Victory = false
				s.Defeat = true
				frame("defeat", nil)
				r.HideRunDialogs = true
				frame("training-loss", func() { ui.TrainingPanel(s, *h, func(p.Action) {}) })
				r.HideRunDialogs = false
				s.Defeat = false
			}
		}
		if pass == 0 {
			r.ToggleMode("")
		}
	}
}

func TestHotbarOrderAndSwap(t *testing.T) {
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		l := hotbar(size[0], size[1])
		b := l.bounds
		if b.X < 0 || b.X*2+b.Width != float32(size[0]) || b.Y+b.Height > float32(size[1]) {
			t.Fatal(b)
		}
		for i, r := range l.slots {
			if r.Y != l.slots[0].Y || r.X < b.X || r.X+r.Width > b.X+b.Width || r.Y < b.Y || r.Y+r.Height > b.Y+b.Height || i > 0 && l.slots[i-1].X+l.slots[i-1].Width >= r.X {
				t.Fatal(i, r)
			}
		}
	}
	h := p.PlayerState{Class: p.Guardian, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.Cleave, p.SlotR: p.Shout}}
	a := hotbarItems(h, 0)
	if a[0].icon != 3 || a[1].icon != 5 || a[2].key != "Q" || a[3].key != "E" || a[4].key != "R" || a[3].icon != -1 {
		t.Fatal(a)
	}
	h.Skills[p.SlotQ], h.Skills[p.SlotR] = h.Skills[p.SlotR], h.Skills[p.SlotQ]
	b := hotbarItems(h, 0)
	for _, i := range []int{2, 4} {
		old, next := a[i], b[6-i]
		if old.icon != next.icon || old.label != next.label || fmt.Sprint(old.lines) != fmt.Sprint(next.lines) || old.icon == b[i].icon {
			t.Fatal(old, next)
		}
	}
	h.Resources.Mana = 100
	h.RootedUntil = 3
	if hotbarItems(h, 1)[0].blocked == "" || hotbarItems(h, 3)[0].blocked != "" {
		t.Fatal("root timer")
	}
	h.Upgrades = p.Upgrades{{Ability: p.Dash, Rarity: "Legendary"}: true}
	if hotbarItems(h, 1)[0].blocked != "" {
		t.Fatal("dash cleanse")
	}
}

func TestRunWindows(t *testing.T) {
	r := Renderer{chart: chartCamera{open: true}, reward: rewardSelection{token: 2, choice: 1}}
	h := p.PlayerState{Awakening: &p.Awakening{Offer: p.AwakeningChoice{Room: "altar"}}}
	r.OpenAltar(h)
	r.chest.pending = true
	r.ResetRunWindows()
	if r.chart.open || r.reward.token != 0 || r.altar.state.Offer.Room != "" || r.AwaitingChest() {
		t.Fatal("stale epoch")
	}
	ui := Menu{TrainingOpen: true, trainingReset: true}
	ui.ToggleTraining(true)
	if !ui.TrainingOpen || ui.trainingReset {
		t.Fatal("Esc should only dismiss confirmation")
	}
	ui.ToggleTraining(true)
	if ui.TrainingOpen {
		t.Fatal("Esc should close T")
	}
	h.Dead = true
	s := p.Snapshot{Players: []p.PlayerState{h, {ID: 2}}}
	if spectator(s, h).ID != 2 {
		t.Fatal("spectator")
	}
	h.Dead = false
	if spectator(s, h).ID != h.ID {
		t.Fatal("revival")
	}
	for _, id := range []p.PassiveID{config.Roll, config.Hope, config.Blessing} {
		v := p.Passive{ID: id, Level: 3}
		if passiveWarning(v, nil) == "" || passiveWarning(v, map[p.AbilitySlot]p.SkillID{p.SlotR: p.Heal, p.SlotQ: p.PowerShot}) != "" {
			t.Fatal(id)
		}
	}
}

func TestRunSeed(t *testing.T) {
	prev := russian
	defer func() { russian = prev }()
	for _, ru := range []bool{false, true} {
		russian = ru
		for _, mode := range []string{"maze", "generated"} {
			run := p.Welcome{Mode: mode, Seed: math.MinInt64, Fallback: true}
			if runSeed(run, true) != "" {
				t.Fatal("duplicate seed")
			}
			expected := altarText("Seed", "Сид") + " -9223372036854775808  /  "
			if mode == "maze" {
				expected += altarText("Backup maze", "Запасной лабиринт")
			} else {
				expected += altarText("Standard map", "Стандартная карта")
			}
			if got := runSeed(run, false); got != expected {
				t.Fatal(got)
			}
		}
	}
}

// Start each hall with a fresh epoch so a fight in one hall cannot lock the next.
func TestTrainingHallFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Training halls")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.Run.Mode = "training"
	if len(trainingRooms) != 20 {
		t.Fatal(len(trainingRooms))
	}
	for i, id := range trainingRooms {
		w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("")
		if err = w.AddPlayer(1, "Ariadne", p.Cleric); err != nil {
			t.Fatal(err)
		}
		m, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		run := uint64(i + 1)
		r.InstallMap(run, m)
		room := w.Dungeon.Room(id)
		if room == nil {
			t.Fatal(id)
		}
		w.Players[1].Position = room.Bounds.Center()
		w.Step(config.FixedDelta)
		if w.Players[1].RoomID != id {
			t.Fatal(id, w.Players[1].RoomID)
		}
		if id == "yard" {
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Sequence: 1, Epoch: 1, Command: "wound"}); err != nil {
				t.Fatal(err)
			}
			wounded := 0
			for _, hero := range w.Snapshot().Players {
				if hero.ID != 1 && !hero.Dead && hero.Resources.HP < hero.Resources.MaxHP {
					wounded++
				}
			}
			if wounded == 0 {
				t.Fatal("no wounded allies")
			}
		}
		s := w.Snapshot()
		s.RunID = run
		for range 2 {
			for _, size := range [][2]int{{800, 540}, {1280, 720}} {
				rl.SetWindowSize(size[0], size[1])
				rl.PollInputEvents()
				r.UpdateCamera(s, 1, 1)
				for _, lang := range []string{"ru", "en"} {
					SetLanguage(lang)
					r.Draw(s, 1, w.Players[1].Position, nil, func() {
						captureMenuSize(t, fmt.Sprintf("%02d-%s-%s-%s-%d", i+1, id, r.Mode(), lang, size[0]), size[0], size[1])
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
}
