package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestLichIntroBufferedAndMissingRevealPacket(t *testing.T) {
	pos := p.Vec2{X: 3, Y: 7}
	intro := &p.LichState{ID: 1, Phase: 1, Action: p.LichIntro, Start: 20, End: 116, IntroStart: 20, IntroEnd: 116, Origin: pos, Direction: p.Vec2{Y: 1}}
	future := *intro
	future.Action, future.Start, future.End = p.LichVolley, 125, 143
	a := p.Snapshot{Tick: 114, Lich: intro, Enemies: []p.EnemyState{{Kind: p.Lich, ID: 1, State: p.Emerging, Position: pos, Aim: pos.Add(p.Vec2{Y: 1})}}}
	b := p.Snapshot{Tick: 130, Lich: &future, Enemies: []p.EnemyState{{Kind: p.Lich, ID: 1, Position: pos, Aim: pos.Add(p.Vec2{Y: 1})}}}
	for _, tc := range []struct {
		tick     float64
		action   p.LichAction
		emerging bool
	}{{115.9, p.LichIntro, true}, {116, p.LichIdle, false}, {124.9, p.LichIdle, false}, {125, p.LichVolley, false}} {
		out := b
		out.SwarmTick = tc.tick
		out.Enemies = interpolateEnemies(a.Enemies, b.Enemies, .5, a.Tick, b.Tick)
		sampleLich(a, b, &out, .5)
		if out.Lich.Action != tc.action || (out.Enemies[0].State == p.Emerging) != tc.emerging || out.Lich.IntroEnd != 116 || out.Enemies[0].Position != pos {
			t.Fatal("wrong buffered entrance seam", tc, out.Lich, out.Enemies)
		}
	}
	if intro.Action != p.LichIntro || future.Action != p.LichVolley || a.Enemies[0].State != p.Emerging {
		t.Fatal("mutated original intro packets")
	}
	// Reconnecting to an existing encounter doesn't replay appearance.
	out := b
	out.SwarmTick = 130
	out.Enemies = append([]p.EnemyState(nil), b.Enemies...)
	sampleLich(b, b, &out, 1)
	if out.Lich.Action != p.LichVolley || out.Lich.IntroEnd != 116 {
		t.Fatal("late join replayed Lich entrance", out.Lich)
	}
}
