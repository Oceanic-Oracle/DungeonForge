package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestDashRouteCornersContactAndBounds(t *testing.T) {
	r := Route(p.DashEffect{From: p.Vec2{}, Bends: []p.Vec2{{X: 1}, {X: 1}}, To: p.Vec2{X: 1, Y: 2}})
	for _, c := range []struct {
		n  float32
		at p.Vec2
	}{{-1, p.Vec2{}}, {.7, p.Vec2{X: .7}}, {1.5, p.Vec2{X: 1, Y: .5}}, {4, p.Vec2{X: 1, Y: 2}}} {
		got, dir := r.At(c.n)
		if got.Distance(c.at) > .001 || dir.Length() < .99 || absDash(r.Travel(got)-max(0, min(3, c.n))) > .001 {
			t.Fatal(c, got, dir)
		}
	}
}
func absDash(v float32) float32 { return max(v, -v) }
func TestDashPresentationIsVisualOnlyAndNotReplayed(t *testing.T) {
	old := p.Snapshot{Tick: 10, Players: []p.PlayerState{{ID: 1}, {ID: 2}}, Enemies: []p.EnemyState{{ID: 8}}}
	ev := p.DashEffect{EntityID: 1, StartTick: 11, From: p.Vec2{}, Bends: []p.Vec2{{X: 1}}, To: p.Vec2{X: 1, Y: 2}}
	next := p.Snapshot{Tick: 12, Players: []p.PlayerState{{ID: 1, Position: ev.To}, {ID: 2, Position: ev.To}}, Enemies: []p.EnemyState{{ID: 8, Position: ev.To}}}
	blink, npc := ev, ev
	blink.EntityID, blink.Teleport = 2, true
	npc.EntityID = 8
	next.Dashes = []p.DashEffect{ev, blink, npc}
	i := NewInterpolator()
	now := time.Unix(100, 0)
	i.Add(old, now)
	i.Add(next, now)
	for _, ms := range []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 70} {
		s := i.Sample(1, now.Add(time.Duration(ms)*time.Millisecond))
		raw := s.Players[0].Position
		shown := i.DashPresentation(s)
		if shown.Players[0].Position.X < .99 && shown.Players[0].Position.Y > .01 {
			t.Fatal("cut corner", shown.Players)
		}
		if shown.Players[0].Position != shown.Enemies[0].Position || shown.Players[1].Position != ev.To {
			t.Fatal("NPC or teleport", shown)
		}
		if s.Players[0].Position != raw || next.Players[0].Position != ev.To {
			t.Fatal("changed input or authoritative positions")
		}
	}
	newer := next
	newer.Tick += 2
	i.Add(newer, now)
	s := i.Sample(1, now.Add(20*time.Millisecond))
	if i.DashPresentation(s).Players[0].Position != ev.To {
		t.Fatal("replayed dash")
	}
}
