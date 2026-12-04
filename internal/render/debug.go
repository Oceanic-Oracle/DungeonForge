package render

import (
	"fmt"
	"image/color"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) drawDebug(snapshot protocol.Snapshot) {
	x := int32(rl.GetScreenWidth()) - 285
	rl.DrawRectangle(x-10, 12, 275, 150, color.RGBA{R: 8, G: 11, B: 16, A: 225})
	rl.DrawText(fmt.Sprintf("DEBUG  renderer=%s", r.mode), x, 20, 17, white)
	rl.DrawText(fmt.Sprintf("FPS %d  frame %.2f ms", rl.GetFPS(), rl.GetFrameTime()*1000), x, 44, 16, white)
	rl.DrawText(fmt.Sprintf("entities P%d E%d projectile%d", len(snapshot.Players), len(snapshot.Enemies), len(snapshot.Projectiles)), x, 66, 16, white)
	if r.stylized == nil {
		rl.DrawText("GPU meshes: shared primitives", x, 88, 16, white)
		return
	}
	rl.DrawText(fmt.Sprintf("draw calls %d (shadow %d)", r.stylized.drawCalls, r.stylized.shadowDraws), x, 88, 16, white)
	rl.DrawText(fmt.Sprintf("particles %d/%d  models %d", r.stylized.ActiveParticles(), len(r.stylized.particles), len(r.stylized.models)), x, 110, 16, white)
	rl.DrawText(fmt.Sprintf("shadow map %t  torches 4 max", r.stylized.shadowsEnabled), x, 132, 16, white)
}
