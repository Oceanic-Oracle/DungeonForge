package render

import (
	"fmt"
	"image/color"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (r *Renderer) drawDebug(snapshot protocol.Snapshot) {
	x := int32(rl.GetScreenWidth()) - 285
	rl.DrawRectangle(x-10, 70, 275, 150, color.RGBA{R: 8, G: 11, B: 16, A: 225})
	drawText(fmt.Sprintf(Text("DEBUG  renderer=%s"), r.mode), x, 78, 17, white)
	drawText(fmt.Sprintf(Text("FPS %d  frame %.2f ms"), rl.GetFPS(), rl.GetFrameTime()*1000), x, 102, 16, white)
	drawText(fmt.Sprintf(Text("entities P%d E%d projectile%d"), len(snapshot.Players), len(snapshot.Enemies), len(snapshot.Projectiles)), x, 124, 16, white)
	if r.stylized == nil {
		drawText(Text("GPU meshes: shared primitives"), x, 146, 16, white)
		return
	}
	drawText(fmt.Sprintf(Text("draw calls %d (shadow %d)"), r.stylized.drawCalls, r.stylized.shadowDraws), x, 146, 16, white)
	drawText(fmt.Sprintf(Text("particles %d/%d  models %d"), r.stylized.ActiveParticles(), len(r.stylized.particles), len(r.stylized.models)), x, 168, 16, white)
	drawText(fmt.Sprintf(Text("shadow map %t  torches %d"), r.stylized.shadowsEnabled, r.stylized.litTorches), x, 190, 16, white)
}
