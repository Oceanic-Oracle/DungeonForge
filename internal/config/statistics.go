package config

import (
	"dungeonforge/internal/protocol"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// One immutable file per campaign prevents duplicate snapshots, reconnects
// or a second local client from incrementing the same run twice.
type RunRecord struct {
	RunID                          uint64
	Finished                       int64
	Seed                           int64
	Won                            bool
	Hero                           protocol.HeroStats
	Seconds, Rooms, Morgrave, Lich int
	Layout                         *RunMapSignature `json:"layout,omitempty"`
	Build                          *RunBuild        `json:"build,omitempty"`
}

func RunRecordFromSnapshot(run protocol.Welcome, s protocol.Snapshot) (RunRecord, bool) {
	if !mainMaze(run) || run.RunID != s.RunID || s.Training.Epoch != 0 || s.Victory == s.Defeat || s.Stats == nil {
		return RunRecord{}, false
	}
	for _, h := range s.Stats.Heroes {
		if h.ID == run.PlayerID && h.Class == run.Class {
			return RunRecord{Finished: time.Now().Unix(), RunID: s.RunID, Seed: run.Seed, Won: s.Victory, Hero: h, Seconds: s.Stats.Seconds, Rooms: s.Stats.Rooms, Morgrave: s.Stats.Morgrave, Lich: s.Stats.Lich, Layout: runMapSignature(run), Build: runBuildFromSnapshot(run, s)}, true
		}
	}
	return RunRecord{}, false
}

type Career struct {
	Runs, Wins, Seconds, Best, Rooms, Morgrave, Lich int
	Hero                                             protocol.HeroStats
}
type History map[uint64]RunRecord

func (h History) Summary(class protocol.ClassID) Career {
	var c Career
	// History is a map and the overview recomputes it every frame. Summing
	// the stored float32 statistics directly would round at each addition,
	// making the displayed tenths depend on a changing map iteration order.
	// Accumulate the five lifetime totals at higher precision and convert
	// only once to the existing HeroStats representation.
	var damage, taken, healing, blocked, bossDamage float64
	for _, r := range h {
		if class != "" && r.Hero.Class != class {
			continue
		}
		c.Runs++
		if r.Won {
			c.Wins++
			if c.Best == 0 || r.Seconds < c.Best {
				c.Best = r.Seconds
			}
		}
		c.Seconds += r.Seconds
		c.Rooms += r.Rooms
		c.Morgrave += r.Morgrave
		c.Lich += r.Lich
		damage += float64(r.Hero.Damage)
		taken += float64(r.Hero.Taken)
		healing += float64(r.Hero.Healing)
		blocked += float64(r.Hero.Blocked)
		c.Hero.Kills += r.Hero.Kills
		c.Hero.Relics += r.Hero.Relics
		c.Hero.Deaths += r.Hero.Deaths
		c.Hero.Mimics += r.Hero.Mimics
		bossDamage += float64(r.Hero.BossDamage)
	}
	c.Hero.Damage = float32(damage)
	c.Hero.Taken = float32(taken)
	c.Hero.Healing = float32(healing)
	c.Hero.Blocked = float32(blocked)
	c.Hero.BossDamage = float32(bossDamage)
	return c
}

func historyRecordName(id uint64) string { return fmt.Sprintf("%016x.json", id) }

var errInvalidHistoryRecord = errors.New("invalid history record")

func validHistoryRecord(r RunRecord) bool {
	return r.Seconds >= 0 && validCompletion(Completion{Class: r.Hero.Class, RunID: r.RunID})
}

func readHistoryRecord(path string) (RunRecord, error) {
	var r RunRecord
	info, err := os.Lstat(path)
	if err != nil {
		return r, err
	}
	if !info.Mode().IsRegular() {
		return r, fmt.Errorf("history path is not a regular file: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(raw, &r) != nil || !validHistoryRecord(r) || filepath.Base(path) != historyRecordName(r.RunID) {
		return RunRecord{}, fmt.Errorf("%w: %s", errInvalidHistoryRecord, path)
	}
	return r, nil
}

func LoadHistory(profile string) (History, error) {
	h := History{}
	if profile == "" {
		return h, errors.New("missing profile directory")
	}
	dir := filepath.Join(profile, "runs")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	var problem error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		r, err := readHistoryRecord(filepath.Join(dir, entry.Name()))
		if err != nil {
			problem = errors.Join(problem, err)
			continue
		}
		h[r.RunID] = r
	}
	return h, problem
}

var historyWriteMu sync.Mutex

func (h History) Save(profile string, r RunRecord) error {
	if profile == "" || h == nil || !validHistoryRecord(r) {
		return errors.New("invalid run record or profile")
	}
	historyWriteMu.Lock()
	defer historyWriteMu.Unlock()
	if _, ok := h[r.RunID]; ok {
		return nil
	}
	dir := filepath.Join(profile, "runs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Other local processes can have a stale in-memory history. Serialize the
	// read/atomic-write pair with an OS lock that even a killed process releases.
	// The lock file is deliberately retained; deleting it could split waiters
	// across different file objects. It contains no records and LoadHistory ignores it.
	lock, err := os.OpenFile(filepath.Join(dir, ".history.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := lockHistoryFile(lock); err != nil {
		return err
	}
	defer unlockHistoryFile(lock)
	name := filepath.Join(dir, historyRecordName(r.RunID))
	prior, err := readHistoryRecord(name)
	if err == nil {
		h[r.RunID] = prior
		return nil
	}
	// A malformed record can be repaired only from the actual accepted finish;
	// never replace a record that could not be read for another reason.
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errInvalidHistoryRecord) {
		return err
	}
	if err := writeJournalMarker(name, ".run-*", r); err != nil {
		return err
	}
	h[r.RunID] = r
	return nil
}
