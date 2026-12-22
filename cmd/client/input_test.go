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
