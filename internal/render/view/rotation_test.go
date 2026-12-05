package view

import (
	"math"
	"testing"
	"time"

	"dungeonforge/internal/protocol"
)

func TestSmoothAngleTakesShortestWraparoundPath(t *testing.T) {
	current := float32(math.Pi * 170 / 180)
	target := float32(-math.Pi * 170 / 180)
	got := SmoothAngle(current, target, 22, 1.0/60)
	if got <= current {
		t.Fatalf("angle moved the long way: current=%f target=%f got=%f", current, target, got)
	}
	if SmoothAngle(current, target, 22, 0) != current {
		t.Fatal("angle changed without elapsed time")
	}
}

func TestInterpolationSmoothsPlayerAndEnemyAim(t *testing.T) {
	now := time.Now()
	interpolator := NewInterpolator()
	interpolator.Add(protocol.Snapshot{Tick: 2, Players: []protocol.PlayerState{{ID: 1, Aim: protocol.Vec2{X: 1}}}, Enemies: []protocol.EnemyState{{ID: 2}}}, now)
	interpolator.Add(protocol.Snapshot{Tick: 4, Players: []protocol.PlayerState{{ID: 1, Aim: protocol.Vec2{Y: 1}}}, Enemies: []protocol.EnemyState{{ID: 2, Position: protocol.Vec2{X: 10}, Velocity: protocol.Vec2{X: 4}, Aim: protocol.Vec2{X: 20}}}}, now)
	got := interpolator.Sample(1, now.Add(interpolator.interval/2))
	aim := got.Players[0].Aim
	if aim.X < .7 || aim.Y < .7 || aim.Length() < .99 || aim.Length() > 1.01 {
		t.Fatalf("player aim was not smoothly normalized: %+v", aim)
	}
	enemy := got.Enemies[0]
	if enemy.Position.X < 4.9 || enemy.Position.X > 5.1 || enemy.Aim.X < 9.9 || enemy.Aim.X > 10.1 || enemy.Velocity.X < 1.9 || enemy.Velocity.X > 2.1 {
		t.Fatalf("enemy transform was not interpolated: %+v", enemy)
	}
}
