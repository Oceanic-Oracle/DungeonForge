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

// Real training fight; only set the HP threshold. Capture the preparation,
// whole cry and animation transition on the normal interpolated game clock.
func TestMorgraveRoarMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_ROAR_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave 44k — transformation")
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
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	r.distance = 16
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	n := 0
	var began, contact, run uint64
	forced := false
	for i := 0; i < 800; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		if i >= 30 && !forced {
			w.Enemies[k.ID].HP = .49 * w.Enemies[k.ID].MaxHP
			forced = true
		}
		if k.Action == p.Roar && began == 0 {
			began = k.Start
		}
		if k.Action == p.Recover && k.LastAction == p.Roar && contact == 0 {
			contact = k.Contact
			t.Logf("cry contact %d, recovery end %d", contact, k.End)
		}
		if k.Action == p.Pounce && run == 0 {
			run = s.Tick
		}
		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			for f := 0; began != 0 && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				sample = interp.KingStunPresentation(sample)
				r.UpdateCamera(sample, 1, 1./60)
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
		if run != 0 && s.Tick >= run+3 {
			t.Logf("prepare %d, contact %d, first dash %d, %d 60fps frames", began, contact, run, n)
			return
		}
	}
	t.Fatal("missing roar, pickup, or start of hunt", began, contact, run, n)
}
