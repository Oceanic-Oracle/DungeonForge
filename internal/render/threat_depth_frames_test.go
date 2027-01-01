package render

import (
	"bytes"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Render the actual three hostile shapes through their normal world-space
// draw paths both with and without a piece of opaque foreground geometry.
func TestThreatDepthAndRemoval49B(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Threat occlusion")
	defer rl.CloseWindow()
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			if err := r.ActorLoadError(); err != nil {
				t.Fatal(err)
			}
			d := dungeon.Standard()
			r.InstallMap(1, d)
			room := d.Room("warrior")
			center := room.Bounds.Center()
			s := p.Snapshot{Tick: 128, SwarmTick: 128, RunID: 1, Players: []p.PlayerState{{ID: 1, RoomID: room.ID, Class: p.Guardian, Position: center}}, Rooms: []p.RoomState{{ID: room.ID, Visited: true}}}
			r.updateRoomLighting(s)
			r.UpdateCamera(s, 1, 1./30)
			if r.stylized != nil {
				r.stylized.Update(s, r.camera, r.cameraTarget, 0)
			}
			frame := func(q *p.ProjectileState, wall bool) []byte {
				rl.BeginDrawing()
				rl.ClearBackground(rgb(0x10141b))
				rl.BeginMode3D(r.camera)
				if wall {
					rl.DrawCube(rl.Vector3Lerp(worldPosition(center, 1), r.camera.Position, .30), 5, 7, 5, rgb(0x393c44))
					rl.DrawRenderBatchActive()
				}
				packet := s
				if q != nil {
					packet.Projectiles = []p.ProjectileState{*q}
				}
				r.drawViewedEntities(p.Snapshot{Tick: packet.Tick, SwarmTick: packet.SwarmTick, Projectiles: packet.Projectiles}, 0)
				r.drawLichEffects(packet)
				rl.EndMode3D()
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				defer rl.UnloadImage(im)
				pix := bytes.Clone(unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4))
				rl.EndDrawing()
				return pix
			}
			for _, k := range []p.ProjectileKind{p.Arrow, p.SoulSickle, p.LichBolt} {
				q := p.ProjectileState{ID: 33, Kind: k, Hostile: true, Position: center, SpawnPosition: center.Add(p.Vec2{X: -2}), Velocity: p.Vec2{X: 15}, Height: 1.04, Radius: .18, Life: config.SickleLife - .18}
				clear := frame(nil, false)
				visible := frame(&q, false)
				hidden := frame(&q, true)
				if bytes.Equal(clear, visible) {
					t.Fatal(mode, k, "missing visible attack")
				}
				if !bytes.Equal(hidden, frame(nil, true)) {
					t.Fatal(mode, k, "attack cue through opaque geometry")
				}
				if !bytes.Equal(clear, frame(nil, false)) {
					t.Fatal(mode, k, "stale projectile after removal")
				}
				n := 0
				for j := 0; j < len(clear); j += 4 {
					if !bytes.Equal(clear[j:j+3], visible[j:j+3]) {
						n++
					}
				}
				t.Logf("%s %s visible %d changed pixels; wall and removal byte-exact", mode, k, n)
			}
		}()
	}
}
