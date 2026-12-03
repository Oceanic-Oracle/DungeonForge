package view

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestProjectileEndpointsFollowVelocity(t *testing.T) {
	tests := []protocol.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {X: 1, Y: 1}}
	for _, velocity := range tests {
		tail, head := ProjectileEndpoints(protocol.Vec2{X: 3, Y: 4}, velocity, .5)
		axis := head.Sub(tail).Normalize()
		expected := velocity.Normalize()
		if axis.Sub(expected).Length() > .001 {
			t.Fatalf("velocity %+v produced axis %+v", velocity, axis)
		}
		if head.Add(tail).Mul(.5) != (protocol.Vec2{X: 3, Y: 4}) {
			t.Fatal("endpoints are not centered on projectile")
		}
	}
}
