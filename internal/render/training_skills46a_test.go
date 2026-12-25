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
	"slices"
	"testing"
	"time"
)

// Verify every class gets all twelve distinct rows (basic + dash + 10 skills)
// without shifting any old muscle-memory bindings off the first page.
func TestTrainingBookPage46a(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		skills := config.UpgradeableSkills[class]
		first, zero, np := skillBookPage(skills, -4)
		second, one, mp := skillBookPage(skills, 90)
		if zero != 0 || one != 1 || np != 2 || mp != 2 || len(first) != 6 || len(second) != 6 ||
			first[0] != p.BasicAttack || first[1] != p.Dash || !slices.Equal(first[2:], skills[:4]) || !slices.Equal(second, skills[4:]) {
			t.Fatalf("%v: first %v second %v", class, first, second)
		}
	}
}

func TestTrainingSkillCatalog46aFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	for _, size := range [][2]int{{800, 540}, {1440, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) { trainingBook46aFrame(t, size) })
	}
}

func trainingBook46aFrame(t *testing.T, size [2]int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	// SDL's headless driver can leave the physical drawable at its original
	// dimensions after SetWindowSize, even if the logical dimensions change.
	rl.InitWindow(int32(size[0]), int32(size[1]), "DungeonForge training catalog 46A")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	rl.PollInputEvents()
	x, y := int32(rl.GetScreenWidth()/2)-368, int32(rl.GetScreenHeight()/2)-246
	if x < 0 || y < 0 {
		t.Fatal("panel not fully on screen")
	}
	for _, lang := range []string{"ru", "en"} {
		SetLanguage(lang)
		for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
			w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Viewer", class); err != nil {
				t.Fatal(err)
			}
			ui := Menu{TrainingOpen: true}
			ui.Settings.ReducedMotion = true
			ui.BeginUIFrame(time.Unix(1, 0), true)
			id := config.UpgradeableSkills[class][9]
			file := fmt.Sprintf("%s-%s-%d", class, lang, size[0])
			seq := uint32(0)
			send := func(a p.Action) {
				seq++
				a.Sequence = seq
				a.Epoch = w.Snapshot().Training.Epoch
				if err := w.ApplyAction(1, a); err != nil {
					t.Fatalf("%v: %v", a, err)
				}
			}
			draw := func(px, py int32, click bool, save string) {
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
				rl.PollInputEvents()
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{px, py}})
				if click {
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
				}
				rl.BeginDrawing()
				rl.ClearBackground(ink)
				shot := w.Snapshot()
				ui.TrainingPanel(shot, shot.Players[0], send)
				if save != "" {
					captureMenu(t, "catalog-"+file+"-"+save)
				}
				rl.EndDrawing()
			}
			draw(x+445, y+111, true, "")
			if ui.trainingPage != 1 {
				t.Fatal("skills tab did not open")
			}
			draw(x+150, y+152, true, "")
			draw(0, 0, false, "list")
			if ui.trainingSkillPage != 1 {
				t.Fatal("new skills page did not open")
			}
			draw(x+97, y+173+5*42+16, true, "")
			if ui.trainingSkillDetail != id || seq != 0 {
				t.Fatal("show details mutated build", seq, ui.trainingSkillDetail, id)
			}
			for i, rar := range config.UpgradeRarities {
				draw(x+685, y+261+int32(i)*40+17, true, "")
				if !w.Players[1].Upgrades[p.Upgrade{Ability: id, Rarity: rar}] {
					t.Fatal("missing upgrade", class, id, rar)
				}
			}
			draw(x+636, y+456, true, "")
			if w.Players[1].Skills[p.SlotR] != id || seq != 5 {
				t.Fatal("failed to bind from detail page", seq)
			}
			draw(0, 0, false, "detail")
			// With all four upgrades applied, verify every visible text block
			// wraps to fit rather than overlapping another upgrade or footer.
			hero := w.Snapshot().Players[0]
			checkUI := func(name string, draw func()) {
				rl.BeginDrawing()
				rl.ClearBackground(ink)
				draw()
				captureMenu(t, name+"-"+file)
				rl.EndDrawing()
			}
			ready := Renderer{}
			bar := screenHotbar().slots[4]
			rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{int32(bar.X + bar.Width/2), int32(bar.Y + 5)}})
			checkUI("hotbar", func() { ready.drawAbilities(hero, 0) })
			if item := hotbarItems(hero, 0)[4]; item.icon != skillIcon[id] || len(item.lines) != 6 {
				t.Fatal("missing four upgrades on the hotbar", item)
			}
			inv := Menu{}
			inv.OpenInventory(true)
			iw := min(int32(960), int32(size[0])-40)
			midX := int32(size[0])/2 - iw/2 + iw/3 + 12
			sw := (iw - iw/3 - 40) / 3
			rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{midX + 2*(sw+8) + sw/2, int32(size[1])/2 - 192 + 127}})
			checkUI("inventory", func() { inv.Overlay(hero, send) })
			offer := hero
			// Real content, with an intentionally mixed 3-card UI fixture.
			sk := config.UpgradeableSkills[class]
			offer.Offer = p.Offer{Token: 99, Choices: [3]p.Reward{{Skill: sk[4]}, {Skill: sk[8]}, {Upgrade: p.Upgrade{Ability: sk[9], Rarity: "Legendary"}}}}
			checkUI("rewards", func() { ready.upgradeContents(offer) })
			if seq != 5 {
				t.Fatal("inspecting a skill triggered a command")
			}

			for _, skill := range config.UpgradeableSkills[class] {
				a := config.SkillStats(skill, config.Classes[class].Abilities[skill], hero.Upgrades)
				check := func(s string, width, preferred, height int32) {
					t.Helper()
					lines, n := fittedLines(s, width, preferred, height)
					if s == "" || int32(len(lines))*(n+3) > height {
						t.Fatalf("%s %s %s exceeds %dx%d (size %d): %q", class, skill, lang, width, height, n, s)
					}
				}
				check(skillEffect(skill, a), 685, 18, 57)
				_, _, cardWidth := currentRewardLayout().card(0)
				check(skillCardEffect(skill, a), cardWidth-32, 18, 100)
				for _, rar := range config.UpgradeRarities {
					check(catalogUpgrade(class, skill, rar), 491, 16, 32)
				}
			}
			draw(x+80, y+160, true, "")
			if ui.trainingSkillDetail != "" || ui.trainingSkillPage != 1 {
				t.Fatal("detail back did not preserve page")
			}
			draw(x+60, y+152, true, "")
			if ui.trainingSkillPage != 0 {
				t.Fatal("base page not available")
			}
			// Changing classes must not revive another class's selected row.
			draw(x+145, y+152, true, "")
			draw(x+72, y+400, true, "")
			draw(x+304, y+111, true, "")
			draw(x+16+236*int32((slices.Index([]p.ClassID{p.Guardian, p.Ranger, p.Cleric}, class)+1)%3)+96, y+159, true, "")
			draw(x+445, y+111, true, "")
			if ui.trainingSkillDetail != "" || ui.trainingSkillPage != 0 {
				t.Fatal("old class page leaked", class, ui.trainingClass)
			}
		}
	}
}
