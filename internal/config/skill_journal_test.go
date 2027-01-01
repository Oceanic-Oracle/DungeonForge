package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestSkillJournalOnlyAcceptedBaseSkills(t *testing.T) {
	run := p.Welcome{Mode: "maze", Seed: 15, RunID: 600, Class: p.Ranger, PlayerID: 2}
	u := p.Upgrade{Ability: p.Rain, Rarity: "Epic"}
	s := p.Snapshot{RunID: run.RunID, Players: []p.PlayerState{
		{ID: 1, Class: p.Guardian, RewardHistory: []p.Reward{{Skill: p.Shout}}},
		{ID: 2, Class: p.Ranger, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.PowerShot, p.SlotR: p.RoyalFalcon}, Upgrades: p.Upgrades{u: true},
			Offer: p.Offer{Token: 33, Choices: [3]p.Reward{{Skill: p.FletchingWind}}}, RewardHistory: []p.Reward{
				{Skill: p.Rain}, {Skill: p.Hunters}, {Skill: p.Rain}, {Skill: p.Snare}, {Skill: p.PowerShot},
				{Skill: p.Shout}, {Skill: p.FletchingWind, Upgrade: u}, {Skill: p.RoyalFalcon, Stat: "health"}, {Upgrade: u},
			}},
	}}
	// Rain/Hunters were accepted and later removed from the bar. Royal
	// Falcon merely appears equipped, Fletching Wind is only an offer.
	want := []SkillJournalEntry{{Version: 1, Key: SkillJournalKey{p.Ranger, p.Rain}, ObservedRarity: "Epic", RunID: 600}, {Version: 1, Key: SkillJournalKey{p.Ranger, p.Hunters}, ObservedRarity: "Legendary", RunID: 600}}
	if got := SkillJournalEntriesFromSnapshot(run, s); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	if got := JournalEntriesFromSnapshot(run, s); len(got) != 1 || got[0].Key.Ability != p.Rain || got[0].Key.Rarity != "Epic" {
		t.Fatal("base skill leaked into modifier collection", got)
	}
	bad := run
	bad.Mode = "training"
	if got := SkillJournalEntriesFromSnapshot(bad, s); len(got) != 0 {
		t.Fatal("training mode", got)
	}
	bad = run
	bad.PlayerID = 99
	if got := SkillJournalEntriesFromSnapshot(bad, s); len(got) != 0 {
		t.Fatal("foreign hero", got)
	}
	n := s
	n.RunID++
	if got := SkillJournalEntriesFromSnapshot(run, n); len(got) != 0 {
		t.Fatal("foreign run", got)
	}
	n = s
	n.WaitingHost = 1
	if got := SkillJournalEntriesFromSnapshot(run, n); len(got) != 0 {
		t.Fatal("unstarted", got)
	}
	n = s
	n.Training.Epoch = 1
	if got := SkillJournalEntriesFromSnapshot(run, n); len(got) != 0 {
		t.Fatal("training epoch", got)
	}
	// Old cast totals, even high-rarity skills, aren't accepted choices.
	n = s
	n.Players = nil
	n.Stats = &p.RunStats{Heroes: []p.HeroStats{{ID: 2, Class: p.Ranger, Skills: map[p.SkillID]p.SkillStats{p.Rain: {Casts: 13}}}}}
	if got := SkillJournalEntriesFromSnapshot(run, n); len(got) != 0 {
		t.Fatal("cast history guessed", got)
	}
}

func TestSkillJournalSeparateMarkerMigration(t *testing.T) {
	profile := ProgressionPath(filepath.Join(t.TempDir(), "client.json"))
	modifier := UpgradeJournalEntry{Version: 1, Key: UpgradeJournalKey{p.Ranger, p.Rain, "Epic"}, RunID: 9, Source: "fountain"}
	if err := (UpgradeJournal{}).Save(profile, modifier); err != nil {
		t.Fatal(err)
	}
	modifierPath := filepath.Join(journalDirectory(profile), journalName(modifier.Key))
	before, err := os.ReadFile(modifierPath)
	if err != nil {
		t.Fatal(err)
	}
	old := RunRecord{RunID: 4, Seed: 15, Hero: p.HeroStats{Class: p.Ranger, Skills: map[p.SkillID]p.SkillStats{p.Rain: {Casts: 5}}}}
	if err := (History{}).Save(profile, old); err != nil {
		t.Fatal(err)
	}
	j, err := LoadSkillJournal(profile)
	if err != nil || len(j) != 0 {
		t.Fatal("old marker or casts leaked", j, err)
	}
	if _, err = os.Stat(skillJournalDirectory(profile)); !os.IsNotExist(err) {
		t.Fatal("load created folder", err)
	}
	// Historical observations preserve the rarity at recording even if
	// the current client's config gives that ability another rarity.
	e := SkillJournalEntry{Version: 1, Key: SkillJournalKey{p.Ranger, p.Rain}, ObservedRarity: "Legendary", RunID: 10}
	if err = j.Save(profile, e); err != nil {
		t.Fatal(err)
	}
	next := e
	next.ObservedRarity = "Epic"
	next.RunID = 11
	for range 3 {
		if err = j.Save(profile, next); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := LoadSkillJournal(profile)
	if err != nil || len(loaded) != 1 || loaded[e.Key] != e {
		t.Fatal(loaded, err)
	}
	// Same ability+rarity in the other collection is not the same item, and
	// none of the existing upgrade/runs files are changed.
	after, err := os.ReadFile(modifierPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("modifier marker rewritten", err)
	}
	mods, err := LoadUpgradeJournal(profile)
	if err != nil || len(mods) != 1 || mods[modifier.Key] != modifier {
		t.Fatal(mods, err)
	}
	runs, err := LoadHistory(profile)
	if err != nil || len(runs) != 1 || runs[4].Hero.Skills[p.Rain].Casts != 5 {
		t.Fatal(runs, err)
	}
	other := SkillJournalEntry{Version: 1, Key: SkillJournalKey{p.Guardian, p.Shout}, ObservedRarity: "Epic", RunID: 12}
	if err = loaded.Save(profile, other); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(skillJournalDirectory(profile), skillJournalName(e.Key))
	if err = os.WriteFile(path, []byte(`{"broken":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadSkillJournal(profile)
	if err == nil || len(loaded) != 1 || loaded[other.Key] != other {
		t.Fatal(loaded, err)
	}
	mods, err = LoadUpgradeJournal(profile)
	if err != nil || len(mods) != 1 {
		t.Fatal("broken skill marker affected modifiers", mods, err)
	}
}
