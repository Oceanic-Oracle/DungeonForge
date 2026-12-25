package render

import (
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestWorldKeysOwnedByOverlayUntilRelease47e(t *testing.T) {
	b := config.DefaultBindings()
	for _, change := range []struct {
		a config.BindAction
		i int
		k config.BindKey
	}{
		{config.BindForward, 1, "Up"}, {config.BindDash, 0, "Mouse4"}, {config.BindInventory, 0, "Tab"},
		{config.BindSkillQ, 0, "Z"}, {config.BindInteract, 0, "Mouse5"},
	} {
		if err := b.Set(change.a, change.i, change.k); err != nil {
			t.Fatal(err)
		}
	}
	var gate GameplayInput
	var r Renderer
	k := map[int32]bool{rl.KeyW: true}
	m := map[rl.MouseButton]bool{}
	kd := func(i int32) bool { return k[i] }
	md := func(i rl.MouseButton) bool { return m[i] }
	// Treat each held key as an extra press; capture even rejects repeats.
	sample := func(blocked bool) GameplayFrame { return gate.sample(b, blocked, true, kd, kd, md, md) }
	if r.Movement(sample(false)).Length() < .99 {
		t.Fatal("baseline walk")
	}
	k[rl.KeyZ], k[rl.KeyE], k[rl.KeyR] = true, true, true
	m[rl.MouseButtonLeft], m[rl.MouseButtonSide], m[rl.MouseButtonExtra] = true, true, true
	blocked := func(f GameplayFrame) {
		t.Helper()
		if r.Movement(f) != (protocol.Vec2{}) {
			t.Fatal("movement leaked")
		}
		for a := config.BindAttack; a <= config.BindInteract; a++ {
			if f.Pressed(a) {
				t.Fatalf("action leaked: %v", a)
			}
		}
	}
	blocked(sample(true))  // opening
	blocked(sample(true))  // steady
	blocked(sample(false)) // closed, physical inputs still held
	k[rl.KeyUp], k[rl.KeyRightShift] = true, true
	f := sample(false)
	if r.Movement(f).Length() < .99 || !f.Pressed(config.BindDash) || f.Pressed(config.BindAttack) {
		t.Fatal("fresh alternate bindings must be independent")
	}
	clear(k)
	clear(m)
	blocked(sample(false))
	k[rl.KeyW] = true
	m[rl.MouseButtonSide] = true
	f = sample(false)
	if r.Movement(f).Length() < .99 || !f.Pressed(config.BindDash) {
		t.Fatal("released and re-pressed controls did not recover")
	}
}

func TestClosingOverlayStillOwnsAllGameplay47e(t *testing.T) {
	old := motion
	t.Cleanup(func() { motion = old })
	for _, window := range []string{"map", "inventory", "training.map"} {
		var m uiMotion
		start := time.Unix(100, 0)
		m.begin(start, false, true)
		m.windowAlpha(window)
		m.begin(start.Add(windowIn), false, true)
		m.windowAlpha("")
		for _, tc := range []struct {
			after   time.Duration
			blocked bool
		}{{0, true}, {windowOut / 2, true}, {windowOut + time.Millisecond, false}} {
			m.now = start.Add(windowIn + tc.after)
			motion = m
			// Test the capture predicate without polling a platform input API.
			if got := UIBlocksAttack(); got != tc.blocked {
				t.Errorf("%s fade %v blocked=%t", window, tc.after, got)
			}
		}
	}
}
