package view

import (
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestRemoteInterpolationAndImmediateLocalState(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 2, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{}}, {ID: 2, Position: protocol.Vec2{}}}}, now)
	i.Add(protocol.Snapshot{Tick: 4, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{X: 10}}, {ID: 2, Position: protocol.Vec2{X: 10}}}}, now)
	got := i.Sample(1, now.Add(i.interval/2))
	if got.Players[0].Position.X != 10 {
		t.Fatal("local player was delayed")
	}
	if got.Players[1].Position.X < 4.9 || got.Players[1].Position.X > 5.1 {
		t.Fatalf("remote position %v", got.Players[1].Position.X)
	}
}
func TestInterpolatorRejectsOldSnapshots(t *testing.T) {
	i := NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 4}, time.Now())
	i.Add(protocol.Snapshot{Tick: 3}, time.Now())
	if i.Latest().Tick != 4 {
		t.Fatal("old snapshot replaced current")
	}
}
