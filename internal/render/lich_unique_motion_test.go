package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A continuous 60 FPS recording of actual training commands, server ticks,
// buffered snapshots and the default perspective, rather than a scripted
// pose or invented ability snapshot. The hero is immortal only to permit
// recording all the way through each ability.
func TestLichUniqueMotionPreview(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_LICH_UNIQUE_MOTION")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and export path")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "DungeonForge — Lich motion")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	SetLanguage("ru")
	for _, scene := range []struct {
		phase int
		name  string
	}{{1, "glide-grasp"}, {3, "thread"}} {
		path := filepath.Join(dir, scene.name)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
		if err != nil {
			t.Fatal(err)
		}
		w.EnableTraining("off")
		if err = w.AddPlayer(1, "Ariadne", p.Guardian); err != nil {
			t.Fatal(err)
		}
		for _, action := range []p.Action{{Kind: p.ActionTraining, Epoch: 1, Sequence: 1, Command: "immortal"}, {Kind: p.ActionTraining, Epoch: 1, Sequence: 2, Command: "lich", Choice: scene.phase}} {
			if err = w.ApplyAction(1, action); err != nil {
				t.Fatal(err)
			}
		}
		r := New()
		d, err := w.Dungeon.Public().Install()
		if err != nil {
			t.Fatal(err)
		}
		r.InstallMap(1, d)
		r.Run.Mode, r.Run.Seed = "training", 15
		r.distance = 20
		h := w.Players[1]
		mid := w.Dungeon.Room("lich").Bounds.Center()
		interp := view.NewInterpolator()
		epoch := time.Unix(100, 0)
		var start, finish uint64
		count := 0
		for n := 0; n < 2400; n++ {
			previous := w.Snapshot()
			target := mid
			if previous.Lich != nil {
				for _, e := range previous.Enemies {
					if e.ID == previous.Lich.ID && !e.Dead {
						target = e.Position
						break
					}
				}
			}
			gap := target.Sub(h.Position)
			move := p.Vec2{}
			if gap.Length() > 4.6 {
				move = gap.Normalize()
			} else if gap.Length() < 2.4 {
				move = gap.Normalize().Mul(-1)
			}
			if err = w.ApplyInput(1, p.Input{Epoch: previous.Training.Epoch, Sequence: uint32(n + 1), Move: move, Aim: gap.Normalize()}); err != nil {
				t.Fatal(err)
			}
			w.Step(config.FixedDelta)
			s := w.Snapshot()
			s.RunID = 1
			l := s.Lich
			if l == nil {
				continue
			}
			if scene.phase == 1 && start == 0 && l.Action == p.LichGlide {
				start = l.Start
			}
			if scene.phase == 1 && start != 0 && finish == 0 && l.Hand != nil {
				finish = l.Hand.End + 12
			}
			if scene.phase == 3 && start == 0 && l.Thread != nil {
				start = l.Thread.Start
				finish = l.Thread.End + 9
			}
			if n%2 == 0 {
				now := epoch.Add(time.Duration(float64(s.Tick) * float64(time.Second) / float64(p.TickRate)))
				interp.Add(s, now)
				if start == 0 {
					continue
				}
				for f := 0; f < 4; f++ {
					sample := interp.Sample(1, now.Add(time.Duration(f)*time.Second/60))
					r.UpdateCamera(sample, 1, 1./60)
					r.Draw(sample, 1, h.Position, nil, func() {
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						if !rl.ExportImage(*im, fmt.Sprintf("%s/frame-%04d.png", path, count)) {
							t.Fatal("motion export failed")
						}
						count++
					}, "")
				}
			}
			if finish > 0 && s.Tick >= finish+2 {
				break
			}
			if start > 0 && s.Tick-start > 260 {
				t.Fatalf("%s capture timeout: tick=%d, start=%d, finish=%d", scene.name, s.Tick, start, finish)
			}
		}
		r.Close()
		if start == 0 || finish == 0 || count < 45 {
			t.Fatalf("%s incomplete recording: start=%d finish=%d frames=%d", scene.name, start, finish, count)
		}
		t.Logf("%s: %d frames at 60 FPS; server start=%d finish=%d", scene.name, count, start, finish)
	}
}
