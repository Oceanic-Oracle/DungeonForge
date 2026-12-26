package render

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Bind in the polygon, cast with an aim, step the real server, and draw the
// resulting snapshot with/without the effect. Compare the world view, not HUD.
func TestGuardian46aTrainingCastFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 540, "Guardian arts")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_GUARDIAN46_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	r := New()
	defer r.Close()
	tests := []struct {
		id    p.SkillID
		ticks int
		foe   float32
	}{
		{p.ShieldBash, 4, 1.9}, {p.IronStep, 5, 2.1}, {p.Riposte, 6, 2.4},
		{p.ChainGrasp, 7, 5.7}, {p.Earthsplitter, 12, 3.8}, {p.LastBastion, 20, 3.0},
		{p.IronStep, config.IronEchoTicks + 3, 2.1},
	}
	for mode := 0; mode < 2; mode++ {
		for index, tc := range tests {
			w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Guardian", p.Guardian); err != nil {
				t.Fatal(err)
			}
			h := w.Players[1]
			h.Position = p.Vec2{X: -2.7}
			h.RoomID = "hub"
			origin := h.Position
			aim := h.Position.Add(p.Vec2{X: tc.foe})
			w.Enemies[91] = &simulation.Enemy{ID: 91, Kind: p.SkeletonWarrior, RoomID: "hub", Position: aim, HP: 900, MaxHP: 900, Radius: .4, State: "stunned", StateLeft: 5}
			epoch := w.Snapshot().Training.Epoch
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionTraining, Sequence: 1, Epoch: epoch, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: tc.id}}); err != nil {
				t.Fatal(err)
			}
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionAbility, Sequence: 2, Epoch: epoch, Slot: p.SlotQ, HasAim: true, AimPoint: aim}); err != nil {
				t.Fatal(err)
			}
			for n := 0; n < tc.ticks; n++ {
				w.Step(config.FixedDelta)
			}
			s := w.Snapshot()
			name := string(tc.id)
			if tc.id == p.IronStep && tc.ticks >= config.IronEchoTicks {
				name += "-echo"
				if w.Enemies[91].HP != 860 {
					t.Fatal("missing second cut")
				}
			}
			if len(s.Areas) != 1 || s.Areas[0].Skill != tc.id {
				t.Fatalf("%s absent from real snapshot", tc.id)
			}
			m, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(uint64(mode*10+index+1), m)
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.camera.Target = worldPosition(origin.Add(p.Vec2{X: 1.75}), .66)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 5.0, 7.3))
			r.camera.Fovy = 42
			pixels := func(s p.Snapshot, prefix string) []color.RGBA {
				var out []color.RGBA
				r.Draw(s, 1, aim, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					out = rl.LoadImageColors(im)
					if dir != "" && prefix == "effect" {
						if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("mode-%d_%s.png", mode, name))) {
							t.Fatal("capture")
						}
					}
					rl.UnloadImage(im)
				}, "")
				return out
			}
			base := s
			base.Areas = nil
			before, after := pixels(base, "base"), pixels(s, "effect")
			if len(before) == 0 || len(after) != len(before) {
				t.Fatal("empty viewport")
			}
			changes := 0
			for y := 60; y < 470; y++ {
				for x := 90; x < 790; x++ {
					a, b := before[y*880+x], after[y*880+x]
					if abs32(float32(a.R)-float32(b.R))+abs32(float32(a.G)-float32(b.G))+abs32(float32(a.B)-float32(b.B)) > 48 {
						changes++
					}
				}
			}
			if changes < 300 || len(r.skillLight.quads) == 0 {
				t.Fatalf("%s mode %d hidden (%d pixels)", tc.id, mode, changes)
			}
			t.Logf("%s / %s: %d changed pixels", tc.id, r.Mode(), changes)
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
