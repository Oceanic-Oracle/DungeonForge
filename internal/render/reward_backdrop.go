package render

import rl "github.com/gen2brain/raylib-go/raylib"

// Draw directly over the live world. Include the shade in the window fade
// so a nested pause menu never stacks two dark backgrounds.
func (r *Renderer) dimWorld() {
	rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), rl.Fade(ink, min(float32(1), max(float32(0), r.DialogDim))))
}
