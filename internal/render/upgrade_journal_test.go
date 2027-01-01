package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func journalUIFixture(t *testing.T) config.UpgradeJournal {
	t.Helper()
	profile := t.TempDir()
	j, err := config.LoadUpgradeJournal(profile)
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []config.UpgradeJournalKey{
		{Class: p.Guardian, Ability: p.BasicAttack, Rarity: "Legendary"},
		{Class: p.Guardian, Ability: p.Dash, Rarity: "Epic"},
		{Class: p.Guardian, Ability: p.LastBastion, Rarity: "Legendary"},
		{Class: p.Ranger, Ability: p.PowerShot, Rarity: "Legendary"},
		{Class: p.Ranger, Ability: p.HareTurn, Rarity: "Epic"},
		{Class: p.Ranger, Ability: p.Snare, Rarity: "Epic"},
		{Class: p.Cleric, Ability: p.VotiveThread, Rarity: "Legendary"},
		{Class: p.Cleric, Ability: p.Heal, Rarity: "Epic"},
	} {
		source := "fountain"
		if i == 4 {
			source = "deal"
		}
		e := config.UpgradeJournalEntry{Version: 1, Key: k, Source: source, RunID: uint64(i + 1)}
		if err = j.Save(profile, e); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := config.LoadUpgradeJournal(profile)
	if err != nil || len(loaded) != len(j) {
		t.Fatal(loaded, err)
	}
	return loaded
}

func skillJournalUIFixture(t *testing.T) config.SkillJournal {
	t.Helper()
	profile := t.TempDir()
	j, err := config.LoadSkillJournal(profile)
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []config.SkillJournalKey{
		{Class: p.Guardian, Skill: p.Shout}, {Class: p.Guardian, Skill: p.Avatar}, {Class: p.Guardian, Skill: p.LastBastion},
		{Class: p.Ranger, Skill: p.Rain}, {Class: p.Ranger, Skill: p.Hunters}, {Class: p.Ranger, Skill: p.FletchingWind}, {Class: p.Ranger, Skill: p.RoyalFalcon},
		{Class: p.Cleric, Skill: p.Wave}, {Class: p.Cleric, Skill: p.Sanctuary}, {Class: p.Cleric, Skill: p.VotiveThread},
	} {
		e := config.SkillJournalEntry{Version: 1, Key: k, ObservedRarity: config.Classes[k.Class].Abilities[k.Skill].Rarity, RunID: uint64(i + 1)}
		if err = j.Save(profile, e); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := config.LoadSkillJournal(profile)
	if err != nil || len(loaded) != len(j) {
		t.Fatal(loaded, err)
	}
	return loaded
}

func TestJournalRowsOnlyDiscovered(t *testing.T) {
	j := journalUIFixture(t)
	if len(journalRows(j, "", "")) != 8 || len(journalRows(j, p.Ranger, "")) != 3 || len(journalRows(j, p.Ranger, "Epic")) != 2 || len(journalRows(j, p.Cleric, "Legendary")) != 1 || len(journalRows(config.UpgradeJournal{}, "", "")) != 0 {
		t.Fatal("wrong discovered-only class/rarity filter")
	}
	for _, e := range journalRows(j, p.Ranger, "") {
		title, desc := journalRowInfo(e)
		if title == "" || desc == "" || e.Key.Ability == p.Hunters {
			t.Fatal("unrevealed or invalid journal row", e, title, desc)
		}
	}
	rows := journalRows(j, p.Guardian, "")
	if rows[0].Key.Rarity != "Legendary" || rows[len(rows)-1].Key.Rarity != "Epic" {
		t.Fatal("unstable rarity order", rows)
	}
}

func TestSkillJournalCategorySeparate(t *testing.T) {
	mods, skills := journalUIFixture(t), skillJournalUIFixture(t)
	m := Menu{UpgradeJournal: mods, SkillJournal: skills}
	if len(m.journalDisplay()) != 8 {
		t.Fatal("wrong modifier count")
	}
	m.journalSkills = true
	if len(m.journalDisplay()) != 10 {
		t.Fatal("mixed base/modifier count")
	}
	m.statsClass = p.Ranger
	if len(m.journalDisplay()) != 4 || len(skillJournalRows(skills, p.Ranger, "Epic")) != 2 || len(skillJournalRows(skills, p.Ranger, "Legendary")) != 2 {
		t.Fatal("wrong skill filters")
	}
	// The acquired skill's observed rarity may differ from today's catalog.
	e := config.SkillJournalEntry{Version: 1, Key: config.SkillJournalKey{Class: p.Ranger, Skill: p.Rain}, ObservedRarity: "Legendary", RunID: 22}
	m.SkillJournal = config.SkillJournal{e.Key: e}
	rows := m.journalDisplay()
	if len(rows) != 1 || rows[0].rarity != "Legendary" {
		t.Fatal("rarity overwritten with current catalog", rows)
	}
	baseTitle, baseDesc := skillJournalRowInfo(e)
	base := config.Classes[p.Ranger].Abilities[p.Rain]
	if baseTitle != Text(base.Name) || baseDesc != skillCardEffect(p.Rain, config.SkillStats(p.Rain, base, nil)) {
		t.Fatal("base description upgraded or changed", baseTitle, baseDesc)
	}
	m.journalSkills = false
	if len(m.journalDisplay()) != 3 {
		t.Fatal("skill filter leaked into modifier collection")
	}
}

func TestUpgradeJournalFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	j, skills := journalUIFixture(t), skillJournalUIFixture(t)
	defer SetLanguage("ru")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			rl.SetConfigFlags(rl.FlagWindowHidden)
			bindTestWindow(rl.InitWindow, size[0], size[1])
			defer rl.CloseWindow()
			defer LoadUIFont()()
			defer CloseUI()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				// Check every high-rarity base description for fit, but never
				// render unrecorded catalogue entries into the journal frames.
				for class, definition := range config.Classes {
					for id, a := range definition.Abilities {
						if a.Rarity != "Epic" && a.Rarity != "Legendary" {
							continue
						}
						e := config.SkillJournalEntry{Version: 1, Key: config.SkillJournalKey{Class: class, Skill: id}, ObservedRarity: a.Rarity, RunID: 1}
						_, desc := skillJournalRowInfo(e)
						lines, font := fittedLines(desc, 684, 15, 32)
						if len(lines) > 2 || len(lines)*int(font+3) > 32 {
							t.Fatalf("%s base description too tall: %v", lang, e.Key)
						}
					}
				}
				m := Menu{Settings: config.DefaultClientSettings(), UpgradeJournal: j, SkillJournal: skills, journalOpen: true}
				for _, category := range []bool{false, true} {
					m.journalSkills = category
					for _, e := range m.journalDisplay() {
						lines, font := fittedLines(e.description, 684, 15, 32)
						if len(lines) > 2 || len(lines)*int(font+3) > 32 {
							t.Fatalf("%s description does not fit %v", lang, e)
						}
					}
					last := (len(m.journalDisplay()) - 1) / 3
					for _, page := range []struct {
						name   string
						class  p.ClassID
						rarity string
						page   int
						empty  bool
					}{
						{"first", "", "", 0, false}, {"last", "", "", last, false}, {"ranger-epic", p.Ranger, "Epic", 0, false}, {"empty", p.Cleric, "Legendary", 0, true},
					} {
						m.statsClass, m.journalRarity, m.journalPage = page.class, page.rarity, page.page
						m.UpgradeJournal, m.SkillJournal = j, skills
						if page.empty {
							if category {
								m.SkillJournal = config.SkillJournal{}
							} else {
								m.UpgradeJournal = config.UpgradeJournal{}
							}
						}
						rl.BeginDrawing()
						rl.ClearBackground(rgb(0x171f30))
						m.statistics(int32(size[0]/2), int32(size[1]/2))
						kind := "modifiers"
						if category {
							kind = "skills"
						}
						captureMenuSize(t, fmt.Sprintf("atlas-journal-%s-%s-%s-%d", kind, page.name, lang, size[0]), size[0], size[1])
						rl.EndDrawing()
					}
					// Reset all filters before testing the other category's counts.
					m.statsClass, m.journalRarity, m.journalPage = "", "", 0
					m.UpgradeJournal, m.SkillJournal = j, skills
				}
			}
		})
	}
}
