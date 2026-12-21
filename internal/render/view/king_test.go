package view

import (
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestKingLock(t *testing.T) {
	i := NewInterpolator()
	now := time.Now()
	i.Add(protocol.Snapshot{RunID: 1, Tick: 10, Enemies: []protocol.EnemyState{{ID: 1, Kind: protocol.Morgrave}}}, now)
	f := protocol.Vec2{X: 1}
	e := protocol.EnemyState{ID: 1, Kind: protocol.Morgrave, Position: f, Aim: f.Mul(2)}
	i.Add(protocol.Snapshot{RunID: 1, Tick: 12, King: &protocol.KingState{ID: 1, Direction: f, Action: protocol.Sweep}, Enemies: []protocol.EnemyState{e}}, now)
	s := i.Sample(0, now)
	if s.King.Direction != f || s.Enemies[0].Aim != e.Aim || s.Enemies[0].Position != f {
		t.Fatal("lock drift")
	}
	i.Add(protocol.Snapshot{RunID: 2, Tick: 1}, now)
	if i.Sample(0, now).King != nil {
		t.Fatal("stale encounter")
	}
}
