package view

import (
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestShoutBuffered46eNoReplay(t *testing.T) {
	now := time.Unix(5, 0)
	i := NewInterpolator()
	area := p.Area{Owner: 1, CastTick: 103, Center: p.Vec2{Y: 2}, Skill: p.Shout, Until: float32(103)/p.TickRate + .55}
	i.Add(p.Snapshot{Tick: 101, RunID: 1}, now)
	if got := i.Sample(1, now); len(got.Areas) != 0 {
		t.Fatal("unknown future action")
	}
	i.Add(p.Snapshot{Tick: 103, RunID: 1, Areas: []p.Area{area}}, now.Add(time.Second/15))
	if got := i.Sample(1, now.Add(time.Second/15)); len(got.Areas) != 1 || got.SwarmTick >= 103 {
		t.Fatal("missing already-confirmed buffered cue", got)
	}
	i.Add(p.Snapshot{Tick: 119, RunID: 1, Areas: []p.Area{area}}, now.Add(time.Second*2/15))
	i.Add(p.Snapshot{Tick: 120, RunID: 1}, now.Add(time.Second*3/15))
	sample := i.Sample(1, now.Add(time.Second*3/15))
	if len(sample.Areas) != 1 {
		t.Fatal("expired latest truncated buffered impact", sample.SwarmTick)
	}
	again := i.Sample(1, now.Add(time.Second*3/15))
	if len(again.Areas) != 1 || len(i.Latest().Areas) != 0 {
		t.Fatal("replay or authoritative snapshot mutated")
	}
	done := i.Sample(1, now.Add(time.Second*4/15))
	if len(done.Areas) != 0 {
		t.Fatal("stale area after actual expiry", done.SwarmTick)
	}
	i.Add(p.Snapshot{Tick: 1, RunID: 2}, now.Add(time.Second))
	if got := i.Sample(1, now.Add(time.Second)); len(got.Areas) != 0 {
		t.Fatal("stomp carried across run")
	}
}
