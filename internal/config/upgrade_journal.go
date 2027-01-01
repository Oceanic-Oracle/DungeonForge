package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	p "dungeonforge/internal/protocol"
)

// A skill modifier, NOT the base skill of the same rarity. Basic attack and
// dash are also class-specific; getting Ranger's Epic dash says nothing about
// Guardian's Epic dash. No unrevealed catalogue is stored or returned.
type UpgradeJournalKey struct {
	Class   p.ClassID `json:"class"`
	Ability p.SkillID `json:"ability"`
	Rarity  string    `json:"rarity"`
}

type UpgradeJournalEntry struct {
	Version int               `json:"version"`
	Key     UpgradeJournalKey `json:"upgrade"`
	RunID   uint64            `json:"run_id"`
	Source  string            `json:"source"`
}

type UpgradeJournal map[UpgradeJournalKey]UpgradeJournalEntry

func validJournalKey(k UpgradeJournalKey) bool {
	c, ok := Classes[k.Class]
	if !ok || !highJournalRarity(k.Rarity) {
		return false
	}
	if k.Ability == p.BasicAttack || k.Ability == p.Dash {
		return true
	}
	_, ok = c.Abilities[k.Ability]
	return ok
}

func validJournalEntry(e UpgradeJournalEntry) bool {
	return e.Version == 1 && e.RunID != 0 && validJournalKey(e.Key) &&
		(e.Source == "fountain" || e.Source == "deal" && e.Key.Rarity == "Epic")
}

// The journal records *obtained*, never *tested*. Offer equality, button
// presses, casts of a base skill and old completed-run statistics cannot prove
// a particular upgrade was picked. Only the local, server-confirmed history
// (or accepted curse deal) paired with an owned upgrade can do so. The history
// remains authoritative even if a skill has since been replaced on the bar.
func JournalEntriesFromSnapshot(run p.Welcome, s p.Snapshot) []UpgradeJournalEntry {
	h, ok := journalHero(run, s)
	if !ok {
		return nil
	}
	var entries []UpgradeJournalEntry
	seen := map[UpgradeJournalKey]bool{}
	appendOwned := func(u p.Upgrade, source string) {
		e := UpgradeJournalEntry{Version: 1, Key: UpgradeJournalKey{Class: h.Class, Ability: u.Ability, Rarity: u.Rarity}, RunID: run.RunID, Source: source}
		if !validJournalEntry(e) || !h.Upgrades[u] || seen[e.Key] {
			return
		}
		seen[e.Key] = true
		entries = append(entries, e)
	}
	for _, reward := range h.RewardHistory {
		if reward.Stat == "" && reward.Skill == "" {
			appendOwned(reward.Upgrade, "fountain")
		}
	}
	if h.Deal.Accepted && !h.Deal.Declined && !h.Deal.Chains && h.Deal.Token == 0 {
		appendOwned(h.Deal.Upgrade, "deal")
	}
	return entries
}

func journalName(k UpgradeJournalKey) string {
	return fmt.Sprintf("%s-%s-%s.json", k.Class, k.Ability, strings.ToLower(k.Rarity))
}
func journalDirectory(profile string) string { return filepath.Join(profile, "upgrade-journal") }

func readJournalEntry(path string) (UpgradeJournalEntry, error) {
	var e UpgradeJournalEntry
	if err := readJournalJSON(path, &e); err != nil {
		return e, err
	}
	if !validJournalEntry(e) || filepath.Base(path) != journalName(e.Key) {
		return e, fmt.Errorf("invalid upgrade journal entry %s", path)
	}
	return e, nil
}

// Loading an old profile never guesses upgrades from completed-run casts or
// modifies the old run history. The directory is created only on first save.
func LoadUpgradeJournal(profile string) (UpgradeJournal, error) {
	j := UpgradeJournal{}
	err := loadJournalMarkers(profile, journalDirectory(profile), func(path string) error {
		e, err := readJournalEntry(path)
		if err == nil {
			j[e.Key] = e
		}
		return err
	})
	return j, err
}

// One atomic marker per (class, ability, rarity) means repeated snapshots,
// reconnects and simultaneous clients cannot increment a counter twice or
// overwrite a different upgrade. A same-key race still produces exactly one
// valid, observed example; we do not claim a globally ordered first time.
func (j UpgradeJournal) Save(profile string, e UpgradeJournalEntry) error {
	journalWriteMu.Lock()
	defer journalWriteMu.Unlock()
	if profile == "" || j == nil || !validJournalEntry(e) {
		return errors.New("invalid upgrade journal entry")
	}
	if _, ok := j[e.Key]; ok {
		return nil
	}
	dir := journalDirectory(profile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, journalName(e.Key))
	if prior, err := readJournalEntry(path); err == nil {
		j[prior.Key] = prior
		return nil
	}
	if err := writeJournalMarker(path, ".upgrade-*", e); err != nil {
		// Another local process can win a race on Windows where replacing
		// an existing file sometimes fails. Accept its valid marker.
		if prior, readErr := readJournalEntry(path); readErr == nil {
			j[prior.Key] = prior
			return nil
		}
		return err
	}
	j[e.Key] = e
	return nil
}
