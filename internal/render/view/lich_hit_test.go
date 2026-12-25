package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestLichHitAndAnchorHealthBuffered(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	old := p.Snapshot{Tick: 40, RunID: 1, Lich: &p.LichState{ID: 1, Phase: 2, Start: 20, Thread: &p.LichThreadState{Anchor: 2, Start: 30, Active: 35, End: 100}}, Enemies: []p.EnemyState{{Kind: p.Lich, ID: 1, HP: 900, MaxHP: 1000}, {Kind: p.LichAnchor, ID: 2, HP: 50, MaxHP: 50}}}
	next := old
	next.Tick = 42
	next.Enemies = append([]p.EnemyState(nil), old.Enemies...)
	next.Enemies[0].HP = 880
	next.Enemies[1].HP = 30
	next.Hits = []p.HitEffect{{TargetID: 1, Tick: 41, Damage: 20}, {TargetID: 2, Tick: 42, Damage: 20}, {TargetID: 5, Tick: 42, Damage: 10}}
	i.Add(old, now)
	i.Add(next, now)
	for _, tc := range []struct {
		d            time.Duration
		boss, anchor float32
		n            int
	}{{0, 900, 50, 1}, {40 * time.Millisecond, 880, 50, 2}, {70 * time.Millisecond, 880, 30, 3}} {
		s := i.LichHitPresentation(i.Sample(9, now.Add(tc.d)))
		if s.Enemies[0].HP != tc.boss || s.Enemies[1].HP != tc.anchor || len(s.Hits) != tc.n {
			t.Fatalf("%v: %+v %+v", tc.d, s.Enemies, s.Hits)
		}
	}
	if next.Enemies[0].HP != 880 || next.Enemies[1].HP != 30 || len(next.Hits) != 3 {
		t.Fatal("mutated packet")
	}
}
