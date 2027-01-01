package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	gameConfig "dungeonforge/internal/config"
)

func TestSettingsSaveGateBoundedRetryAndLatestRevision(t *testing.T) {
	start := time.Unix(100, 0)
	initial := gameConfig.DefaultClientSettings()
	g := settingsSaveGate{latest: initial}
	var writes []gameConfig.ClientSettings
	denied := errors.New("test write denied")
	fail := true
	save := func(s gameConfig.ClientSettings) error {
		writes = append(writes, s)
		if fail {
			return denied
		}
		return nil
	}
	try := func(at time.Duration, held, final, wantAttempt, wantErr bool) {
		t.Helper()
		attempted, err := g.flush(start.Add(at), held, final, save)
		if attempted != wantAttempt || (err != nil) != wantErr {
			t.Fatalf("at %v held=%v final=%v: attempted=%v err=%v", at, held, final, attempted, err)
		}
	}
	g.observe(initial)
	try(0, false, false, false, false) // unchanged startup settings need no write
	first := initial
	first.EffectsVolume = 42
	g.observe(first)
	try(0, true, false, false, false) // pointer drag delays first write
	try(0, false, false, true, true)
	g.observe(first) // duplicate observation must not reset the budget/deadline
	try(999*time.Millisecond, false, false, false, false)
	try(time.Second, true, false, false, false)
	try(time.Second, false, false, true, true)
	try(2999*time.Millisecond, false, false, false, false)
	try(3*time.Second, false, false, true, true)
	try(6999*time.Millisecond, false, false, false, false)
	try(7*time.Second, false, false, true, true)
	try(time.Hour, false, false, false, false) // permanent error: stop frame retries
	if len(writes) != settingsSaveMaxAttempts || !g.pending {
		t.Fatal("wrong bounded retry state", len(writes), g)
	}
	try(time.Hour, true, true, true, true) // one final attempt even if closing mid-drag
	try(time.Hour, false, true, false, false)
	if len(writes) != settingsSaveMaxAttempts+1 || !g.pending {
		t.Fatal("wrong graceful exit retry state", len(writes), g)
	}
	latest := first
	latest.EffectsVolume = 19
	if err := latest.Bindings.Set(gameConfig.BindAttack, 1, "X"); err != nil {
		t.Fatal(err)
	}
	g.observe(latest) // new actual change resets exhausted revision's budget
	fail = false
	try(time.Hour, true, false, false, false)
	try(time.Hour, false, false, true, false)
	if g.pending || writes[len(writes)-1] != latest {
		t.Fatal("newest revision not written", g, writes)
	}
	g.observe(latest)
	try(2*time.Hour, false, false, false, false)
	try(2*time.Hour, false, true, false, false)
}

func TestSettingsSaveGateActualPathRecovery(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "profile")
	blocked := filepath.Join(root, "profile.saved")
	if err := os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "client.json")
	initial := gameConfig.DefaultClientSettings()
	if err := gameConfig.SaveClientSettings(path, initial); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(profile, blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profile, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	g := settingsSaveGate{latest: initial}
	first := initial
	if err := first.Bindings.Set(gameConfig.BindAttack, 1, "V"); err != nil {
		t.Fatal(err)
	}
	g.observe(first)
	at := time.Unix(100, 0)
	save := func(v gameConfig.ClientSettings) error { return gameConfig.SaveClientSettings(path, v) }
	if attempted, err := g.flush(at, false, false, save); !attempted || err == nil || !g.pending {
		t.Fatal("expected actual failed save and pending retry", attempted, err, g.pending)
	}
	preserved, err := os.ReadFile(filepath.Join(blocked, "client.json"))
	if err != nil || !bytes.Equal(old, preserved) {
		t.Fatal("failed save disturbed previous valid file", err)
	}
	latest := first
	if err := latest.Bindings.Set(gameConfig.BindAttack, 1, "X"); err != nil {
		t.Fatal(err)
	}
	g.observe(latest)
	if attempted, _ := g.flush(at, true, false, save); attempted {
		t.Fatal("held pointer wrote latest revision prematurely")
	}
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(blocked, profile); err != nil {
		t.Fatal(err)
	}
	if attempted, err := g.flush(at.Add(time.Millisecond), false, false, save); !attempted || err != nil || g.pending {
		t.Fatal("restored path did not save latest revision", attempted, err, g.pending)
	}
	got, err := gameConfig.LoadClientSettings(path)
	if err != nil || got != latest {
		t.Fatal("persisted obsolete revision", got, err)
	}
	// Close during a drag before any ordinary save opportunity. The final
	// attempt writes the last settings value exactly once.
	latest.EffectsVolume = 17
	g.observe(latest)
	if attempted, err := g.flush(at, true, true, save); !attempted || err != nil {
		t.Fatal("graceful exit flush failed", attempted, err)
	}
	if attempted, _ := g.flush(at, false, true, save); attempted {
		t.Fatal("duplicate exit write")
	}
	got, err = gameConfig.LoadClientSettings(path)
	if err != nil || got != latest {
		t.Fatal("final persisted settings did not survive reload", got, err)
	}
	files, err := filepath.Glob(filepath.Join(profile, ".client-*.tmp"))
	if err != nil || len(files) != 0 {
		t.Fatal("settings temporary files leaked", files, err)
	}
}
