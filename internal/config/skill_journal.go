package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	p "dungeonforge/internal/protocol"
)

// An acquired base skill is a different collection item from a modifier of
// that skill. The unique key excludes rarity; a later rebalance must not
// turn an already observed base skill into a second artificial discovery.
type SkillJournalKey struct {
	Class p.ClassID `json:"class"`
	Skill p.SkillID `json:"id"`
}
type SkillJournalEntry struct {
	Version        int             `json:"version"`
	Key            SkillJournalKey `json:"skill"`
	ObservedRarity string          `json:"observed_rarity"`
	RunID          uint64          `json:"run_id"`
}
type SkillJournal map[SkillJournalKey]SkillJournalEntry

func validSkillJournalEntry(e SkillJournalEntry) bool {
	c, ok := Classes[e.Key.Class]
	if !ok || e.Version != 1 || e.RunID == 0 || !highJournalRarity(e.ObservedRarity) {
		return false
	}
	_, ok = c.Abilities[e.Key.Skill]
	return ok
}

// A server-appended RewardHistory.Skill proves a newly assigned base skill,
// even after that slot is replaced. Unlike modifiers, the raw reward has
// an ID but no rarity field; the rarity is what this client's definition
// said when it observed the confirmed selection, not a server build claim.
func SkillJournalEntriesFromSnapshot(run p.Welcome, s p.Snapshot) []SkillJournalEntry {
	h, ok := journalHero(run, s)
	if !ok {
		return nil
	}
	var entries []SkillJournalEntry
	seen := map[SkillJournalKey]bool{}
	for _, r := range h.RewardHistory {
		if r.Skill == "" || r.Stat != "" || r.Upgrade != (p.Upgrade{}) {
			continue
		}
		a, ok := Classes[h.Class].Abilities[r.Skill]
		e := SkillJournalEntry{Version: 1, Key: SkillJournalKey{Class: h.Class, Skill: r.Skill}, ObservedRarity: a.Rarity, RunID: run.RunID}
		if !ok || !validSkillJournalEntry(e) || seen[e.Key] {
			continue
		}
		seen[e.Key] = true
		entries = append(entries, e)
	}
	// Never infer from equipped slots, casts, skill offers, accepted
	// modifier history or old completed-statistics files. The opening draft
	// is deliberately not in RewardHistory, and consists of common skills.
	return entries
}

func skillJournalName(k SkillJournalKey) string   { return fmt.Sprintf("%s-%s.json", k.Class, k.Skill) }
func skillJournalDirectory(profile string) string { return filepath.Join(profile, "skill-journal") }

func readSkillJournalEntry(path string) (SkillJournalEntry, error) {
	var e SkillJournalEntry
	if err := readJournalJSON(path, &e); err != nil {
		return e, err
	}
	if !validSkillJournalEntry(e) || filepath.Base(path) != skillJournalName(e.Key) {
		return e, fmt.Errorf("invalid skill journal entry %s", path)
	}
	return e, nil
}

func LoadSkillJournal(profile string) (SkillJournal, error) {
	j := SkillJournal{}
	err := loadJournalMarkers(profile, skillJournalDirectory(profile), func(path string) error {
		e, err := readSkillJournalEntry(path)
		if err == nil {
			j[e.Key] = e
		}
		return err
	})
	return j, err
}

func (j SkillJournal) Save(profile string, e SkillJournalEntry) error {
	journalWriteMu.Lock()
	defer journalWriteMu.Unlock()
	if profile == "" || j == nil || !validSkillJournalEntry(e) {
		return errors.New("invalid skill journal entry")
	}
	if _, ok := j[e.Key]; ok {
		return nil
	}
	dir := skillJournalDirectory(profile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, skillJournalName(e.Key))
	if prior, err := readSkillJournalEntry(path); err == nil {
		j[prior.Key] = prior
		return nil
	}
	if err := writeJournalMarker(path, ".skill-*", e); err != nil {
		if prior, readErr := readSkillJournalEntry(path); readErr == nil {
			j[prior.Key] = prior
			return nil
		}
		return err
	}
	j[e.Key] = e
	return nil
}
