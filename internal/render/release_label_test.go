package render

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Compare the real home menu's corner with the independently rendered current
// release string on the same backdrop. A stale literal, displaced/clipped
// label, unreadably small text, translated label or missing glyph cannot pass
// simply by producing a valid screenshot.
func TestReleaseLabelFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "DungeonForge release label")
	defer rl.CloseWindow()
	rl.SetWindowMinSize(800, 540)
	defer LoadUIFont()()
	defer CloseUI()
	defer SetLanguage("en")
	if !rl.IsTextureValid(uiFont.Texture) {
		t.Fatal("missing UI font")
	}
	settings := config.DefaultClientSettings()
	settings.ReducedMotion = true
	m := Menu{Settings: settings}

	corner := func(w, h int, file string) []byte {
		t.Helper()
		rl.DrawRenderBatchActive()
		img := captureFramebuffer()
		if img == nil || img.Data == nil {
			t.Fatal("missing framebuffer")
		}
		defer rl.UnloadImage(img)
		if int(img.Width) != w || int(img.Height) != h {
			t.Fatalf("framebuffer %dx%d; expected %dx%d", img.Width, img.Height, w, h)
		}
		if file != "" {
			if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if !rl.ExportImage(*img, filepath.Join(dir, file+".png")) {
					t.Fatal(file)
				}
			}
		}
		data := unsafe.Slice((*byte)(img.Data), w*h*4)
		buf := make([]byte, 0, 180*68*3)
		for y := h - 68; y < h; y++ {
			for x := w - 180; x < w; x++ {
				i := (y*w + x) * 4
				buf = append(buf, data[i:i+3]...)
			}
		}
		return buf
	}
	check := func(lang, mode string, w, h int) {
		t.Helper()
		m.Settings.Language = lang
		SetLanguage(lang)
		if (lang == "ru") != (Text("Language") == "Язык") {
			t.Fatalf("language %s failed", lang)
		}
		m.BeginUIFrame(time.Now(), true)
		rl.BeginDrawing()
		m.drawFront("")
		finishUI()
		label := fmt.Sprintf("release-label-%s-%s-%dx%d", lang, mode, w, h)
		got := corner(w, h, label)
		rl.EndDrawing()
		rl.BeginDrawing()
		backdrop(int32(w), int32(h))
		bare := corner(w, h, "")
		// The intended placement is a 24 px right and 20 px bottom margin.
		drawText(config.GameVersion, int32(w)-24-textWidth(config.GameVersion, 20), int32(h)-40, 20, mist)
		expected := corner(w, h, "")
		rl.EndDrawing()
		n := 0
		for i := 0; i < len(expected); i += 3 {
			if !bytes.Equal(bare[i:i+3], expected[i:i+3]) {
				n++
			}
		}
		if n < 50 {
			t.Fatalf("%s: label must be visible against backdrop: %d pixels", label, n)
		}
		if !bytes.Equal(got, expected) {
			t.Fatalf("%s: home menu corner differs from %q at the intended margins", label, config.GameVersion)
		}
		t.Logf("%s: actual %s label matched at intended margins; %d non-background pixels", label, config.GameVersion, n)
	}
	// Same native window for all resizes. Cover shrinking after monitor-sized
	// display as well so a stale framebuffer/old right edge cannot pass.
	for _, lang := range []string{"ru", "en"} {
		for i, vp := range [][2]int{{800, 540}, {1280, 720}, {800, 540}} {
			resizeCaptureWindow(t, vp[0], vp[1])
			check(lang, [...]string{"minimum", "wide", "shrunk"}[i], vp[0], vp[1])
		}
		monitor := rl.GetCurrentMonitor()
		w, h := rl.GetMonitorWidth(monitor), rl.GetMonitorHeight(monitor)
		resizeCaptureWindow(t, w, h)
		rl.ToggleFullscreen()
		rl.PollInputEvents()
		if !rl.IsWindowFullscreen() {
			t.Fatal("exclusive fullscreen unavailable")
		}
		if rl.GetScreenWidth() != w || rl.GetScreenHeight() != h || rl.GetRenderWidth() != w || rl.GetRenderHeight() != h {
			t.Fatalf("fullscreen %dx%d, render %dx%d; expected %dx%d", rl.GetScreenWidth(), rl.GetScreenHeight(), rl.GetRenderWidth(), rl.GetRenderHeight(), w, h)
		}
		check(lang, "fullscreen", w, h)
		rl.ToggleFullscreen()
		if rl.IsWindowFullscreen() {
			t.Fatal("failed to leave fullscreen")
		}
		resizeCaptureWindow(t, 800, 540)
		check(lang, "restored", 800, 540)
	}
}
