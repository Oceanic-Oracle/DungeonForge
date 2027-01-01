package render

import (
	"dungeonforge/internal/config"
	"os"
	"path/filepath"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// raylib 5.5 can apply monitor DPI to the readback even for a non-HiDPI
// window. OpenGL reads from (0,0) and raylib flips the rows, so the real
// framebuffer occupies the lower left of the returned image.
func captureFramebuffer() *rl.Image {
	im := rl.LoadImageFromScreen()
	w, h := int32(rl.GetRenderWidth()), int32(rl.GetRenderHeight())
	if im != nil && im.Data != nil && w > 0 && h > 0 &&
		im.Width >= w && im.Height >= h && (im.Width != w || im.Height != h) {
		rl.ImageCrop(im, rl.NewRectangle(0, float32(im.Height-h), float32(w), float32(h)))
	}
	return im
}

func finishFrame() {
	finishUI()
	if motion.rearming {
		// A narrow edge notice, not an interactive modal. The world keeps
		// running; simply releasing the held controls restores input.
		x := int32(rl.GetScreenWidth() / 2)
		label := altarText("Release keys and buttons", "Отпустите клавиши и кнопки")
		const size = int32(14)
		width := min(textWidth(label, size)+18, int32(rl.GetScreenWidth())-16)
		// Use the very top margin: hero title starts at y15, map panel at
		// y16 and boss text at y14. Do not cover those interactive/HUD rows.
		rl.DrawRectangle(x-width/2, 0, width, 14, ink)
		rl.DrawRectangle(x-width/2, 13, width, 1, gold)
		rewardLine(label, x, -1, width-8, size, gold)
	}
	if BindPressed(config.BindScreenshot, false) {
		dir := "screenshots"
		// The client is also commonly launched with bin as its working directory.
		if cwd, err := os.Getwd(); err == nil && filepath.Base(cwd) == "bin" {
			if _, err := os.Stat(filepath.Join("..", "go.mod")); err == nil {
				dir = filepath.Join("..", dir)
			}
		}
		path := filepath.Join(dir, time.Now().Format("2006-01-02_15-04-05.000")+".png")
		if err := os.MkdirAll(dir, 0755); err != nil {
			rl.TraceLog(rl.LogWarning, "Screenshot folder: %v", err)
		} else {
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			if !rl.ExportImage(*im, path) {
				rl.TraceLog(rl.LogWarning, "Cannot save screenshot %s", path)
			}
			rl.UnloadImage(im)
		}
	}
	bindingCaptureSuppress = false
	rl.EndDrawing()
}
