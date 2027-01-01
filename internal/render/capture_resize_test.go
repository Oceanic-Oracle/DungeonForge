package render

import (
	"os"
	"runtime"
	"testing"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// GLFW updates the logical window size when requested. Its resize event,
// which updates raylib's viewport/framebuffer, can arrive a poll later.
// Wait before drawing; fixing image dimensions after capture would hide
// clipped or stretched UI. These tests use explicitly non-HiDPI windows.
func resizeCaptureWindow(t *testing.T, width, height int) {
	t.Helper()
	rl.SetWindowSize(width, height)
	deadline := time.Now().Add(2 * time.Second)
	for {
		rl.PollInputEvents()
		if rl.GetScreenWidth() == width && rl.GetScreenHeight() == height &&
			rl.GetRenderWidth() == width && rl.GetRenderHeight() == height {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("resize to %dx%d never reached framebuffer: window %dx%d, render %dx%d, DPI %v",
				width, height, rl.GetScreenWidth(), rl.GetScreenHeight(),
				rl.GetRenderWidth(), rl.GetRenderHeight(), rl.GetWindowScaleDPI())
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCaptureWindowResize(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(320, 180, "Frame resize")
	defer rl.CloseWindow()
	for range 3 {
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			resizeCaptureWindow(t, size[0], size[1])
			rl.BeginDrawing()
			rl.ClearBackground(rl.Blue)
			captureMenuSize(t, "resize", size[0], size[1])
			rl.EndDrawing()
		}
	}
}
