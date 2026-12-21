package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestThunderFrames(t *testing.T) {
	dir := os.Getenv("THUNDER_FRAMES")
	if dir == "" {
		t.Skip("requires OpenGL")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Thunder")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	layout := dungeon.TrainingLayout(260026)
	// Use party rules on the training layout so both heroes can enter.
	w, err := simulation.NewWorldWithLayout(260026, layout)
	if err != nil {
		t.Fatal(err)
	}
	c := w.Dungeon.Room("thunder").Bounds.Center()
	for i, class := range []p.ClassID{p.Guardian, p.Ranger} {
		id := p.EntityID(i + 1)
		if err = w.AddPlayer(id, string(class), class); err != nil {
			t.Fatal(err)
		}
		w.Players[id].Position = c.Add(p.Vec2{Y: 1})
	}
	w.Step(config.FixedDelta)
	for i, pos := range []p.Vec2{{Y: 1}, {X: -2, Y: -1}} {
		w.Players[p.EntityID(i+1)].Position = c.Add(pos)
	}
	var frames []p.Snapshot
	interp := view.NewInterpolator()
	for w.Tick < 340 {
		for id, hero := range w.Players {
			var move p.Vec2
			if w.Tick >= 141 && w.Tick < 160 {
				move.X = 1
				if id == 2 {
					move.Y = -1
					move.X = 0
				}
			}
			if w.Tick >= 182 && w.Tick < 205 {
				move.Y = -1
				if id == 2 {
					move.Y = 1
				}
			}
			if w.Tick >= 220 && w.Tick < 253 {
				move.X = -1
			}
			if w.Tick >= 262 && w.Tick < 283 {
				move.Y = 1
			}
			if err := w.ApplyInput(id, p.Input{Sequence: uint32(w.Tick), Move: move, Aim: c.Sub(hero.Position)}); err != nil {
				t.Fatal(err)
			}
		}
		w.Step(config.FixedDelta)
		if w.Tick == 140 || w.Tick == 158 || w.Tick == 180 || w.Tick == 238 || w.Tick == 310 {
			t.Log(w.Tick, w.Snapshot().TraitAreas)
			for id, h := range w.Players {
				t.Log(id, h.Position, h.Resources.HP)
			}
		}
		if w.Tick < 110 || w.Tick%2 != 0 {
			continue
		}
		now := time.Unix(0, int64(w.Tick)*int64(time.Second)/30)
		interp.Add(w.Snapshot(), now)
		if w.Tick == 110 {
			continue
		}
		for j := range 2 {
			frames = append(frames, interp.Sample(1, now.Add(time.Duration(j)*time.Second/30)))
		}
	}
	if len(frames[20].TraitAreas) == 0 {
		t.Fatal("no mark")
	}
	t.Log(frames[20].TraitAreas)
	r := New()
	defer r.Close()
	d, err := layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(0, d)
	for _, size := range [][2]int{{1280, 720}, {800, 540}} {
		if os.Getenv("THUNDER_SINGLE") != "" && size[0] != 1280 {
			continue
		}
		rl.SetWindowSize(size[0], size[1])
		for range 2 {
			r.cameraInitialized = false
			for i, s := range frames {
				r.UpdateCamera(s, 1, 1./30)
				r.Draw(s, 1, c, nil, func() {
					rl.DrawRenderBatchActive()
					img := rl.LoadImageFromScreen()
					defer rl.UnloadImage(img)
					if !rl.ExportImage(*img, filepath.Join(dir, fmt.Sprintf("%s-%d-%03d.png", r.Mode(), size[0], i))) {
						t.Fatal(i)
					}
				}, "")
			}
			if os.Getenv("THUNDER_SINGLE") != "" {
				break
			}
			r.ToggleMode("")
		}
	}
}
