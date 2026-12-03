package combat

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestLeadingShot(t *testing.T) {
	origin := protocol.Vec2{}
	target := protocol.Vec2{X: 10}
	velocity := protocol.Vec2{Y: 4}
	got := LeadingShot(origin, target, velocity, 10)
	if got.X != 10 || got.Y != 4 {
		t.Fatalf("got %+v", got)
	}
}

func TestLeadingShotWithoutSpeed(t *testing.T) {
	target := protocol.Vec2{X: 2, Y: 3}
	if got := LeadingShot(protocol.Vec2{}, target, protocol.Vec2{X: 9}, 0); got != target {
		t.Fatalf("got %+v", got)
	}
}

func TestSegmentCircle(t *testing.T) {
	if !SegmentCircle(protocol.Vec2{X: -2}, protocol.Vec2{X: 2}, protocol.Vec2{}, .2) {
		t.Fatal("missed crossing")
	}
	if SegmentCircle(protocol.Vec2{X: -2, Y: 2}, protocol.Vec2{X: 2, Y: 2}, protocol.Vec2{}, .2) {
		t.Fatal("false hit")
	}
}

func TestRotate(t *testing.T) {
	got := Rotate(protocol.Vec2{X: 1}, 1.5707964)
	if got.Length() != 1 || got.Y < .99 {
		t.Fatalf("got %+v", got)
	}
}
