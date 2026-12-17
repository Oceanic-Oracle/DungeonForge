package view

import (
	"testing"
	"time"

	"dungeonforge/internal/protocol"
)

func TestTeleportSkipsInterpolation(t *testing.T) {
	i := NewInterpolator()
	now := time.Now()
	i.Add(protocol.Snapshot{Tick: 1, Players: []protocol.PlayerState{{ID: 1}, {ID: 2}}}, now)
	i.Add(protocol.Snapshot{Tick: 3, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{X: 4}}, {ID: 2, Position: protocol.Vec2{X: 4}}}, Dashes: []protocol.DashEffect{{EntityID: 1, StartTick: 1, Teleport: true}}}, now)
	s := i.Sample(2, now)
	if s.Players[0].Position.X != 4 || s.Players[1].Position.X != 0 {
		t.Fatal(s.Players)
	}
}
