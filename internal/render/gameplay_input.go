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
	Blocked, MovementOnly bool
	down, pressed         [config.BindInteract + 1]bool
}

func (f GameplayFrame) Pressed(action config.BindAction) bool {
	return action <= config.BindInteract && f.pressed[action]
}

// Inventory and map are non-pausing overlays: keyboard locomotion and dash
// remain live, but every combat/interaction bind stays captured. Settings,
// pause, reward dialogs and focus loss still own the entire input stream.
func gameplayCapture(blocked, movementOnly bool) (bool, bool) {
	if blocked || motion.unfocused || bindingCaptureSuppress {
		return true, false
	}
	if movementOnly {
		return false, true
	}
	if UIBlocksAttack() {
		switch motion.window {
		case "map", "training.map", "inventory":
			return false, true // closing animation still owns attack/interaction
		default:
			return true, false
		}
	}
	return false, false
}

func (g *GameplayInput) Sample(blocked, movementOnly, mouseAllowed bool) GameplayFrame {
	blocked, movementOnly = gameplayCapture(blocked, movementOnly)
	return g.sample(activeBindings, blocked, movementOnly, mouseAllowed, rl.IsKeyDown, rl.IsKeyPressed, rl.IsMouseButtonDown, rl.IsMouseButtonPressed)
}

// Latch individual physical binds, not whole actions. Keys held through a
// blocking dialog cannot become gameplay commands on close. While the map
// or inventory is visible only keyboard movement and dash remain live.
func (g *GameplayInput) sample(b config.Bindings, blocked, movementOnly, allowMouse bool, keyDown, keyPressed func(int32) bool, mouseDown, mousePressed func(rl.MouseButton) bool) GameplayFrame {
	f := GameplayFrame{Blocked: blocked, MovementOnly: movementOnly && !blocked}
	for action := config.BindForward; action <= config.BindInteract; action++ {
		for slot, key := range b[action] {
			latch := &g.latched[action][slot]
			if key == "" {
				*latch = ""
				continue
			}
			held := physicalBind(key, true, keyDown, mouseDown)
			captureAction := movementOnly && action != config.BindDash && action >= config.BindAttack
			captured := blocked || captureAction || (movementOnly || !allowMouse) && key.Mouse()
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
