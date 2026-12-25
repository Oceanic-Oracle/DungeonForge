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

// Record the new phase-one attack from the real training encounter, through
// the same 15 Hz snapshot interpolation and renderer as the actual client.
func TestMorgraveBashMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_BASH_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave 44j")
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
	r.distance = 11
	h := w.Players[1]
	h.Position = w.Dungeon.Room("king").Bounds.Center().Add(p.Vec2{Y: 3})
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	n := 0
	var begins, contact uint64
	hp := h.Resources.HP
	for i := 0; i < 1800; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			t.Fatal("fight ended", w.Tick)
		}
		if k.Action == p.KingBash && begins == 0 {
			begins = k.Start
			hp = h.Resources.HP
		}
		if k.Action == p.Recover && k.LastAction == p.KingBash && contact == 0 {
			contact = k.Contact
			t.Logf("bash start %d, contact %d, HP %.1f -> %.1f", begins, contact, hp, h.Resources.HP)
		}
		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			for f := 0; begins != 0 && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				r.UpdateCamera(sample, 1, 1.0/60)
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
		if contact != 0 && s.Tick >= contact+config.KingBashRecovery+10 {
			t.Logf("%d 60fps frames", n)
			return
		}
	}
	t.Fatal("missing bash and recovery", n, begins, contact)
}
