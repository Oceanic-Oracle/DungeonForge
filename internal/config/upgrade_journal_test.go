package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	p "dungeonforge/internal/protocol"
)

func journalSnapshotFixture() (p.Welcome, p.Snapshot, p.Upgrade, p.Upgrade) {
	run := p.Welcome{Mode: "maze", Seed: 15, RunID: 500, Class: p.Ranger, PlayerID: 2}
	epic := p.Upgrade{Ability: p.Dash, Rarity: "Epic"}
	legend := p.Upgrade{Ability: p.PowerShot, Rarity: "Legendary"}
	s := p.Snapshot{RunID: run.RunID, Tick: 45, Players: []p.PlayerState{
		{ID: 1, Class: p.Guardian, Upgrades: p.Upgrades{{Ability: p.Dash, Rarity: "Legendary"}: true}, RewardHistory: []p.Reward{{Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Legendary"}}}},
		{ID: 2, Class: p.Ranger, Upgrades: p.Upgrades{epic: true, legend: true}, RewardHistory: []p.Reward{{Upgrade: legend}}, Deal: p.Deal{Upgrade: epic, Accepted: true}},
	}}
	return run, s, epic, legend
}

func TestJournalOnlyConfirmedLocalModifiers(t *testing.T) {
	run, s, epic, legend := journalSnapshotFixture()
	got := JournalEntriesFromSnapshot(run, s)
	want := []UpgradeJournalEntry{
		{Version: 1, Key: UpgradeJournalKey{p.Ranger, legend.Ability, legend.Rarity}, RunID: run.RunID, Source: "fountain"},
		{Version: 1, Key: UpgradeJournalKey{p.Ranger, epic.Ability, epic.Rarity}, RunID: run.RunID, Source: "deal"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Replaced active skill remains obtained even with no equipped binding.
	if len(s.Players[1].Skills) != 0 || s.Victory || s.Defeat {
		t.Fatal("bad unfinished/replaced fixture")
	}
	// Repeat/reconnect snapshots have the same valid keys, not increments.
	if more := JournalEntriesFromSnapshot(run, s); !reflect.DeepEqual(got, more) {
		t.Fatal(more)
	}
	// Unchosen offer, ordinary/rare, skill rarity, mismatched class/unknown
	// ability and history without ownership must never create a new marker.
	h := &s.Players[1]
	h.RewardHistory = append(h.RewardHistory, h.RewardHistory[0], p.Reward{Skill: p.Hunters}, p.Reward{Upgrade: p.Upgrade{Ability: p.Snare, Rarity: "Epic"}}, p.Reward{Upgrade: p.Upgrade{Ability: p.Cleave, Rarity: "Epic"}}, p.Reward{Upgrade: p.Upgrade{Ability: p.BasicAttack, Rarity: "Rare"}})
	h.Upgrades[p.Upgrade{Ability: p.Cleave, Rarity: "Epic"}] = true
	h.Upgrades[p.Upgrade{Ability: p.BasicAttack, Rarity: "Rare"}] = true
	h.Offer = p.Offer{Token: 44, Choices: [3]p.Reward{{Upgrade: p.Upgrade{Ability: p.BasicAttack, Rarity: "Epic"}}}}
	if more := JournalEntriesFromSnapshot(run, s); !reflect.DeepEqual(got, more) {
		t.Fatalf("unconfirmed/foreign marker %+v", more)
	}
	h.Deal = p.Deal{Upgrade: epic, Declined: true}
	if more := JournalEntriesFromSnapshot(run, s); len(more) != 1 || more[0] != want[0] {
		t.Fatalf("declined deal saved %+v", more)
	}
	h.Deal = p.Deal{Upgrade: epic, Token: 40, Accepted: true}
	if more := JournalEntriesFromSnapshot(run, s); len(more) != 1 {
		t.Fatalf("unresolved deal saved %+v", more)
	}
}

func TestJournalFiltersModeAndIdentity(t *testing.T) {
	run, s, _, _ := journalSnapshotFixture()
	for _, tc := range []struct {
		name string
		edit func(*p.Welcome, *p.Snapshot)
	}{
		{"training mode", func(r *p.Welcome, s *p.Snapshot) { r.Mode = "training" }},
		{"training seed", func(r *p.Welcome, s *p.Snapshot) { r.Seed = p.TrainingSeed }},
		{"training epoch", func(r *p.Welcome, s *p.Snapshot) { s.Training.Epoch = 1 }},
		{"generated", func(r *p.Welcome, s *p.Snapshot) { r.Mode = "generated" }},
		{"stale run", func(r *p.Welcome, s *p.Snapshot) { s.RunID++ }},
		{"foreign hero", func(r *p.Welcome, s *p.Snapshot) { r.PlayerID = 3 }},
		{"wrong class", func(r *p.Welcome, s *p.Snapshot) { r.Class = p.Cleric }},
		{"lobby", func(r *p.Welcome, s *p.Snapshot) { s.WaitingHost = 1 }},
		{"no accepted identity", func(r *p.Welcome, s *p.Snapshot) { r.PlayerID = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, n := run, s
			tc.edit(&r, &n)
			if got := JournalEntriesFromSnapshot(r, n); len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestJournalLegacyProfilesAndIdempotence(t *testing.T) {
	profile := ProgressionPath(filepath.Join(t.TempDir(), "client.json"))
	run, s, _, _ := journalSnapshotFixture()
	// Old completed statistics may show casts of a skill, never its upgrade.
	old := RunRecord{RunID: 900, Seed: 15, Finished: 123, Hero: p.HeroStats{Class: p.Ranger, Skills: map[p.SkillID]p.SkillStats{p.PowerShot: {Casts: 47}}}}
	if err := (History{}).Save(profile, old); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(profile, "runs", "0000000000000384.json")
	before, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	j, err := LoadUpgradeJournal(profile)
	if err != nil || len(j) != 0 {
		t.Fatal("guessed old upgrades", j, err)
	}
	if _, err = os.Stat(journalDirectory(profile)); !os.IsNotExist(err) {
		t.Fatal("load created journal", err)
	}
	for _, e := range JournalEntriesFromSnapshot(run, s) {
		for range 3 {
			if err = j.Save(profile, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	j2, err := LoadUpgradeJournal(profile)
	if err != nil || len(j2) != 2 || !reflect.DeepEqual(j, j2) {
		t.Fatal(j2, err)
	}
	// The same ability for another class has its own record. Reconnecting to
	// the original run or meeting the same upgrade in a new run adds no count.
	other := UpgradeJournalEntry{Version: 1, Key: UpgradeJournalKey{p.Guardian, p.Dash, "Epic"}, RunID: 501, Source: "fountain"}
	if err = j.Save(profile, other); err != nil {
		t.Fatal(err)
	}
	entry := JournalEntriesFromSnapshot(run, s)[0]
	entry.RunID++
	if err = j2.Save(profile, entry); err != nil {
		t.Fatal(err)
	}
	j, err = LoadUpgradeJournal(profile)
	if err != nil || len(j) != 3 {
		t.Fatal(j, err)
	}
	if j[entry.Key].RunID != run.RunID {
		t.Fatal("repeat modified record", j[entry.Key])
	}
	after, err := os.ReadFile(oldPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("old runs modified", err)
	}
	separate, err := LoadUpgradeJournal(t.TempDir())
	if err != nil || len(separate) != 0 {
		t.Fatal("other profile", separate, err)
	}
}

func TestJournalConcurrentWritersAndCorruptMarker(t *testing.T) {
	profile := t.TempDir()
	entries := []UpgradeJournalEntry{
		{Version: 1, Key: UpgradeJournalKey{p.Guardian, p.BasicAttack, "Epic"}, RunID: 1, Source: "fountain"},
		{Version: 1, Key: UpgradeJournalKey{p.Cleric, p.Dash, "Legendary"}, RunID: 2, Source: "fountain"},
		{Version: 1, Key: UpgradeJournalKey{p.Ranger, p.Dash, "Epic"}, RunID: 3, Source: "deal"},
	}
	var wg sync.WaitGroup
	errors := make(chan error, len(entries)*3)
	for _, e := range entries {
		for range 3 {
			wg.Add(1)
			go func() { defer wg.Done(); errors <- (UpgradeJournal{}).Save(profile, e) }()
		}
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	j, err := LoadUpgradeJournal(profile)
	if err != nil || len(j) != len(entries) {
		t.Fatal(j, err)
	}
	invalid := entries[0]
	invalid.Key.Ability = p.SkillID("../../not-a-skill")
	if err = j.Save(profile, invalid); err == nil {
		t.Fatal("invalid path-key")
	}
	path := filepath.Join(journalDirectory(profile), journalName(entries[0].Key))
	if err = os.WriteFile(path, []byte("{bad"), 0600); err != nil {
		t.Fatal(err)
	}
	j, err = LoadUpgradeJournal(profile)
	if err == nil || len(j) != 2 {
		t.Fatal("valid markers lost / corrupted marker accepted", j, err)
	}
	// Only a new actual confirmed marker can repair the corrupted slot.
	if err = j.Save(profile, entries[0]); err != nil {
		t.Fatal(err)
	}
	j, err = LoadUpgradeJournal(profile)
	if err != nil || len(j) != 3 {
		t.Fatal(j, err)
	}
}

// The process-local lock is not the reason independent desktop clients are
// safe. Spawn two actual test-binary processes sharing the same profile: they
// race on one identical key and each writes its distinct modifier as well.
func TestJournalTwoProcesses(t *testing.T) {
	if dir := os.Getenv("DUNGEONFORGE_JOURNAL_PROCESS_DIR"); dir != "" {
		var entries []UpgradeJournalEntry
		if err := json.Unmarshal([]byte(os.Getenv("DUNGEONFORGE_JOURNAL_PROCESS_ENTRIES")), &entries); err != nil {
			t.Fatal(err)
		}
		j := UpgradeJournal{}
		for _, e := range entries {
			if err := j.Save(dir, e); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	shared := UpgradeJournalEntry{Version: 1, Key: UpgradeJournalKey{p.Guardian, p.Dash, "Epic"}, RunID: 801, Source: "fountain"}
	sets := [][]UpgradeJournalEntry{
		{shared, {Version: 1, Key: UpgradeJournalKey{p.Guardian, p.BasicAttack, "Epic"}, RunID: 802, Source: "fountain"}},
		{shared, {Version: 1, Key: UpgradeJournalKey{p.Cleric, p.VotiveThread, "Legendary"}, RunID: 803, Source: "fountain"}},
	}
	var wg sync.WaitGroup
	results := make(chan error, len(sets))
	for _, entries := range sets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, err := json.Marshal(entries)
			if err != nil {
				results <- err
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestJournalTwoProcesses$", "-test.count=1")
			cmd.Env = append(os.Environ(), "DUNGEONFORGE_JOURNAL_PROCESS_DIR="+dir, "DUNGEONFORGE_JOURNAL_PROCESS_ENTRIES="+string(data))
			if out, err := cmd.CombinedOutput(); err != nil {
				results <- fmt.Errorf("child journal writer: %w\n%s", err, out)
				return
			}
			results <- nil
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	j, err := LoadUpgradeJournal(dir)
	if err != nil || len(j) != 3 {
		t.Fatal(j, err)
	}
}
