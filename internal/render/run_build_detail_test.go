package render

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Synthetic but internally consistent historical receipt. Rare Power shot
// deliberately exercises an older catalogue rarity; the retired ID is valid
// historical data but has no current description. Rain was acquired, then
// removed from final slots. The actual desktop smoke uses a real run record.
func buildHistoryReceipt() config.RunRecord {
	retired := p.SkillID("retired_skill_from_an_older_catalog")
	b := &config.RunBuild{Version: 1, Level: 13, Slots: [3]config.RunBuildSkill{{Skill: p.PowerShot, Rarity: "Rare"}, {Skill: p.RoyalFalcon, Rarity: "Legendary"}, {}},
		FountainCards: []config.RunBuildCard{
			{Kind: "skill", Skill: p.Rain, Rarity: "Epic"},
			{Kind: "modifier", Skill: p.PowerShot, Rarity: "Legendary"},
			{Kind: "stat", Stat: "health"},
			{Kind: "skill", Skill: p.RoyalFalcon, Rarity: "Legendary"},
			{Kind: "modifier", Skill: p.Dash, Rarity: "Epic"},
			{Kind: "modifier", Skill: p.BasicAttack, Rarity: "Rare"},
			{Kind: "stat", Stat: "resource"},
			{Kind: "modifier", Skill: p.Rain, Rarity: "Rare"},
			{Kind: "skill", Skill: retired, Rarity: "Rare"},
			{Kind: "modifier", Skill: retired, Rarity: "Common"},
			{Kind: "modifier", Skill: p.RoyalFalcon, Rarity: "Common"},
			{Kind: "modifier", Skill: p.BasicAttack, Rarity: "Epic"},
		},
		FinalModifiers: []p.Upgrade{
			{Ability: p.BasicAttack, Rarity: "Rare"}, {Ability: p.BasicAttack, Rarity: "Epic"}, {Ability: p.Dash, Rarity: "Epic"},
			{Ability: p.PowerShot, Rarity: "Legendary"}, {Ability: p.Rain, Rarity: "Rare"}, {Ability: retired, Rarity: "Common"}, {Ability: p.RoyalFalcon, Rarity: "Common"},
		},
	}
	return config.RunRecord{RunID: 101, Finished: 1798676600, Seed: math.MinInt64, Won: true, Seconds: 1100, Rooms: 25, Hero: p.HeroStats{Class: p.Ranger, SkillStats: p.SkillStats{Damage: 4128}, Skills: map[p.SkillID]p.SkillStats{p.PowerShot: {Casts: 21}, p.RoyalFalcon: {Casts: 3}, p.Rain: {Casts: 7}, p.BasicAttack: {Casts: 99}, p.Dash: {Casts: 15}, retired: {Casts: 2}}}, Layout: &config.RunMapSignature{Generator: 19, Schema: 2, PublicSHA256: strings.Repeat("d", 64), Attempt: 1}, Build: b}
}

func TestRunBuildReadOnlyPresentation(t *testing.T) {
	row := buildHistoryReceipt()
	if !row.Build.Known() {
		t.Fatal("invalid test receipt", row.Build)
	}
	defer SetLanguage("en")
	SetLanguage("en")
	if got := historyBuildSkillName(row.Hero.Class, p.PowerShot); got != Text(config.Classes[p.Ranger].Abilities[p.PowerShot].Name) {
		t.Fatal("current catalogue name not used", got)
	}
	if historyBuildSkillName(row.Hero.Class, p.BasicAttack) != Text("Basic attack") || historyBuildSkillName(row.Hero.Class, p.Dash) != Text("Dash") {
		t.Fatal("base actions not identified")
	}
	if got := historyBuildSkillName(row.Hero.Class, row.Build.FountainCards[8].Skill); !strings.Contains(got, "Not in catalog") || !strings.Contains(got, string(row.Build.FountainCards[8].Skill)) {
		t.Fatal("retired skill fallback", got)
	}
	if historyBuildModCount(row.Build, p.BasicAttack) != 2 || historyBuildModCount(row.Build, p.Dash) != 1 || historyBuildOffSlotCount(row.Build) != 2 {
		t.Fatal("incorrect final modifier count")
	}
	if historyBuildUsage(row, p.PowerShot) != "Mods 1  ·  Casts 21" || historyBuildPosition(row.Build, p.Rain) != "Not equipped" || historyBuildPosition(row.Build, p.RoyalFalcon) != "Slot 2" {
		t.Fatal("whole-run usage or final location wrong")
	}
	// The acquired skill is still a receipt even if no longer equipped. The
	// stored Epic rarity is separate from the current name and the final slot.
	kind, name, rarity, pos := historyBuildCardLabels(row.Hero.Class, row.Build, row.Build.FountainCards[0])
	if kind != "Skill" || name != historyBuildSkillName(row.Hero.Class, p.Rain) || rarity != "Epic" || pos != "Not equipped" {
		t.Fatal(kind, name, rarity, pos)
	}
	kind, name, rarity, pos = historyBuildCardLabels(row.Hero.Class, row.Build, row.Build.FountainCards[6])
	if kind != "Stat" || name != "Class resource" || rarity != "—" || pos != "—" || strings.ContainsAny(name, "0123456789") {
		t.Fatal("invented stat values", kind, name, rarity, pos)
	}
	if row.Build.Slots[0].Rarity != "Rare" {
		t.Fatal("historical rarity mutated")
	}
	for _, v := range []struct{ total, page, wantPage, pages, start, end int }{{0, 7, 0, 1, 0, 0}, {12, 0, 0, 3, 0, 5}, {12, 1, 1, 3, 5, 10}, {12, 6, 2, 3, 10, 12}, {7, 1, 1, 2, 5, 7}} {
		a, b, c, d := historyBuildPages(v.total, v.page)
		if a != v.wantPage || b != v.pages || c != v.start || d != v.end {
			t.Fatal(v, a, b, c, d)
		}
	}
}

func TestRunBuildSelectionPreservedAndFilterSafe(t *testing.T) {
	row := buildHistoryReceipt()
	m := Menu{History: config.History{row.RunID: row}, historyOpen: true, historySelected: row.RunID, historyBuild: historyBuildView{runID: row.RunID, tab: buildFountains, page: 2}}
	if got, ok := m.historyBuildRecord(); !ok || got.RunID != row.RunID {
		t.Fatal("selected build not found")
	}
	// A pending completion retry can insert newer rows without changing the
	// currently displayed run. Returning to history must keep its identity.
	for i := 0; i < 7; i++ {
		other := row
		other.RunID = uint64(300 + i)
		other.Finished += int64(100 + i)
		m.History[other.RunID] = other
	}
	m.closeHistoryBuild()
	if m.historyBuild != (historyBuildView{}) || m.historySelected != row.RunID || m.runPage != 1 {
		t.Fatal("selection or page not preserved", m.historySelected, m.runPage)
	}
	m.historyBuild = historyBuildView{runID: row.RunID}
	m.statsClass = p.Cleric
	if _, ok := m.historyBuildRecord(); ok {
		t.Fatal("wrong class filter exposed build")
	}
	m.statsClass = ""
	m.historySelected = 300
	if _, ok := m.historyBuildRecord(); ok {
		t.Fatal("stale selection exposed build")
	}
	m.historySelected = row.RunID
	m.journalOpen = true
	if _, ok := m.historyBuildRecord(); ok {
		t.Fatal("journal exposed build")
	}
	m.journalOpen = false
	m.historyBuild = historyBuildView{runID: row.RunID, tab: buildFountains, page: 2}
	m.historyBuildTab(buildModifiers)
	if m.historyBuild.page != 0 || m.historyBuild.tab != buildModifiers {
		t.Fatal("pagination leaked between build tabs")
	}
	legacy := row
	legacy.Build = nil
	m.History[row.RunID] = legacy
	if got, ok := m.historyBuildRecord(); !ok || got.Build.Known() {
		t.Fatal("legacy run should open unknown view", got, ok)
	}
}

func historyBuildDiskFixture(t *testing.T) config.History {
	t.Helper()
	profile := t.TempDir()
	h := config.History{}
	row := buildHistoryReceipt()
	if err := h.Save(profile, row); err != nil {
		t.Fatal(err)
	}
	legacy := row
	legacy.RunID, legacy.Finished, legacy.Seed, legacy.Build = 102, row.Finished-10, math.MaxInt64, nil
	if err := h.Save(profile, legacy); err != nil {
		t.Fatal(err)
	}
	malformed := legacy
	malformed.RunID, malformed.Finished = 103, row.Finished-20
	if err := h.Save(profile, malformed); err != nil {
		t.Fatal(err)
	}
	// The optional bad build is discarded by the existing history decoder,
	// but its legitimate stats and seed remain available to the menu.
	name := filepath.Join(profile, "runs", fmt.Sprintf("%016x.json", malformed.RunID))
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err = json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	object["build"] = json.RawMessage(`{"version":99,"level":1,"slots":[{},{},{}]}`)
	if data, err = json.Marshal(object); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	other := row
	other.RunID, other.Finished, other.Hero.Class = 104, row.Finished+10, p.Cleric
	if err = h.Save(profile, other); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadHistory(profile)
	if err != nil || len(loaded) != 4 || !loaded[row.RunID].Build.Known() || loaded[legacy.RunID].Build.Known() || loaded[malformed.RunID].Build.Known() {
		t.Fatal("history fixture reload", loaded, err)
	}
	return loaded
}

func TestRunBuildHistoryFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	history := historyBuildDiskFixture(t)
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
				saved := activeBindings
				defer SetActiveBindings(saved)
				bindings := config.DefaultBindings()
				bindings[config.BindSkillQ] = [config.BindSlots]config.BindKey{"V"}
				bindings[config.BindSkillE] = [config.BindSlots]config.BindKey{"B"}
				bindings[config.BindSkillR] = [config.BindSlots]config.BindKey{"N"}
				SetActiveBindings(bindings)
				if BindLabel(config.BindSkillQ) == "Q" {
					t.Fatal("fixture did not remap slot")
				}
				m := Menu{History: history, Settings: config.DefaultClientSettings(), historyOpen: true, historySelected: 101, statsClass: p.Ranger}
				m.Settings.Bindings, m.Settings.ReducedMotion = bindings, true
				x, y := int32(size[0]/2), int32(size[1]/2)
				draw := func() { m.statistics(x, y) }
				frame := func(name string) {
					t.Helper()
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
					rl.PollInputEvents()
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					draw()
					captureMenuSize(t, fmt.Sprintf("build-history-%s-%s-%d", name, lang, size[0]), size[0], size[1])
					rl.EndDrawing()
				}
				click := func(px, py int32) {
					t.Helper()
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
					rl.PollInputEvents()
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{px, py}})
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
					if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
						t.Fatal("click edge missing")
					}
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					draw()
					rl.EndDrawing()
				}
				frame("selected-long-seed")
				click(x+260, y+75) // existing exact-seed copy button: unchanged
				if m.historyCopied != 101 || rl.GetClipboardText() != historySeedText(math.MinInt64) {
					t.Fatal("history copy changed/truncated", m.historyCopied, rl.GetClipboardText())
				}
				click(x+92, y+75)
				if m.historyBuild.runID != 101 {
					t.Fatal("build button not opened")
				}
				frame("final-slots-remapped")
				click(x+260, y-160) // subview's copy button, also exact
				if rl.GetClipboardText() != historySeedText(math.MinInt64) || m.historyBuild.runID != 101 {
					t.Fatal("subview copy or selection changed", rl.GetClipboardText())
				}
				click(x-1, y-108)
				if m.historyBuild.tab != buildFountains {
					t.Fatal("wrong fountain tab")
				}
				frame("fountains-first")
				click(x+84, y+146)
				if m.historyBuild.page != 1 {
					t.Fatal("fountain next page")
				}
				frame("fountains-second-retired")
				click(x+84, y+146)
				if m.historyBuild.page != 2 {
					t.Fatal("fountain final page")
				}
				frame("fountains-last")
				click(x+237, y-108)
				if m.historyBuild.tab != buildModifiers || m.historyBuild.page != 0 {
					t.Fatal("modifier tab pagination leaked")
				}
				frame("modifiers-first")
				click(x+84, y+146)
				if m.historyBuild.page != 1 {
					t.Fatal("modifier page")
				}
				frame("modifiers-last")
				click(x+268, y-218)
				if m.historyBuild.runID != 0 || m.historySelected != 101 || m.statsClass != p.Ranger || m.runPage != 0 {
					t.Fatal("return lost selected row/filter")
				}
				frame("return-history")
				click(x, y-101+32+10) // older legacy row
				if m.historySelected != 102 {
					t.Fatal("legacy selection")
				}
				click(x+92, y+75)
				frame("legacy-unknown")
				// Esc returns to the list, not Home; exercise a real key edge.
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 1, Params: [4]int32{rl.KeyEscape}})
				rl.PollInputEvents()
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 2, Params: [4]int32{rl.KeyEscape}})
				if !rl.IsKeyPressed(rl.KeyEscape) {
					t.Fatal("escape edge missing")
				}
				rl.BeginDrawing()
				rl.ClearBackground(ink)
				draw()
				rl.EndDrawing()
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 1, Params: [4]int32{rl.KeyEscape}})
				rl.PollInputEvents()
				if m.historyBuild.runID != 0 || !m.historyOpen || m.historySelected != 102 {
					t.Fatal("escape lost legacy row")
				}
				click(x, y-101+64+10) // malformed optional build, valid run
				if m.historySelected != 103 {
					t.Fatal("malformed selection")
				}
				click(x+92, y+75)
				frame("malformed-unknown")
				m.statsClass = p.Cleric // e.g. invalidated filter
				frame("wrong-filter-no-stale")
				if m.historyBuild.runID != 0 || m.historySelected != 104 {
					t.Fatal("stale wrong-filter build")
				}
			})
		}
	}
}
