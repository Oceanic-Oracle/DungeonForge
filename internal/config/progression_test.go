package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestProgressionLocalAtomicMarkers(t *testing.T) {
	dir := ProgressionPath(filepath.Join(t.TempDir(), "client.json"))
	v, err := LoadProgression(dir)
	if err != nil || v.Count() != 0 || v.TrainingUnlocked(0) || !v.TrainingUnlocked(1) || v.TrainingUnlocked(2) || v.TrainingUnlocked(-1) {
		t.Fatal(v, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("loading created profile", err)
	}

	// Simulate multiple clients/processes clearing distinct classes, including
	// duplicate event/snapshot delivery for the same class. Atomic independent
	// marker writes cannot corrupt or overwrite another class.
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := RecordCompletion(dir, Completion{Class: progressionClasses[i%3], RunID: uint64(i + 1)})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	v, err = LoadProgression(dir)
	if err != nil || v.Count() != 3 || !v.TrainingUnlocked(0) {
		t.Fatal(v, err)
	}
	for _, class := range progressionClasses {
		if !v.Completed(class) {
			t.Fatal(class)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatal("not three durable class markers", entries, err)
	}
	// Restart/loading is independent of settings filename.
	newDir := ProgressionPath(filepath.Join(filepath.Dir(dir), "client-admin.json"))
	if newDir != dir {
		t.Fatal(newDir, dir)
	}
	again, err := LoadProgression(newDir)
	if err != nil || again != v {
		t.Fatal("restart lost completion", again, v, err)
	}

	// A corrupt class file must not unlock by existence alone, and repair
	// from a subsequent genuine run must leave the other two untouched.
	if err = os.WriteFile(completionPath(dir, p.Ranger), []byte("{incomplete"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad, err := LoadProgression(dir)
	if err == nil || bad.Count() != 2 || bad.Completed(p.Ranger) || bad.TrainingUnlocked(0) {
		t.Fatal("corrupt marker accepted", bad, err)
	}
	repaired, err := RecordCompletion(dir, Completion{Class: p.Ranger, RunID: 99})
	if err != nil || repaired.Count() != 3 {
		t.Fatal("marker repair lost prior progress", repaired, err)
	}
	if _, err = RecordCompletion(dir, Completion{Class: "../bad", RunID: 7}); err == nil {
		t.Fatal("invalid class path accepted")
	}
	if _, err = RecordCompletion(dir, Completion{Class: p.Ranger}); err == nil {
		t.Fatal("missing run accepted")
	}
}

func TestCompletionValidation(t *testing.T) {
	run := p.Welcome{Mode: "maze", Seed: 15, RunID: 42, PlayerID: 3, Class: p.Ranger}
	event := p.Event{Kind: p.EventClassCompleted, RunID: 42, Tick: 100, PlayerID: 3, TargetID: 3, CompletedClass: p.Ranger}
	snapshot := p.Snapshot{RunID: 42, Tick: 100, Victory: true, CompletedClass: p.Ranger, Players: []p.PlayerState{{ID: 3, Class: p.Ranger, Dead: true}}}
	if c, ok := CompletionFromEvent(run, event); !ok || c != (Completion{Class: p.Ranger, RunID: 42}) {
		t.Fatal(c, ok)
	}
	if c, ok := CompletionFromSnapshot(run, snapshot); !ok || c != (Completion{Class: p.Ranger, RunID: 42}) {
		t.Fatal(c, ok)
	}
	// Dead, genuine co-op participants are accepted when there is a specific
	// authoritative stamp, not based on visible alive/dead state alone.
	for _, mutate := range []func(*p.Welcome){
		func(r *p.Welcome) { r.Mode = "training" },
		func(r *p.Welcome) { r.Mode = "standard" },
		func(r *p.Welcome) { r.Mode = "generated" },
		func(r *p.Welcome) { r.Seed = p.TrainingSeed },
		func(r *p.Welcome) { r.RunID = 43 },
		func(r *p.Welcome) { r.Class = p.Cleric },
		func(r *p.Welcome) { r.PlayerID = 8 },
	} {
		r := run
		mutate(&r)
		if _, ok := CompletionFromEvent(r, event); ok {
			t.Fatal("wrong run/class event accepted", r)
		}
		if _, ok := CompletionFromSnapshot(r, snapshot); ok {
			t.Fatal("wrong run/class snapshot accepted", r)
		}
	}
	for _, mutate := range []func(*p.Event){
		func(e *p.Event) { e.Kind = p.EventVictory },
		func(e *p.Event) { e.Kind = p.EventDeath },
		func(e *p.Event) { e.CompletedClass = "" },
		func(e *p.Event) { e.TargetID = 0 },
		func(e *p.Event) { e.PlayerID = 9 },
		func(e *p.Event) { e.RunID = 41 },
	} {
		e := event
		mutate(&e)
		if _, ok := CompletionFromEvent(run, e); ok {
			t.Fatal("generic/stale event accepted", e)
		}
	}
	for _, mutate := range []func(*p.Snapshot){
		func(s *p.Snapshot) { s.Victory = false },
		func(s *p.Snapshot) { s.Defeat = true },
		func(s *p.Snapshot) { s.Training.Epoch = 1 },
		func(s *p.Snapshot) { s.CompletedClass = "" },
		func(s *p.Snapshot) { s.Players = nil },
		func(s *p.Snapshot) { s.RunID = 41 },
		func(s *p.Snapshot) { s.Players = []p.PlayerState{{ID: 4, Class: p.Ranger}} },
		func(s *p.Snapshot) { s.Players = []p.PlayerState{{ID: 3, Class: p.Guardian}} },
	} {
		s := snapshot
		mutate(&s)
		if _, ok := CompletionFromSnapshot(run, s); ok {
			t.Fatal("generic/stale snapshot accepted", s)
		}
	}
}
