package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Diagnostic actual-engine side camera following an approaching boss at
// the authoritative walk speed, with stationary floor lines to expose
// planted-foot sliding. Output frames follow a 60Hz game clock exactly.
func TestMorgraveWalkReview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_MORGRAVE_WALK")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(768, 432, "Morgrave walk")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(0, dungeon.Standard())
	f := protocol.Vec2{X: -1}
	const frames = 60
	for i := 0; i < frames; i++ {
		tick := uint64(120 + i/2)
		offset := float32(i%2) / 60
		x := -config.KingSpeed * float32(i) / 60
		pos := protocol.Vec2{X: x}
		e := protocol.EnemyState{ID: 99, Kind: protocol.Morgrave, Position: pos, Velocity: f.Mul(config.KingSpeed)}
		s := protocol.Snapshot{Tick: tick, FrameOffset: offset, King: &protocol.KingState{ID: e.ID, Direction: f, Action: protocol.Approach, Start: 96, End: 240, Phase: 1}}
		r.camera = rl.Camera3D{Position: v3(x, 2.00, 9), Target: v3(x, 1.15, 0), Up: v3(0, 1, 0), Fovy: 3.20, Projection: rl.CameraOrthographic}
		r.stylized.Update(s, r.camera, r.camera.Target, 1./60)
		r.stylized.setInt("shadowsEnabled", 0)
		rl.BeginDrawing()
		rl.ClearBackground(rgb(0x293443))
		rl.BeginMode3D(r.camera)
		rl.DrawPlane(v3(x, -.018, 0), rl.Vector2{X: 20, Y: 6}, rgb(0x202a36))
		for j := -20; j <= 20; j++ {
			p := float32(j) * .35
			rl.DrawLine3D(v3(p, 0, -1.7), v3(p, 0, 1.7), rgb(0x526576))
		}
		drawKing(r.geometry, e, s, r.stylized)
		s.Enemies = []protocol.EnemyState{e}
		r.kingWake.drawScrape(kingScrapeFrame(s), r.camera)
		rl.EndMode3D()
		rl.DrawRenderBatchActive()
		im := captureFramebuffer()
		ok := rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("walk-%03d.png", i)))
		rl.UnloadImage(im)
		rl.EndDrawing()
		if !ok {
			t.Fatal("walk capture", i)
		}
	}
}
