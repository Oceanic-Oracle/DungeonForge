package main

import "testing"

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
