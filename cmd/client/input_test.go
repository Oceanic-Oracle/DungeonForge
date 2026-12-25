package main

import (
	"testing"
	"time"
)

func TestMenuClickGuard(t *testing.T) {
	var g clickGuard
	for i, step := range []struct{ captured, allowed bool }{{false, true}, {true, false}, {true, false}, {false, false}, {false, true}} {
		if g.update(step.captured) != step.allowed {
			t.Fatal(i)
		}
	}
}

func TestReboundMouseNoClickThrough47a(t *testing.T) {
	var g mouseControlGuard
	for i, step := range []struct{ blocked, held, allowed bool }{{false, false, true}, {true, true, false}, {false, true, false}, {false, true, false}, {false, false, true}, {false, true, true}, {true, true, false}, {true, false, false}, {false, true, true}} {
		if g.allow(step.blocked, step.held) != step.allowed {
			t.Fatal(i)
		}
	}
}

func TestMoveHeartbeatNeutralOnCapture47e(t *testing.T) {
	var clock inputCadence
	now := time.Unix(12, 0)
	for i, step := range []struct {
		offset        time.Duration
		blocked, send bool
	}{
		{0, false, true}, {time.Millisecond, false, false}, {2 * time.Millisecond, true, true},
		{3 * time.Millisecond, true, false}, {time.Second/30 + 2*time.Millisecond, true, true},
		{36 * time.Millisecond, false, false}, {37 * time.Millisecond, true, true},
	} {
		if got := clock.due(now.Add(step.offset), step.blocked); got != step.send {
			t.Fatalf("frame %d: send=%v", i, got)
		}
	}
}
