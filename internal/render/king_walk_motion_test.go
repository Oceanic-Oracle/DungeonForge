package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A genuine first-phase walking approach at inspection zoom, at
// 60 fps through the real interpolator. A stationary hero waits across the
// training arena so we can inspect several strides before the first attack.
func TestMorgraveWalkMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_WALK_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave walking approach")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	w := morgraveTraining(t)
	r := New()
	defer r.Close()
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 8})
	r.distance = 11
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	n := 0
	var began, end uint64
	for i := 0; i < 450; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		e := w.Enemies[k.ID]
		if k.Action == p.Approach && e.Velocity.Length() > 2.5 && began == 0 {
			began = s.Tick
		}
		if began != 0 && end == 0 && k.Action != p.Approach {
			end = s.Tick
		}
		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			for f := 0; began != 0 && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				r.UpdateCamera(sample, 1, 1./60)
				// Diagnostic tracking camera only; the rendered actor, floor,
				// position, and animation are actual game state at 60 fps.
				for _, enemy := range sample.Enemies {
					if enemy.ID == k.ID {
						r.camera.Target = worldPosition(enemy.Position, .9)
						// Track from the sword side so the cape doesn't hide the point.
						r.camera.Position = rl.Vector3Add(r.camera.Target, v3(-6, 3.6, 3.8))
					}
				}
				r.Draw(sample, 1, h.Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if !rl.ExportImage(*im, fmt.Sprintf("%s/morgrave-%04d.png", dir, n)) {
						t.Fatal("export failed", n)
					}
				}, "")
				n++
			}
		}
		if end != 0 && s.Tick >= end+6 {
			t.Logf("approach %d..%d, %d 60fps frames", began, end, n)
			return
		}
	}
	t.Fatal("missing approach", began, end, n)
}
