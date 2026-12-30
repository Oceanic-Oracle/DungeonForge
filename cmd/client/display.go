package main

import (
	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Keep the restored client area across switches between both monitor-sized
// modes. In particular, never save a maximized rectangle as the normal size.
type displayWindow struct {
	mode          config.DisplayMode
	position      rl.Vector2
	width, height int
	maximized     bool
}

func (w *displayWindow) apply(mode config.DisplayMode) {
	if w.mode == mode {
		return
	}
	monitor := rl.GetCurrentMonitor()
	if w.mode == config.DisplayWindowed {
		w.maximized = rl.IsWindowMaximized()
		if w.maximized {
			rl.RestoreWindow()
		}
		w.position = rl.GetWindowPosition()
		w.width, w.height = rl.GetScreenWidth(), rl.GetScreenHeight()
	} else if w.mode == config.DisplayFullscreen {
		rl.ToggleFullscreen()
	}

	if mode == config.DisplayWindowed {
		rl.ClearWindowState(rl.FlagWindowUndecorated)
		rl.SetWindowState(rl.FlagWindowResizable)
		rl.SetWindowSize(w.width, w.height)
		rl.SetWindowPosition(int(w.position.X), int(w.position.Y))
		if w.maximized {
			rl.MaximizeWindow()
		}
	} else {
		// raylib's ToggleBorderlessWindowed also sets GLFW_FLOATING. Use
		// normal z-order so another application can cover the entire game.
		rl.ClearWindowState(rl.FlagWindowResizable)
		rl.SetWindowState(rl.FlagWindowUndecorated)
		origin := rl.GetMonitorPosition(monitor)
		rl.SetWindowPosition(int(origin.X), int(origin.Y))
		rl.SetWindowSize(rl.GetMonitorWidth(monitor), rl.GetMonitorHeight(monitor))
		if mode == config.DisplayFullscreen {
			// Enter exclusive mode at the desktop resolution, not the
			// potentially much smaller size of the restored window.
			rl.ToggleFullscreen()
		}
	}
	w.mode = mode
}
