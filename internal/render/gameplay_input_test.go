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
	sample := func(blocked bool) GameplayFrame { return gate.sample(b, blocked, false, true, kd, kd, md, md) }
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

func TestClosingOverlayStillOwnsAttack47g(t *testing.T) {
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

func TestNonPausingInventoryAndMap47g(t *testing.T) {
	b := config.DefaultBindings()
	var gate GameplayInput
	var r Renderer
	k := map[int32]bool{rl.KeyW: true}
	m := map[rl.MouseButton]bool{}
	kd := func(i int32) bool { return k[i] }
	md := func(i rl.MouseButton) bool { return m[i] }
	sample := func(blocked, soft bool) GameplayFrame { return gate.sample(b, blocked, soft, !soft, kd, kd, md, md) }
	if f := sample(false, false); r.Movement(f).Length() < .99 {
		t.Fatal("ordinary movement")
	}
	for _, overlay := range []string{"inventory", "map"} {
		// Already holding W must keep walking on open. New key and dash must also work.
		k[rl.KeySpace], k[rl.KeyQ], k[rl.KeyE], k[rl.KeyR], k[rl.KeyF] = true, true, true, true, true
		m[rl.MouseButtonLeft] = true
		f := sample(false, true)
		if f.Blocked || !f.MovementOnly || r.Movement(f).Length() < .99 || !f.Pressed(config.BindDash) {
			t.Fatalf("%s swallowed keyboard locomotion", overlay)
		}
		for _, action := range []config.BindAction{config.BindAttack, config.BindSkillQ, config.BindSkillE, config.BindSkillR, config.BindInteract} {
			if f.Pressed(action) {
				t.Fatalf("%s leaked %v", overlay, action)
			}
		}
		// On close, held movement continues and menu clicks/skills cannot leak.
		f = sample(false, false)
		if r.Movement(f).Length() < .99 || f.Pressed(config.BindAttack) || f.Pressed(config.BindSkillQ) || f.Pressed(config.BindInteract) {
			t.Fatalf("%s closing safety", overlay)
		}
		clear(k)
		clear(m)
		sample(false, false)
		k[rl.KeyW] = true
	}
	// A real pause or reward takes precedence over movement-only overlays.
	f := sample(true, true)
	if !f.Blocked || f.MovementOnly || r.Movement(f) != (protocol.Vec2{}) || f.Pressed(config.BindDash) {
		t.Fatal("hard modal leaked input")
	}
}

func TestOverlayCapturePolicy47g(t *testing.T) {
	old, oldSuppress := motion, bindingCaptureSuppress
	t.Cleanup(func() { motion = old; bindingCaptureSuppress = oldSuppress })
	bindingCaptureSuppress = false
	for _, window := range []string{"map", "training.map", "inventory", "pause", "settings", "leave", "altar", "chest", "training"} {
		motion = uiMotion{window: window, opacity: transition{to: 1}}
		blocked, soft := gameplayCapture(false, false)
		wantSoft := window == "map" || window == "training.map" || window == "inventory"
		if soft != wantSoft || blocked == wantSoft {
			t.Fatalf("%s capture=%v,%v", window, blocked, soft)
		}
		blocked, soft = gameplayCapture(true, true)
		if !blocked || soft {
			t.Fatal("hard block did not win")
		}
	}
	motion = uiMotion{unfocused: true}
	if blocked, soft := gameplayCapture(false, true); !blocked || soft {
		t.Fatal("focus loss allowed movement")
	}
	motion = uiMotion{}
	bindingCaptureSuppress = true
	if blocked, soft := gameplayCapture(false, true); !blocked || soft {
		t.Fatal("binding capture allowed movement")
	}
}
