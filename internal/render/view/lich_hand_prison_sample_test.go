package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestLichPrisonTrackingDisplayedOnceThenLocks(t *testing.T) {
	old := p.LichZone{Kind: p.LichPrisonCast, Start: 20, Impact: 45, End: 59, Position: p.Vec2{X: 1}, Radius: 1.8}
	now := old
	now.Position.X = 4
	a := &p.LichState{ID: 1, Action: p.LichPrisonCast, Start: 20, End: 45, PrisonLock: 33, Zones: []p.LichZone{old}}
	b := &p.LichState{ID: 1, Action: p.LichPrisonCast, Start: 20, End: 45, PrisonLock: 33, Zones: []p.LichZone{now}}
	for _, tc := range []struct {
		tick float64
		x    float32
	}{{30, 1}, {31, 2}, {32, 3}, {33, 4}, {34, 4}, {35, 4}} {
		s := *b
		s.Zones = sampleLichZones(a, b, tc.tick, 35)
		samplePrisonCue(&s, a, b, tc.tick, 30, 35)
		if len(s.Zones) != 1 || s.Zones[0].Position.X != tc.x || s.Target.X != tc.x {
			t.Fatalf("tick %g: %+v", tc.tick, s)
		}
	}
	if a.Zones[0].Position.X != 1 || b.Zones[0].Position.X != 4 {
		t.Fatal("mutated packet")
	}
}
func TestLichHandGroupMatchedCastLifetime(t *testing.T) {
	h := p.LichHandState{Start: 30, Release: 55, Finish: 73, End: 81}
	a := &p.LichState{Hand: &h, Hands: []p.LichHandState{h, {Start: 30, Origin: p.Vec2{X: 3.4}, Release: 55, Finish: 73, End: 81}}}
	b := &p.LichState{}
	s := *a
	copyLichHandGroup(&s, a, b)
	if len(s.Hands) != 2 {
		t.Fatal(s.Hands)
	}
	s.Hands[0].Origin.X = 9
	if a.Hands[0].Origin.X != 0 {
		t.Fatal("mutated packet")
	}
	s.Hand = nil
	copyLichHandGroup(&s, a, b)
	if len(s.Hands) != 0 {
		t.Fatal("stale hand after cancellation")
	}
}

func TestLichPrisonEntityAtStampedSpawnAndDeath(t *testing.T) {
	gate := p.EnemyState{ID: 8, Kind: p.LichPrison, HP: 28, PhaseTick: 45}
	for _, tc := range []struct {
		tick  float64
		count int
	}{{44.5, 0}, {45, 1}, {47, 1}} {
		out := p.Snapshot{Enemies: []p.EnemyState{gate}}
		sampleLichPrisons(p.Snapshot{}, &out, tc.tick)
		if len(out.Enemies) != tc.count {
			t.Fatal(tc, out.Enemies)
		}
	}
	dead := gate
	dead.Dead, dead.PhaseTick = true, 50
	for _, tc := range []struct {
		tick  float64
		count int
	}{{49.5, 1}, {50, 0}, {51, 0}} {
		out := p.Snapshot{Enemies: []p.EnemyState{dead}}
		sampleLichPrisons(p.Snapshot{Enemies: []p.EnemyState{gate}}, &out, tc.tick)
		if len(out.Enemies) != tc.count || tc.count == 1 && out.Enemies[0].Dead {
			t.Fatal(tc, out.Enemies)
		}
	}
}
