package render

import (
	"os"
	"path/filepath"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func finishFrame() {
	if rl.IsKeyPressed(rl.KeyF10) {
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
			im := rl.LoadImageFromScreen()
			if !rl.ExportImage(*im, path) {
				rl.TraceLog(rl.LogWarning, "Cannot save screenshot %s", path)
			}
			rl.UnloadImage(im)
		}
	}
	rl.EndDrawing()
}
