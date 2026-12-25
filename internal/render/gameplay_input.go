package render

import (
	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// GameplayInput is owned by the local client, not the world. Menus still read
// their own bindings, including inventory/skill actions and map navigation.
type GameplayInput struct {
	latched [config.BindInteract + 1][config.BindSlots]config.BindKey
}

type GameplayFrame struct {
	Blocked       bool
	down, pressed [config.BindInteract + 1]bool
}

func (f GameplayFrame) Pressed(action config.BindAction) bool {
	return action <= config.BindInteract && f.pressed[action]
}

func (g *GameplayInput) Sample(blocked, mouseAllowed bool) GameplayFrame {
	return g.sample(activeBindings, blocked || motion.unfocused || bindingCaptureSuppress || UIBlocksAttack(), mouseAllowed, rl.IsKeyDown, rl.IsKeyPressed, rl.IsMouseButtonDown, rl.IsMouseButtonPressed)
}

// Latch individual physical binds, not whole actions. Holding W through
// inventory cannot resume movement on close, but a fresh alternative bind
// (or a new sideways step) works without releasing unrelated keys.
func (g *GameplayInput) sample(b config.Bindings, blocked, allowMouse bool, keyDown, keyPressed func(int32) bool, mouseDown, mousePressed func(rl.MouseButton) bool) GameplayFrame {
	f := GameplayFrame{Blocked: blocked}
	for action := config.BindForward; action <= config.BindInteract; action++ {
		for slot, key := range b[action] {
			latch := &g.latched[action][slot]
			if key == "" {
				*latch = ""
				continue
			}
			held := physicalBind(key, true, keyDown, mouseDown)
			captured := blocked || !allowMouse && key.Mouse()
			switch {
			case !held:
				*latch = ""
			case captured:
				*latch = key
			}
			if !captured && *latch != key {
				f.down[action] = f.down[action] || held
				if action >= config.BindAttack {
					f.pressed[action] = f.pressed[action] || physicalBind(key, true, keyPressed, mousePressed)
				}
			}
		}
	}
	return f
}
