package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func confirmedFinishedRecord(runID uint64, class p.ClassID) (p.Welcome, p.Snapshot) {
	run := p.Welcome{Mode: "maze", Seed: -11, RunID: runID, PlayerID: 10, Class: class}
	snapshot := p.Snapshot{RunID: runID, Victory: true, CompletedClass: class, Players: []p.PlayerState{{ID: 10, Class: class}}, Stats: &p.RunStats{Seconds: 321, Rooms: 22, Heroes: []p.HeroStats{{ID: 10, Class: class, SkillStats: p.SkillStats{Damage: 222}}}}}
	return run, snapshot
}

func TestFinishedHistoryRetriesWithoutConnectionAndPreservesFirstConfirmation(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile")
	// A real local filesystem error: a previous file blocks profile creation.
	if err := os.WriteFile(profile, []byte("temporary obstacle"), 0600); err != nil {
		t.Fatal(err)
	}
	w := finishedHistoryWriter{profile: profile, known: config.History{}}
	now := time.Unix(100, 0)
	run, s := confirmedFinishedRecord(11, p.Guardian)
	w.observe(run, s)
	first := w.pending[11]
	if first.RunID != 11 || first.Hero.Damage != 222 {
		t.Fatal(first)
	}
	// Even repeated terminal frames retain the initial accepted result.
	changed := s
	changed.Stats = &p.RunStats{Seconds: 400, Heroes: []p.HeroStats{{ID: 10, Class: p.Guardian}}}
	w.observe(run, changed)
	if !reflect.DeepEqual(w.pending[11], first) {
		t.Fatal("first record replaced")
	}
	if attempt, err := w.flush(now, false); !attempt || err == nil || len(w.pending) != 1 || len(w.known) != 0 {
		t.Fatal(attempt, err, w.pending, w.known)
	}
	// A second genuine result arrives during cooldown, no further snapshots
	// from either run. The profile becomes writable after both disconnect.
	other, second := confirmedFinishedRecord(12, p.Ranger)
	w.observe(other, second)
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	if attempted, err := w.flush(now.Add(9*time.Second), false); attempted || err != nil {
		t.Fatal(attempted, err)
	}
	if attempted, err := w.flush(now.Add(10*time.Second), false); !attempted || err != nil || len(w.pending) != 0 || len(w.known) != 2 {
		t.Fatal(attempted, err, w.pending, w.known)
	}
	loaded, err := config.LoadHistory(profile)
	if err != nil || !reflect.DeepEqual(loaded, w.known) || !reflect.DeepEqual(loaded[11], first) || loaded[12].Hero.Class != p.Ranger {
		t.Fatal(loaded, err)
	}
}

func TestFinishedHistoryForcedFlushAndUnconfirmedSnapshots(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "p")
	if err := os.WriteFile(profile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := finishedHistoryWriter{profile: profile, known: config.History{}}
	run, s := confirmedFinishedRecord(1, p.Cleric)
	foreign := s
	foreign.RunID++
	training := run
	training.Mode = "training"
	missing := s
	missing.Stats = nil
	notDone := s
	notDone.Victory = false
	for _, x := range []struct {
		r p.Welcome
		s p.Snapshot
	}{{run, foreign}, {training, s}, {run, missing}, {run, notDone}} {
		w.observe(x.r, x.s)
	}
	if len(w.pending) != 0 {
		t.Fatal("unconfirmed history accepted", w.pending)
	}
	w.observe(run, s)
	at := time.Unix(1, 0)
	if tried, err := w.flush(at, false); !tried || err == nil {
		t.Fatal(tried, err)
	}
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	// Graceful exit can force exactly one pending attempt without waiting.
	if tried, err := w.flush(at.Add(time.Millisecond), true); !tried || err != nil || len(w.pending) != 0 {
		t.Fatal(tried, err, w.pending)
	}
	if tried, err := w.flush(at.Add(time.Millisecond), true); tried || err != nil {
		t.Fatal(tried, err)
	}
}

func TestFinishedCompletionRetriesSeparateClassesAfterDisconnect(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile")
	if err := os.WriteFile(profile, []byte("temporarily blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	w := finishedCompletionWriter{profile: profile}
	var known config.Progression
	now := time.Unix(100, 0)
	for i, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		r, s := confirmedFinishedRecord(uint64(10+i), cl)
		if c, ok := config.CompletionFromSnapshot(r, s); ok {
			w.observe(known, c)
		} else {
			t.Fatal("valid completion rejected")
		}
	}
	r, s := confirmedFinishedRecord(20, p.Guardian)
	if c, ok := config.CompletionFromSnapshot(r, s); ok {
		w.observe(known, c)
	} else {
		t.Fatal("repeat same-class completion rejected")
	}
	for _, result := range w.flush(&known, now, false) {
		if result.durable || result.err == nil {
			t.Fatal(result)
		}
	}
	if len(w.pending) != 3 || known.Count() != 0 || known.TrainingUnlocked(0) {
		t.Fatal(w.pending, known)
	}
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	if got := w.flush(&known, now.Add(time.Second), false); len(got) != 0 {
		t.Fatal("early retry", got)
	}
	if got := w.flush(&known, now.Add(time.Second), true); len(got) != 3 {
		t.Fatal(got)
	} else {
		for _, v := range got {
			if !v.durable || v.err != nil {
				t.Fatal(v)
			}
		}
	}
	loaded, err := config.LoadProgression(profile)
	if err != nil || loaded != known || !known.TrainingUnlocked(0) || !known.Completed(p.Guardian) || len(w.pending) != 0 {
		t.Fatal(loaded, known, w.pending, err)
	}
}

func TestFinishedCompletionDurableDespiteUnrelatedCorruptMarker(t *testing.T) {
	profile := t.TempDir()
	if _, err := config.RecordCompletion(profile, config.Completion{Class: p.Ranger, RunID: 9}); err != nil {
		t.Fatal(err)
	}
	// Find the only saved marker using the public directory contract, then
	// corrupt just that marker. Leave the unrelated new completion untouched.
	entries, err := os.ReadDir(profile)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if err = os.WriteFile(filepath.Join(profile, entries[0].Name()), []byte("{bad"), 0600); err != nil {
		t.Fatal(err)
	}
	known, err := config.LoadProgression(profile)
	if err == nil || known.Completed(p.Ranger) {
		t.Fatal(known, err)
	}
	var w = finishedCompletionWriter{profile: profile}
	run, s := confirmedFinishedRecord(11, p.Guardian)
	c, ok := config.CompletionFromSnapshot(run, s)
	if !ok {
		t.Fatal("wrong fixture")
	}
	w.observe(known, c)
	got := w.flush(&known, time.Unix(1, 0), false)
	if len(got) != 1 || !got[0].durable || got[0].err == nil || len(w.pending) != 0 || !known.Completed(p.Guardian) || known.Completed(p.Ranger) {
		t.Fatal(got, w.pending, known)
	}
}

func TestFinishedProfileBufferedWireResultSurvivesDisconnectUntilDiskRecovers(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "blocked-profile")
	if err := os.WriteFile(profile, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	h := finishedHistoryWriter{profile: profile, known: config.History{}}
	c := finishedCompletionWriter{profile: profile}
	journal := upgradeJournalWriter{profile: profile, known: config.UpgradeJournal{}, skillKnown: config.SkillJournal{}}
	var known config.Progression
	run, terminal := confirmedFinishedRecord(47, p.Ranger)
	observer := confirmedRunObserver{journal: &journal, saveHistory: func(r config.RunRecord, _ time.Time, _ bool) { h.accept(r) }, recordCompletion: func(x config.Completion) { c.observe(known, x) }}
	snapshots := make(chan p.Snapshot, 2)
	events := make(chan p.Event, 1)
	snapshots <- wireConfirmedSnapshot(t, terminal)
	snapshots <- wireConfirmedSnapshot(t, terminal)
	now := time.Unix(100, 0)
	observer.drain(run, snapshots, events, now)
	if len(h.pending) != 1 || len(c.pending) != 1 {
		t.Fatal(h.pending, c.pending)
	}
	if tried, err := h.flush(now, true); !tried || err == nil {
		t.Fatal(tried, err)
	}
	if results := c.flush(&known, now, true); len(results) != 1 || results[0].durable || results[0].err == nil {
		t.Fatal(results)
	}
	// There is no client or new network packet after this point. Only the
	// frame-loop retry clock advances after the filesystem becomes writable.
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	if tried, err := h.flush(now.Add(10*time.Second), false); !tried || err != nil {
		t.Fatal(tried, err)
	}
	if results := c.flush(&known, now.Add(10*time.Second), false); len(results) != 1 || !results[0].durable || results[0].err != nil {
		t.Fatal(results)
	}
	history, err := config.LoadHistory(profile)
	if err != nil || len(history) != 1 || history[47].Hero.Class != p.Ranger {
		t.Fatal(history, err)
	}
	progress, err := config.LoadProgression(profile)
	if err != nil || !progress.Completed(p.Ranger) || progress.TrainingUnlocked(0) {
		t.Fatal(progress, err)
	}
}
