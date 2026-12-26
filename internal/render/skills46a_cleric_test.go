package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Real training bind, server cast, snapshots and both world renderers, not
// standalone effect sprites. Contrast the exact same scene with and without
// its cast area to catch invisible material/dispatch regressions.
func TestCleric46ALiveRender(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 540, "Votive arts")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_CLERIC46_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	r := New()
	defer r.Close()
	for mode := 0; mode < 2; mode++ {
		for i, tc := range []struct {
			id     p.SkillID
			ticks  int
			ignite bool
		}{
			{p.SunNeedle, 4, false}, {p.CenserSweep, 9, false}, {p.PilgrimOil, 16, false},
			{p.JudgmentBell, 10, false}, {p.VotiveThread, 20, false}, {p.SeraphDescent, 19, false},
			{p.PilgrimOil, 8, true},
		} {
			id := tc.id
			name := string(id)
			w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Candle", p.Cleric); err != nil {
				t.Fatal(err)
			}
			epoch := w.Snapshot().Training.Epoch
			h := w.Players[1]
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Sequence: 1, Epoch: epoch, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}}); err != nil {
				t.Fatal(err)
			}
			target := h.Position.Add(p.Vec2{X: 3.3})
			w.Enemies[95] = &simulation.Enemy{ID: 95, Kind: p.SkeletonWarrior, RoomID: h.RoomID, Position: target, Aim: h.Position, HP: 900, MaxHP: 900, Radius: .55, State: "stunned", StateLeft: 5}
			if tc.ignite {
				name += "-flash"
				w.Enemies[95].BurnRemaining = 2
				w.Enemies[95].NextBurn = w.Tick + 30
			}
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionAbility, Sequence: 2, Epoch: epoch, Slot: p.SlotQ, HasAim: true, AimPoint: target}); err != nil {
				t.Fatal(err)
			}
			for n := 0; n < tc.ticks; n++ {
				w.Step(config.FixedDelta)
			}
			s := w.Snapshot()
			if len(s.Areas) == 0 || s.Areas[0].Skill != id {
				t.Fatal(id, "missing snapshot")
			}
			if tc.ignite && s.Areas[0].VolleyCount != 1 {
				t.Fatal("unlit oil")
			}
			m, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(uint64(i+1), m)
			r.UpdateCamera(s, 1, 1)
			look := h.Position.Add(p.Vec2{X: 1.75})
			r.camera.Target = worldPosition(look, .8)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(4.6, 6.6, 8.0))
			r.camera.Fovy = 42
			var pix [2][]byte
			for pass := 0; pass < 2; pass++ {
				check := s
				if pass == 0 {
					check.Areas = nil
				}
				r.Draw(check, 1, target, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					colors := rl.LoadImageColors(im)
					pix[pass] = make([]byte, len(colors)*3)
					for j, c := range colors {
						pix[pass][3*j] = c.R
						pix[pass][3*j+1] = c.G
						pix[pass][3*j+2] = c.B
					}
					if pass == 1 && dir != "" {
						if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%d-%s.png", mode, name))) {
							t.Fatal("capture")
						}
					}
				}, "")
			}
			changed := 0
			for j := 0; j < len(pix[0]); j += 3 {
				if abs32(float32(pix[0][j])-float32(pix[1][j]))+abs32(float32(pix[0][j+1])-float32(pix[1][j+1]))+abs32(float32(pix[0][j+2])-float32(pix[1][j+2])) > 28 {
					changed++
				}
			}
			if changed < 300 || len(r.skillLight.quads) == 0 {
				t.Fatal(id, mode, "invisible effect", changed)
			}
			t.Logf("%s / %s: %d changed pixels", id, r.Mode(), changed)
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
