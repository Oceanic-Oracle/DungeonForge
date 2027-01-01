package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestProfileAbandonedTemporaryWritesDoNotReplacePublishedData(t *testing.T) {
	root := t.TempDir()
	settingsPath := filepath.Join(root, "client.json")
	profile := ProgressionPath(settingsPath)
	settings := DefaultClientSettings()
	settings.Language = "en"
	settings.EffectsVolume = 31
	if err := settings.Bindings.Set(BindAttack, 0, "Mouse4"); err != nil {
		t.Fatal(err)
	}
	if err := SaveClientSettings(settingsPath, settings); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCompletion(profile, Completion{Class: p.Guardian, RunID: 11}); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCompletion(profile, Completion{Class: p.Cleric, RunID: 22}); err != nil {
		t.Fatal(err)
	}
	mod := UpgradeJournalEntry{Version: 1, Key: UpgradeJournalKey{p.Guardian, p.BasicAttack, "Epic"}, RunID: 11, Source: "fountain"}
	if err := (UpgradeJournal{}).Save(profile, mod); err != nil {
		t.Fatal(err)
	}
	skill := SkillJournalEntry{Version: 1, Key: SkillJournalKey{p.Ranger, p.Rain}, ObservedRarity: "Epic", RunID: 33}
	if err := (SkillJournal{}).Save(profile, skill); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, ".client-123.tmp"), filepath.Join(profile, ".completion-123"), filepath.Join(profile, ".completion-456"), filepath.Join(journalDirectory(profile), ".upgrade-123"), filepath.Join(skillJournalDirectory(profile), ".skill-123")} {
		if err := os.WriteFile(path, []byte(`{"half_written":`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LoadClientSettings(settingsPath)
	if err != nil || !reflect.DeepEqual(got, settings) {
		t.Fatal(got, err)
	}
	progress, err := LoadProgression(profile)
	if err != nil || !progress.Completed(p.Guardian) || !progress.Completed(p.Cleric) || progress.TrainingUnlocked(0) {
		t.Fatal(progress, err)
	}
	mods, err := LoadUpgradeJournal(profile)
	if err != nil || len(mods) != 1 || !reflect.DeepEqual(mods[mod.Key], mod) {
		t.Fatal(mods, err)
	}
	skills, err := LoadSkillJournal(profile)
	if err != nil || len(skills) != 1 || !reflect.DeepEqual(skills[skill.Key], skill) {
		t.Fatal(skills, err)
	}
}

func TestHistoryNeverReplacesNonregularDestination(t *testing.T) {
	profile := t.TempDir()
	rec := RunRecord{RunID: 1, Hero: p.HeroStats{Class: p.Ranger}, Seconds: 100}
	path := filepath.Join(profile, "runs", historyRecordName(rec.RunID))
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(path, "retain")
	if err := os.WriteFile(marker, []byte("existing data"), 0600); err != nil {
		t.Fatal(err)
	}
	h := History{}
	if err := h.Save(profile, rec); err == nil || len(h) != 0 {
		t.Fatal("nonregular existing destination replaced", h, err)
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "existing data" {
		t.Fatal(got, err)
	}
	if err := h.Save("", rec); err == nil {
		t.Fatal("empty profile accepted")
	}
	if err := (History(nil)).Save(profile, rec); err == nil {
		t.Fatal("nil history accepted")
	}
}
