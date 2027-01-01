package main

import (
	"testing"
	"time"
)

func TestFocusRearmPhysicalRelease(t *testing.T) {
	var g focusRearm
	now := time.Unix(1, 0)
	var held, logical bool
	calls := 0
	physical := func() (bool, bool) { calls++; return held, true }
	reported := func() bool { return logical }
	if !g.allow(now, true, physical, reported) || calls != 0 {
		t.Fatal("ordinary focused play must never poll the physical state")
	}
	held = true
	if g.allow(now, false, physical, reported) || calls != 0 {
		t.Fatal("unfocused input must be captured without polling")
	}
	// GLFW reports no held controls after its synthetic FocusOut release;
	// actual state stays down before and after the late repeat arrives.
	if g.allow(now.Add(time.Millisecond), true, physical, reported) || calls != 1 {
		t.Fatal("reacquisition ignored physical down state")
	}
	logical = true
	if g.allow(now.Add(4*time.Second), true, physical, reported) {
		t.Fatal("late repeat escaped an arbitrary delay")
	}
	held = false
	if g.allow(now.Add(5*time.Second), true, physical, reported) {
		t.Fatal("still-reported backend press escaped physical release")
	}
	logical = false
	if !g.allow(now.Add(6*time.Second), true, physical, reported) {
		t.Fatal("full release must rearm without any new input")
	}
	held = true
	before := calls
	if !g.allow(now.Add(6*time.Second+time.Millisecond), true, physical, reported) || calls != before {
		t.Fatal("fresh input suppressed after rearm")
	}
}

func TestFocusRearmNeutralReturnAndRepeatedLoss(t *testing.T) {
	var g focusRearm
	now := time.Unix(1, 0)
	neutral := func() (bool, bool) { return false, true }
	reported := func() bool { return false }
	for i := 0; i < 3; i++ {
		if g.allow(now, false, neutral, reported) || !g.allow(now.Add(time.Millisecond), true, neutral, reported) {
			t.Fatal("normal Alt+Tab requires no extra action or delay")
		}
		now = now.Add(time.Second)
	}
}

func TestFocusRearmUnknownBackendBestEffort(t *testing.T) {
	var g focusRearm
	now := time.Unix(1, 0)
	unknown := func() (bool, bool) { return false, false }
	var logical bool
	reported := func() bool { return logical }
	g.allow(now, false, unknown, reported)
	if g.allow(now, true, unknown, reported) || g.allow(now.Add(focusFallbackDrain-time.Millisecond), true, unknown, reported) {
		t.Fatal("unsupported backend should briefly drain focus events")
	}
	logical = true
	if g.allow(now.Add(time.Second), true, unknown, reported) {
		t.Fatal("reported held state must remain captured after fallback drain")
	}
	logical = false
	if !g.allow(now.Add(2*time.Second), true, unknown, reported) {
		t.Fatal("fallback never rearmed")
	}
	g.allow(now.Add(3*time.Second), false, unknown, reported)
	if g.allow(now.Add(3*time.Second), true, unknown, reported) {
		t.Fatal("new focus loss must reset fallback drain")
	}
}
