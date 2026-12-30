package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	p "dungeonforge/internal/protocol"
)

// Progression belongs to the local player profile, not a particular server
// or a renderer setting. It stays comparable and has no implicit developer
// privilege. The editable admin switch is intentionally a local convenience.
type Progression struct {
	Guardian bool
	Ranger   bool
	Cleric   bool
}

var progressionClasses = [...]p.ClassID{p.Guardian, p.Ranger, p.Cleric}

func (v Progression) Completed(class p.ClassID) bool {
	switch class {
	case p.Guardian:
		return v.Guardian
	case p.Ranger:
		return v.Ranger
	case p.Cleric:
		return v.Cleric
	}
	return false
}
func (v *Progression) mark(class p.ClassID) {
	switch class {
	case p.Guardian:
		v.Guardian = true
	case p.Ranger:
		v.Ranger = true
	case p.Cleric:
		v.Cleric = true
	}
}
func (v Progression) Count() int {
	n := 0
	for _, class := range progressionClasses {
		if v.Completed(class) {
			n++
		}
	}
	return n
}
func (v Progression) TrainingUnlocked(admin int) bool {
	return admin == 1 || v.Count() == len(progressionClasses)
}

// Separate per-class markers in the same profile directory make simultaneous
// local game instances safe: clearing Ranger cannot overwrite Guardian's
// completion. Different settings filenames beside client.json share progress.
func ProgressionPath(settingsPath string) string {
	return filepath.Join(filepath.Dir(settingsPath), "progression")
}

type Completion struct {
	Class p.ClassID
	RunID uint64
}

type completionFile struct {
	Version int       `json:"version"`
	Class   p.ClassID `json:"class"`
	RunID   uint64    `json:"run_id"`
}

func validCompletion(c Completion) bool {
	if c.RunID == 0 {
		return false
	}
	_, err := p.ParseClass(string(c.Class))
	return err == nil
}
func mainMaze(run p.Welcome) bool {
	return run.Mode == "maze" && run.Seed != 0 && run.Seed != p.TrainingSeed && run.RunID != 0 && run.PlayerID != 0 && validCompletion(Completion{Class: run.Class, RunID: run.RunID})
}

// The network client already filters envelope RunID. Check it again here
// along with the actual class accepted by the server, not a menu selection.
// Only a recipient-specific completion stamped by the authoritative main
// maze victory path is accepted; a generic victory notification is not one.
func CompletionFromEvent(run p.Welcome, event p.Event) (Completion, bool) {
	c := Completion{Class: event.CompletedClass, RunID: event.RunID}
	ok := mainMaze(run) && event.Kind == p.EventClassCompleted && event.PlayerID == run.PlayerID && event.TargetID == run.PlayerID && event.Tick > 0 && c.RunID == run.RunID && c.Class == run.Class && validCompletion(c)
	if !ok {
		return Completion{}, false
	}
	return c, true
}

// Reliable initial snapshots also carry the personal completion after a
// disconnect during the victory notification. A join to a finished lobby
// without the original participant's stamp cannot unlock anything.
func CompletionFromSnapshot(run p.Welcome, snapshot p.Snapshot) (Completion, bool) {
	c := Completion{Class: snapshot.CompletedClass, RunID: snapshot.RunID}
	if !mainMaze(run) || !snapshot.Victory || snapshot.Defeat || snapshot.Training.Epoch != 0 || snapshot.RunID != run.RunID || c.Class != run.Class || !validCompletion(c) {
		return Completion{}, false
	}
	for _, hero := range snapshot.Players {
		if hero.ID == run.PlayerID && hero.Class == run.Class {
			return c, true
		}
	}
	return Completion{}, false
}

func completionPath(dir string, class p.ClassID) string {
	return filepath.Join(dir, string(class)+".json")
}
func readCompletion(dir string, class p.ClassID) (bool, error) {
	path := completionPath(dir, class)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var f completionFile
	if err = json.Unmarshal(data, &f); err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	if f.Version != 1 || f.Class != class || f.RunID == 0 {
		return false, fmt.Errorf("invalid class completion in %s", path)
	}
	return true, nil
}

// A malformed marker never counts towards the unlock. Keep the other valid
// classes and report the damaged/inaccessible marker rather than discarding
// independently completed runs.
func LoadProgression(dir string) (Progression, error) {
	var v Progression
	var combined error
	if dir == "" {
		return v, errors.New("missing progression directory")
	}
	for _, class := range progressionClasses {
		completed, err := readCompletion(dir, class)
		if completed {
			v.mark(class)
		}
		combined = errors.Join(combined, err)
	}
	return v, combined
}

// Persist an accepted completion atomically. Distinct filenames remove the
// need for a cross-process read/modify/write lock or background goroutine.
// Repeated events/snapshots and reconnects are idempotent.
var completionMu sync.Mutex

func RecordCompletion(dir string, c Completion) (Progression, error) {
	// Keep concurrent marker readers out of another writer's rename window on Windows.
	completionMu.Lock()
	defer completionMu.Unlock()
	if dir == "" || !validCompletion(c) {
		return Progression{}, errors.New("invalid class completion")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		v, readErr := LoadProgression(dir)
		return v, errors.Join(err, readErr)
	}
	exists, _ := readCompletion(dir, c.Class)
	if !exists {
		if err := writeCompletion(dir, c); err != nil {
			// On filesystems denying replace of an existing filename, a simultaneous
			// successful writer for the same class is already sufficient.
			if completed, _ := readCompletion(dir, c.Class); !completed {
				v, readErr := LoadProgression(dir)
				return v, errors.Join(err, readErr)
			}
		}
	}
	return LoadProgression(dir)
}

func writeCompletion(dir string, c Completion) error {
	data, err := json.MarshalIndent(completionFile{Version: 1, Class: c.Class, RunID: c.RunID}, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".completion-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, completionPath(dir, c.Class)); err != nil {
		return err
	}
	// Directory fsync is best effort on platforms (notably Windows) where a
	// directory handle cannot be synced. The marker itself is already synced
	// and the same-directory rename was atomic.
	if d, openErr := os.Open(dir); openErr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
