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

func TestNetHeightInterpolatesWithPosition(t *testing.T) {
	old := []protocol.ProjectileState{{ID: 7, Kind: protocol.Net, Height: 2, Life: .4}}
	next := []protocol.ProjectileState{{ID: 7, Kind: protocol.Net, Height: 3, Position: protocol.Vec2{X: 2}, Life: .2}}
	p := interpolateProjectiles(old, next, .5, nil, nil)[0]
	if p.Height != 2.5 || p.Position.X != 1 || p.Life != .3 {
		t.Fatalf("net interpolation: %+v", p)
	}
}
func TestFirstNetSnapshot(t *testing.T) {
	p := protocol.ProjectileState{Kind: protocol.Net, Velocity: protocol.Vec2{X: 10}, Position: protocol.Vec2{X: 1}, Height: 2, Life: .5}
	start := interpolateProjectiles(nil, []protocol.ProjectileState{p}, 0, nil, nil)[0]
	if start.Position != p.SpawnPosition || start.Height != 1.45 || start.Life != .6 {
		t.Fatalf("bad release %+v", start)
	}
}

func TestMovingClericBoltStartsAtRenderedStaff(t *testing.T) {
	owner := protocol.PlayerState{ID: 1, Class: protocol.Cleric, Position: protocol.Vec2{X: 1, Y: 2}, Aim: protocol.Vec2{X: 1}}
	bolt := protocol.ProjectileState{Kind: protocol.Bolt, OwnerID: 1, SpawnPosition: protocol.Vec2{X: 2, Y: 3}, Position: protocol.Vec2{X: 2, Y: 4}}
	sample := func(alpha float32) protocol.Vec2 {
		return interpolateProjectiles(nil, []protocol.ProjectileState{bolt}, alpha, []protocol.PlayerState{owner}, nil)[0].Position
	}
	if sample(0).Distance(protocol.Vec2{X: 1.94, Y: 2.446}) > .0001 || sample(1) != bolt.Position {
		t.Fatalf("bolt traveled from %v to %v", sample(0), sample(1))
	}
}

func TestSnapshotAgeOnlyAcceptedNewTick(t *testing.T) {
	i := NewInterpolator()
	now := time.Unix(100, 0)
	if age, ok := i.SnapshotAge(now); ok || age != 0 {
		t.Fatal("unready age", age, ok)
	}
	s := protocol.Snapshot{RunID: 7, Tick: 100}
	i.Add(s, now)
	if age, ok := i.SnapshotAge(now.Add(time.Second)); !ok || age != time.Second {
		t.Fatal(age, ok)
	}
	// Later receipt of the exact same or an older state is NOT progress.
	i.Add(s, now.Add(600*time.Millisecond))
	old := s
	old.Tick--
	i.Add(old, now.Add(800*time.Millisecond))
	if age, ok := i.SnapshotAge(now.Add(time.Second)); !ok || age != time.Second {
		t.Fatal("duplicate/stale reset age", age, ok)
	}
	s.Tick++
	i.Add(s, now.Add(time.Second))
	if age, ok := i.SnapshotAge(now.Add(time.Second)); !ok || age != 0 {
		t.Fatal("fresh state did not recover", age, ok)
	}
	if age, ok := i.SnapshotAge(now); !ok || age != 0 {
		t.Fatal("negative clock age", age, ok)
	}
	s.RunID++
	s.Tick = 1
	i.Add(s, now.Add(2*time.Second))
	if age, ok := i.SnapshotAge(now.Add(2 * time.Second)); !ok || age != 0 {
		t.Fatal("new session did not rebase", age, ok)
	}
	i = NewInterpolator()
	if age, ok := i.SnapshotAge(now); ok || age != 0 {
		t.Fatal("reset kept age", age, ok)
	}
}
