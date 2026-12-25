package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Real phase-II training, with only the HP threshold forced. Capture the
// complete first series and rest, then the natural leap and lingering scar
// as separate continuous clips at the live game animation clock.
func TestMorgraveShuttleMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_SHUTTLE_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Morgrave 44l — hunt")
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
	r.distance = 18
	for _, name := range []string{"series", "landing"} {
		if err = os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	interp := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	forced := false
	var start, rest, leap, land uint64
	var seriesFrames, landFrames int
	for i := 0; i < 1800; i++ {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		s.RunID = 1
		k := s.King
		if k == nil {
			continue
		}
		if i >= 40 && !forced {
			w.Enemies[k.ID].HP = .45 * w.Enemies[k.ID].MaxHP
			forced = true
		}
		if k.Action == p.Pounce && start == 0 {
			start = k.Start
		}
		if k.Action == p.Exposed && rest == 0 {
			rest = k.Start
			t.Logf("first rest pass=%d start=%d", k.Pass, k.Start)
		}
		if k.Action == p.KingLeap && leap == 0 {
			leap = k.Start
		}
		if k.LeapImpact != nil && land == 0 {
			land = k.LeapImpact.Contact
			t.Logf("leap pass=%d contact=%d", k.Pass, land)
		}
		if i%2 == 0 {
			now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
			interp.Add(s, now)
			series := start != 0 && (rest == 0 || s.Tick <= rest+config.KingExposed+2)
			landing := leap != 0 && (land == 0 || s.Tick <= land+config.KingLeapImpactTicks+2)
			for f := 0; (series || landing) && f < 4; f++ {
				sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
				sample = interp.KingStunPresentation(sample)
				r.UpdateCamera(sample, 1, 1./60)
				r.Draw(sample, 1, h.Position, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					if series {
						if !rl.ExportImage(*im, fmt.Sprintf("%s/series/morgrave-%04d.png", dir, seriesFrames)) {
							t.Fatal("series export failed")
						}
						seriesFrames++
					}
					if landing {
						if !rl.ExportImage(*im, fmt.Sprintf("%s/landing/morgrave-%04d.png", dir, landFrames)) {
							t.Fatal("landing export failed")
						}
						landFrames++
					}
				}, "")
			}
		}
		if land != 0 && s.Tick >= land+config.KingLeapImpactTicks+3 {
			t.Logf("series %d frames, leap+scar %d frames", seriesFrames, landFrames)
			if rest == 0 {
				t.Fatal("missing full series")
			}
			return
		}
	}
	t.Fatal("missing full sequence", start, rest, leap, land, seriesFrames, landFrames)
}
