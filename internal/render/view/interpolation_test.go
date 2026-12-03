package view

import (
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestLocalAndRemotePlayersAreSmoothlyInterpolated(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 2, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{}}, {ID: 2, Position: protocol.Vec2{}}}}, now)
	i.Add(protocol.Snapshot{Tick: 4, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{X: 10}}, {ID: 2, Position: protocol.Vec2{X: 10}}}}, now)
	got := i.Sample(1, now.Add(i.interval/2))
	for _, player := range got.Players {
		if player.Position.X < 4.9 || player.Position.X > 5.1 {
			t.Fatalf("player %d position %v", player.ID, player.Position.X)
		}
	}
}

func TestNewProjectileStartsAtShooter(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 2, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{}}}}, now)
	i.Add(protocol.Snapshot{Tick: 4, Players: []protocol.PlayerState{{ID: 1, Position: protocol.Vec2{X: 1}}}, Projectiles: []protocol.ProjectileState{{ID: 8, OwnerID: 1, Position: protocol.Vec2{X: 3}, Velocity: protocol.Vec2{X: 10}}}}, now)
	got := i.Sample(1, now.Add(i.interval/2))
	if len(got.Projectiles) != 1 || got.Projectiles[0].Position.X < 1.4 || got.Projectiles[0].Position.X > 1.6 {
		t.Fatalf("projectile popped into existence: %+v", got.Projectiles)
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
