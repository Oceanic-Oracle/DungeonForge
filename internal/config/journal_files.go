package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	p "dungeonforge/internal/protocol"
)

func highJournalRarity(rarity string) bool { return rarity == "Epic" || rarity == "Legendary" }

// Both collections consume only the accepted local hero of a started maze;
// neither a lobby preview nor a training/foreign snapshot is evidence.
func journalHero(run p.Welcome, s p.Snapshot) (p.PlayerState, bool) {
	if !mainMaze(run) || run.RunID != s.RunID || s.Training.Epoch != 0 || s.WaitingHost != 0 {
		return p.PlayerState{}, false
	}
	for _, h := range s.Players {
		if h.ID == run.PlayerID && h.Class == run.Class {
			return h, true
		}
	}
	return p.PlayerState{}, false
}

func readJournalJSON(path string, value any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid journal marker %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func loadJournalMarkers(profile, dir string, read func(string) error) error {
	if profile == "" {
		return errors.New("missing profile directory")
	}
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var problem error
	for _, f := range files {
		if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		problem = errors.Join(problem, read(filepath.Join(dir, f.Name())))
	}
	return problem
}

var journalWriteMu sync.Mutex

// Both independent marker namespaces use the same atomic, durable write.
// A different marker can never overwrite this one (including two clients).
func writeJournalMarker(path, prefix string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, prefix)
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	if d, openErr := os.Open(dir); openErr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
