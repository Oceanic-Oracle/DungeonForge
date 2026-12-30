package config

import (
	"dungeonforge/internal/protocol"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
}

func RunRecordFromSnapshot(run protocol.Welcome, s protocol.Snapshot) (RunRecord, bool) {
	if !mainMaze(run) || run.RunID != s.RunID || s.Training.Epoch != 0 || s.Victory == s.Defeat || s.Stats == nil {
		return RunRecord{}, false
	}
	for _, h := range s.Stats.Heroes {
		if h.ID == run.PlayerID && h.Class == run.Class {
			return RunRecord{Finished: time.Now().Unix(), RunID: s.RunID, Seed: run.Seed, Won: s.Victory, Hero: h, Seconds: s.Stats.Seconds, Rooms: s.Stats.Rooms, Morgrave: s.Stats.Morgrave, Lich: s.Stats.Lich}, true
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
		c.Hero.Damage += r.Hero.Damage
		c.Hero.Taken += r.Hero.Taken
		c.Hero.Healing += r.Hero.Healing
		c.Hero.Blocked += r.Hero.Blocked
		c.Hero.Kills += r.Hero.Kills
		c.Hero.Relics += r.Hero.Relics
		c.Hero.Deaths += r.Hero.Deaths
		c.Hero.Mimics += r.Hero.Mimics
		c.Hero.BossDamage += r.Hero.BossDamage
	}
	return c
}

func LoadHistory(profile string) (History, error) {
	h := History{}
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
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var r RunRecord
		if err != nil || json.Unmarshal(raw, &r) != nil || r.RunID == 0 || r.Seconds < 0 || !validCompletion(Completion{Class: r.Hero.Class, RunID: r.RunID}) {
			problem = fmt.Errorf("invalid history entry %s", entry.Name())
			continue
		}
		h[r.RunID] = r
	}
	return h, problem
}

func (h History) Save(profile string, r RunRecord) error {
	if _, ok := h[r.RunID]; ok {
		return nil
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	dir := filepath.Join(profile, "runs")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".run-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("%016x.json", r.RunID))
	if err = os.Rename(f.Name(), name); err != nil {
		return err
	}
	h[r.RunID] = r
	return nil
}
