package render

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestAegisPhase(t *testing.T) {
	for _, tc := range []struct {
		radius, span float32
		small        bool
	}{{.7, .3, true}, {4, .6, false}, {6, .6, false}} {
		a := p.Area{Skill: p.Aegis, Radius: tc.radius, Until: tc.span}
		for _, fps := range []int{30, 60} {
			n := int(tc.span * float32(fps))
			for i := 0; i <= n; i++ {
				u, small := aegisPhase(a, float32(i)/float32(fps))
				want := float32(i) / float32(n)
				if small != tc.small || u < want-.0001 || u > want+.0001 {
					t.Fatalf("%v at %d/%d: %v %v", a, i, fps, u, small)
				}
			}
		}
	}
}

func TestShieldMarkLifecycle(t *testing.T) {
	for _, source := range []p.SkillID{p.Dash, p.Sanctuary, p.Aegis} {
		var f skillFrame
		s := p.Snapshot{Tick: 300, Areas: []p.Area{{Skill: source, Radius: 4, Until: 10.6}}, Players: []p.PlayerState{{ID: 1, ShieldUntil: 11}, {ID: 2}, {ID: 3, Dead: true, ShieldUntil: 11}}}
		f.update(s)
		if len(f.shields) != 1 || f.shields[1] == nil || f.shields[1].start != 10 {
			t.Fatal(source, f.shields)
		}
		s.FrameOffset = .02
		f.update(s)
		if f.shields[1].start != 10 {
			t.Fatal("replayed flash")
		}
		s.Tick = 315
		s.FrameOffset = 0
		s.Players[0].ShieldUntil = 14
		f.update(s)
		if f.shields[1].start != 10.5 {
			t.Fatal("missing renewal")
		}
		s.Tick = 419
		s.FrameOffset = 1. / 60
		f.update(s)
		if len(f.shields) != 1 {
			t.Fatal("early expiry")
		}
		s.Tick = 420
		s.FrameOffset = 0
		f.update(s)
		if len(f.shields) != 0 {
			t.Fatal("late expiry")
		}
	}
}
