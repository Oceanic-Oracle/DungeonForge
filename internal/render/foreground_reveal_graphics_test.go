package render

import (
	"bytes"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Renderer fixture, not a played campaign: a public ordinary Standard room
// with its adjacent thresholds/doors, the same actual colour and shadow
// entry points the game uses. The real campaign replay is also exercised
// separately with retained public input-driven packets.
func TestForegroundRevealGraphicsScope(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Foreground stone visibility")
	defer rl.CloseWindow()
	rl.SetTargetFPS(0)
	r := New()
	defer r.Close()
	savedMotion := motion
	defer func() { motion = savedMotion }()
	motion.reduced, motion.unfocused = true, false
	motion.window, motion.opacity = "", transition{}

	// Keep every GL call on the locked OS thread that owns the context.
	// t.Run uses another goroutine and cannot own this window.
	for range 2 {
		mode := r.Mode()
		func() {
			layout := dungeon.Standard()
			room := layout.Room("warrior")
			// A hero just inside the front wall, away from the closed
			// forward gate opening. The wall is real, not a test cube.
			hero := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: room.ID, Position: p.Vec2{X: -4.7, Y: room.Bounds.Max.Y - .65}}
			snap := p.Snapshot{RunID: 1, Players: []p.PlayerState{hero}, Rooms: []p.RoomState{
				{ID: "start", Visited: true, State: dungeon.RoomCleared},
				{ID: room.ID, Visited: true, State: dungeon.RoomActive},
			}}
			ids := make([]string, 0, len(layout.Doors))
			for id := range layout.Doors {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				d := layout.Doors[id]
				snap.Doors = append(snap.Doors, p.DoorState{ID: id, Position: d.Position, Width: d.Width, Closed: d.Closed})
			}
			r.InstallMap(1, layout)
			r.updateRoomLighting(snap)
			r.prepareScenes(snap)
			r.updateGates(snap.Doors, 1)
			r.UpdateCamera(snap, hero.ID, 1./30)
			if r.stylized != nil {
				r.stylized.Update(snap, r.camera, r.cameraTarget, 0)
			}
			if !r.geometry.foregroundUniforms.valid || r.stylized != nil && !r.stylized.foregroundUniforms.valid {
				t.Fatal("foreground shader not compiled")
			}
			frame := 0
			render := func(s p.Snapshot, local p.PlayerState, suppress bool) ([]byte, foregroundReveal, int, int) {
				if r.stylized != nil {
					// Even when a previous colour pass has a reveal
					// state, the shadow submission remains complete.
					r.stylized.RenderShadows(snap, r.cameraTarget, r.geometry)
					r.stylized.drawCalls = 0
				}
				rl.BeginDrawing()
				rl.ClearBackground(rgb(0x0c0f16))
				rl.BeginMode3D(r.camera)
				r.prepareForegroundReveal(s, local, suppress, 1./30)
				r.lightScene(snap)
				r.drawDungeon(snap)
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				if im == nil || im.Data == nil {
					t.Fatal("framebuffer readback")
				}
				if out := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); out != "" {
					if !rl.ExportImage(*im, filepath.Join(out, fmt.Sprintf("foreground-fixture-%s-%d.png", mode, frame))) {
						t.Fatal("capture fixture")
					}
				}
				frame++
				pixels := append([]byte(nil), unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4)...)
				rl.UnloadImage(im)
				rl.EndMode3D()
				rl.EndDrawing()
				draws, shadows := 0, 0
				if r.stylized != nil {
					draws, shadows = r.stylized.drawCalls, r.stylized.shadowDraws
				}
				return pixels, r.foreground, draws, shadows
			}
			baseline, before, n, sh := render(snap, hero, true)
			revealed, actual, m, shadows := render(snap, hero, false)
			if before.projected || !actual.projected || actual.strength != 1 || n != m || sh != shadows {
				t.Fatal("unexpected projection/pass change", before.projected, actual.projected, actual.strength, n, m, sh, shadows)
			}
			width, height := rl.GetRenderWidth(), rl.GetRenderHeight()
			changed := 0
			for i := 0; i < len(baseline); i += 4 {
				delta := max(abs32(float32(baseline[i])-float32(revealed[i])), abs32(float32(baseline[i+1])-float32(revealed[i+1])), abs32(float32(baseline[i+2])-float32(revealed[i+2])))
				if delta <= 3 {
					continue
				}
				changed++
				x, y := float32((i/4)%width)+.5, float32(height-(i/4)/width)-.5
				dx, dy := (x-actual.mask[0])/actual.mask[2], (y-actual.mask[1])/actual.mask[3]
				if math.Sqrt(float64(dx*dx+dy*dy)) > 1.60 {
					t.Fatal("changed pixel outside the projected local feather", x, y, actual.mask)
				}
			}
			if changed == 0 {
				t.Logf("camera %+v subject %+v mask %v plane %v draws %d shadows %d", r.camera, hero.Position, actual.mask, actual.plane, n, sh)
				t.Fatal("fixture did not exercise a real occluding wall")
			}
			// No uniform bleed into a later colour or shadow pass, even
			// during transit, when the public room state is unvisited, or
			// when the observer leaves the physical room bounds.
			restored, disabled, _, afterShadows := render(snap, hero, true)
			if disabled.projected || afterShadows != sh || !bytes.Equal(baseline, restored) {
				t.Fatal("restoration leaked a colour/shadow mask")
			}
			unvisited := snap
			unvisited.Rooms = append([]p.RoomState(nil), snap.Rooms...)
			unvisited.Rooms[1].Visited = false
			unknown, hidden, _, _ := render(unvisited, hero, false)
			if hidden.projected || !bytes.Equal(baseline, unknown) {
				t.Fatal("unvisited subject enabled foreground mask")
			}
			passage := hero
			passage.Position.Y = room.Bounds.Max.Y + 1
			passage.RoomID = ""
			outside, noRoom, _, _ := render(snap, passage, false)
			if noRoom.projected || !bytes.Equal(baseline, outside) {
				t.Fatal("passage retained a prior room mask")
			}
			r.transit = portalTransit{destination: 1}
			transit, noTransit, _, _ := render(snap, hero, false)
			r.transit = portalTransit{}
			if noTransit.projected || !bytes.Equal(baseline, transit) {
				t.Fatal("portal transit enabled reveal")
			}
			motion.window, motion.opacity = "settings", transition{to: 1}
			window, noWindow, _, _ := render(snap, hero, false)
			motion.window, motion.opacity = "", transition{}
			if noWindow.projected || !bytes.Equal(baseline, window) {
				t.Fatal("input-capturing menu enabled reveal")
			}
			// A live co-op spectator uses the ally position, not the
			// dead local. The frozen opaque fixture is otherwise exact.
			dead := p.PlayerState{ID: 2, Dead: true, RoomID: "start", Position: layout.Room("start").Bounds.Center()}
			spectating := snap
			spectating.Players = []p.PlayerState{dead, hero}
			watched, subject, _, _ := render(spectating, dead, false)
			if !subject.projected || subject.subject != hero.ID || subject.room.ID != hero.RoomID || !bytes.Equal(revealed, watched) {
				t.Fatal("spectator mask did not use the viewed hero")
			}
			uniforms := r.geometry.foregroundUniforms
			if r.stylized != nil {
				uniforms = r.stylized.foregroundUniforms
			}
			if uniforms.payload == nil || uniforms.payload.cut != ([2]float32{}) {
				t.Fatal("foreground colour uniform not restored")
			}
			allocs := testing.AllocsPerRun(40, func() {
				uniforms.prepare(actual)
				uniforms.end(uniforms.begin(actual, true))
			})
			if uniforms.payload.cut != ([2]float32{}) {
				t.Fatal("foreground uniform benchmark leaked")
			}
			t.Logf("%d changed pixels, all local; draws %d, original shadows %d; mask prepare/begin/end allocations %.2f (native binding included)", changed, n, sh, allocs)
		}()
		r.ToggleMode("")
	}
}
