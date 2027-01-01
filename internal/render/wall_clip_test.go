package render

import (
	"bytes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"runtime"
	"testing"
	"unsafe"
)

func TestWallClipKeepsEdgesAndShear(t *testing.T) {
	b := rl.BoundingBox{Min: v3(-.5, -.5, -.5), Max: v3(.5, .5, .5)}
	c := wallClip{bounds: b, view: rl.MatrixIdentity(), projection: rl.MatrixIdentity(), enabled: true}
	for _, x := range []float32{0, 1.4999, 1.5, 1.50001} {
		if c.outside(rl.MatrixTranslate(x, 0, 0)) {
			t.Fatalf("culled edge %g", x)
		}
	}
	for _, at := range []point3{v3(2, 0, 0), v3(-2, 0, 0), v3(0, 2, 0), v3(0, -2, 0)} {
		if !c.outside(rl.MatrixTranslate(at.X, at.Y, at.Z)) {
			t.Fatal("failed to cull", at)
		}
	}
	// A diagonal shear can bring an otherwise offscreen corner back in.
	m := rl.MatrixTranslate(2, 0, 0)
	m.M8 = 2
	if c.outside(m) {
		t.Fatal("culled sheared bay across the viewport edge")
	}
	// Don't infer invisibility if corners occupy different outside planes.
	if c.outside(rl.MatrixScale(7, 7, 1)) {
		t.Fatal("large box spans the viewport")
	}
}
func TestWallClipColorMatchesUnculled(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(480, 270, "Visible masonry")
	defer rl.CloseWindow()
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Atlas", p.Guardian); err != nil {
		t.Fatal(err)
	}
	var room *dungeon.Room
	for _, candidate := range w.Dungeon.Rooms {
		if candidate.Role == dungeon.RoleCombat && len(candidate.Waves) > 0 {
			room = candidate
			break
		}
	}
	if room == nil {
		t.Fatal("no horde room")
	}
	for _, edge := range w.Dungeon.Neighbors(room.ID) {
		prev := w.Dungeon.Room(edge.To)
		prev.Visited = true
		prev.State = dungeon.RoomCleared
	}
	w.Players[1].Position = room.Bounds.Center()
	for range 45 {
		w.Step(config.FixedDelta)
	}
	snap := w.Snapshot()
	snap.RunID = 1
	if len(snap.Enemies) == 0 {
		t.Fatal("no living horde")
	}
	pub, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r := New()
	defer r.Close()
	if err = r.ActorLoadError(); err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, pub)
	r.AddSnapshot(snap)
	r.updateRoomLighting(snap)
	r.prepareScenes(snap)
	r.updateGates(snap.Doors, 1)
	s := r.stylized
	bounds := s.world.wallBounds
	at := room.Bounds.Center()
	var saved int
	for i := range 18 {
		// Pan across a room and rotate while zooming through the near, normal
		// and far views. Same camera, snapshot, light and GPU target in each pair.
		a := float64(i) * math.Pi / 9
		target := v3(at.X+3*float32(math.Sin(a)), 0, at.Y+2*float32(math.Cos(a)))
		dist := []float32{7, 18, 31}[i%3]
		eye := rl.Vector3Add(target, v3(dist*float32(math.Sin(a)), dist, dist*float32(math.Cos(a))))
		camera := rl.NewCamera3D(eye, target, v3(0, 1, 0), 44, rl.CameraPerspective)
		r.camera, r.cameraTarget = camera, target
		s.Update(snap, camera, target, 0)
		render := func(box rl.BoundingBox) ([]byte, int, int) {
			s.world.wallBounds = box
			s.RenderShadows(snap, target, r.geometry)
			s.drawCalls = 0
			rl.BeginDrawing()
			rl.ClearBackground(rgb(0x0c0f16))
			rl.BeginMode3D(camera)
			r.lightScene(snap)
			r.drawDungeon(snap)
			rl.EndMode3D()
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			if im == nil || im.Data == nil {
				t.Fatal("framebuffer readback")
			}
			pix := append([]byte(nil), unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4)...)
			rl.UnloadImage(im)
			rl.EndDrawing()
			return pix, s.drawCalls, s.shadowDraws
		}
		original, n, originalShadows := render(rl.BoundingBox{})
		actual, m, shadows := render(bounds)
		if !bytes.Equal(original, actual) {
			t.Fatalf("camera %d: changed visible masonry (%d vs %d draws)", i, n, m)
		}
		if m > n || shadows == 0 || shadows != originalShadows {
			t.Fatalf("unexpected pass changes: %d %d", n, m)
		}
		saved += n - m
	}
	if saved == 0 {
		t.Fatal("did not exercise any hidden wall")
	}
	t.Logf("18 frozen shaded framebuffers identical; %d wall submissions avoided", saved)
}
