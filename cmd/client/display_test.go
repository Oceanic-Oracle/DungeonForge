package main

import (
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestBorderlessWindow(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "DungeonForge display test")
	defer rl.CloseWindow()
	rl.SetWindowMinSize(800, 540)
	var w displayWindow
	for _, width := range []int{800, 876} {
		rl.SetWindowSize(width, 540)
		rl.PollInputEvents()
		before := rl.GetWindowPosition()
		monitor := rl.GetCurrentMonitor()
		origin := rl.GetMonitorPosition(monitor)
		mw, mh := rl.GetMonitorWidth(monitor), rl.GetMonitorHeight(monitor)
		for range 2 {
			w.apply(config.DisplayBorderless)
			rl.PollInputEvents()
			if rl.IsWindowFullscreen() || rl.IsWindowState(rl.FlagWindowTopmost) || !rl.IsWindowState(rl.FlagWindowUndecorated) || rl.IsWindowState(rl.FlagWindowResizable) {
				t.Fatal("expected a non-floating borderless window")
			}
			if rl.GetWindowPosition() != origin || rl.GetScreenWidth() != mw || rl.GetScreenHeight() != mh {
				t.Fatalf("borderless %dx%d at %v, want %dx%d at %v", rl.GetScreenWidth(), rl.GetScreenHeight(), rl.GetWindowPosition(), mw, mh, origin)
			}
		}
		w.apply(config.DisplayWindowed)
		rl.PollInputEvents()
		if !rl.IsWindowState(rl.FlagWindowResizable) || rl.IsWindowState(rl.FlagWindowUndecorated) ||
			rl.GetWindowPosition() != before || rl.GetScreenWidth() != width || rl.GetScreenHeight() != 540 {
			t.Fatalf("restored %dx%d at %v, want %dx540 at %v", rl.GetScreenWidth(), rl.GetScreenHeight(), rl.GetWindowPosition(), width, before)
		}
	}
}
