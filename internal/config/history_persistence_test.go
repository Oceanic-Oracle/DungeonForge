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
	"strconv"
	"strings"
	"testing"
	"time"

	p "dungeonforge/internal/protocol"
)

func TestHistoryStaleIndependentClientDoesNotRewriteRecord(t *testing.T) {
	profile := t.TempDir()
	first, err := LoadHistory(profile)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := LoadHistory(profile)
	if err != nil {
		t.Fatal(err)
	}
	a := RunRecord{RunID: 0x1234, Finished: 100, Seed: -3, Won: true, Hero: p.HeroStats{ID: 1, Class: p.Guardian}, Seconds: 233, Rooms: 17}
	b := a
	b.Finished = 200
	b.Hero.ID, b.Hero.Class = 2, p.Ranger
	if err = first.Save(profile, a); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "runs", "0000000000001234.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = stale.Save(profile, b); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("independent client overwrote immutable record\nfirst:%s\nafter:%s", before, after)
	}
	if stale[a.RunID].Hero.Class != a.Hero.Class || stale[a.RunID].Finished != a.Finished {
		t.Fatalf("stale client did not adopt saved record: %+v", stale[a.RunID])
	}
}

// A real independent process starts with its own History map before the
// parent opens the gate; it cannot benefit from the Go mutex of another client.
func TestHistoryPersistenceChild(t *testing.T) {
	root := os.Getenv("DF_HISTORY_TEST_ROOT")
	if root == "" {
		return
	}
	role := os.Getenv("DF_HISTORY_TEST_ROLE")
	profile := filepath.Join(root, "profile")
	if role == "crash" {
		dir := filepath.Join(profile, "runs")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(filepath.Join(dir, ".history.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = lockHistoryFile(f); err != nil {
			t.Fatal(err)
		}
		partial, err := os.CreateTemp(dir, ".run-*")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = partial.WriteString(`{"RunID":`); err != nil {
			t.Fatal(err)
		}
		if err = partial.Sync(); err != nil {
			t.Fatal(err)
		}
		if err = partial.Close(); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, "ready-crash"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		// The parent intentionally terminates this test-only process.
		time.Sleep(30 * time.Second)
		t.Fatal("test parent did not terminate abandoned writer")
	}
	n, err := strconv.Atoi(role)
	if err != nil {
		t.Fatal(err)
	}
	history, err := LoadHistory(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "ready-"+role), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = waitHistoryTestFile(filepath.Join(root, "gate")); err != nil {
		t.Fatal(err)
	}
	id := uint64(0x5151)
	if n >= 4 {
		id += uint64(n)
	}
	r := RunRecord{RunID: id, Finished: int64(100 + n), Seed: -3, Won: true, Hero: p.HeroStats{ID: p.EntityID(n + 1), Class: []p.ClassID{p.Guardian, p.Ranger, p.Cleric}[n%3]}, Seconds: 233 + n}
	if err = history.Save(profile, r); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(history[id])
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "result-"+role), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func waitHistoryTestFile(path string) error {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", path)
}

func historyTestChild(ctx context.Context, root, role string) *exec.Cmd {
	c := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHistoryPersistenceChild$", "-test.count=1")
	c.Env = append(os.Environ(), "DF_HISTORY_TEST_ROOT="+root, "DF_HISTORY_TEST_ROLE="+role, "GOMAXPROCS=1")
	return c
}

func TestHistoryRealConcurrentProcesses(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	type child struct {
		cmd *exec.Cmd
		out bytes.Buffer
	}
	children := make([]child, 8)
	for i := range children {
		ch := &children[i]
		ch.cmd = historyTestChild(ctx, root, strconv.Itoa(i))
		ch.cmd.Stdout = &ch.out
		ch.cmd.Stderr = &ch.out
		if err := ch.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ch.cmd.Process.Kill(); _ = ch.cmd.Wait() }()
	}
	for i := range children {
		if err := waitHistoryTestFile(filepath.Join(root, "ready-"+strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "gate"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for i := range children {
		ch := &children[i]
		if err := ch.cmd.Wait(); err != nil {
			t.Fatalf("child %d: %v %s", i, err, ch.out.String())
		}
	}
	got, err := LoadHistory(filepath.Join(root, "profile"))
	if err != nil || len(got) != 5 {
		t.Fatal(got, err)
	}
	for i := range children {
		raw, err := os.ReadFile(filepath.Join(root, "result-"+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		var r RunRecord
		if err = json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(r, got[r.RunID]) {
			t.Fatalf("child %d and disk disagree: %+v %+v", i, r, got[r.RunID])
		}
	}
}

func TestHistoryCrashReleasesLockAndLeavesPublishedData(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, "profile")
	h := History{}
	preserved := RunRecord{RunID: 1, Hero: p.HeroStats{Class: p.Ranger}, Seconds: 100}
	if err := h.Save(profile, preserved); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	abandoned := historyTestChild(ctx, root, "crash")
	var out bytes.Buffer
	abandoned.Stdout, abandoned.Stderr = &out, &out
	if err := abandoned.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = abandoned.Process.Kill(); _ = abandoned.Wait() }()
	if err := waitHistoryTestFile(filepath.Join(root, "ready-crash")); err != nil {
		t.Fatal(err)
	}
	if err := abandoned.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := abandoned.Wait(); err == nil {
		t.Fatal("expected killed writer")
	}
	if err := os.WriteFile(filepath.Join(root, "gate"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	next := historyTestChild(ctx, root, "7")
	if raw, err := next.CombinedOutput(); err != nil {
		t.Fatalf("lock remained after process death: %v %s", err, raw)
	}
	h, err := LoadHistory(profile)
	if err != nil || len(h) != 2 || !reflect.DeepEqual(h[1], preserved) {
		t.Fatal(h, err)
	}
}

func TestHistoryCorruptedMarkerIsolationAndRepair(t *testing.T) {
	profile := t.TempDir()
	h := History{}
	a := RunRecord{RunID: 1, Hero: p.HeroStats{Class: p.Cleric}, Seconds: 100}
	b := RunRecord{RunID: 2, Hero: p.HeroStats{Class: p.Guardian}, Seconds: 200}
	if err := h.Save(profile, a); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(profile, "runs")
	first, err := os.ReadFile(filepath.Join(dir, historyRecordName(a.RunID)))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "duplicate.json"), first, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, historyRecordName(b.RunID)), []byte(`{"bad":`), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, ".run-interrupted"), []byte(`{"unfinished":`), 0600); err != nil {
		t.Fatal(err)
	}
	h, err = LoadHistory(profile)
	if err == nil || len(h) != 1 || !reflect.DeepEqual(h[a.RunID], a) {
		t.Fatal(h, err)
	}
	if !strings.Contains(err.Error(), "duplicate.json") || !strings.Contains(err.Error(), historyRecordName(b.RunID)) {
		t.Fatal(err)
	}
	if err = h.Save(profile, b); err != nil {
		t.Fatal(err)
	}
	h, err = LoadHistory(profile)
	if err == nil || len(h) != 2 || !reflect.DeepEqual(h[b.RunID], b) {
		t.Fatal(h, err)
	}
	after, err := os.ReadFile(filepath.Join(dir, historyRecordName(a.RunID)))
	if err != nil || !bytes.Equal(first, after) {
		t.Fatal("unrelated record rewritten", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "duplicate.json")); err != nil || !bytes.Equal(got, first) {
		t.Fatal("unexpected file rewritten", err)
	}
}
