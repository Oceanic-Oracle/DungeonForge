package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Opt-in actual-driver timing and screenshots. Use identical authoritative
// rare-upgrade casts and camera for the baseline and the candidate. The
// standalone pass isolates trail cost; the screenshot uses full client Draw.
func TestClericWakeFrameCost(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_DASH_COST")
	if dir == "" {
		t.Skip("requires GL timing opt-in and capture dir")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(960, 540, "Cleric dash")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	rl.SetTargetFPS(0)
	w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	id := p.EntityID(1)
	if err := w.AddPlayer(id, "Cleric", p.Cleric); err != nil {
		t.Fatal(err)
	}
	for i, dir := range []p.Vec2{{X: 1, Y: .52}, {X: .56, Y: .9}, {X: 1, Y: -.38}} {
		h := w.Players[id]
		h.DashCooldown = 0
		h.Resources.Mana = h.Resources.MaxMana
		h.Position = dir.Normalize().Mul(-2)
		h.Aim = dir.Normalize()
		h.Upgrades[p.Upgrade{Ability: p.Dash, Rarity: "Rare"}] = true
		if err := w.ApplyAction(id, p.Action{Kind: p.ActionDash, Sequence: uint32(i + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	for range 9 {
		w.Step(1. / 30)
	}
	scene := w.Snapshot()
	if len(scene.Areas) != 3 {
		t.Fatalf("expected 3 burns after cast, got %d", len(scene.Areas))
	}
	r := New(Options{Renderer: "3d", AssetRoot: "../../assets/stylized"})
	defer r.Close()
	r.InstallMap(0, w.Dungeon)
	for range 2 {
		r.UpdateCamera(scene, 1, 1)
		for _, count := range []int{0, 1, 3} {
			s := scene
			s.Areas = scene.Areas[:count]
			name := fmt.Sprintf("%s-%d", r.Mode(), count)
			r.Draw(s, 1, s.Players[0].Aim, nil, func() {
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				defer rl.UnloadImage(im)
				if !rl.ExportImage(*im, filepath.Join(dir, name+".png")) {
					t.Fatal("export failed", name)
				}
			}, "")
			// For this timed pass there are no models, shadows or UI. Identical
			// presents and framebuffer fences at count=0 measure fixed driver cost.
			draw := func(i int) {
				s.FrameOffset = float32(i%20) / 60
				rl.BeginDrawing()
				rl.ClearBackground(rl.Black)
				rl.BeginMode3D(r.camera)
				r.drawSkills(s)
				rl.EndMode3D()
				rl.EndDrawing()
			}
			fence := func() { im := captureFramebuffer(); rl.UnloadImage(im) }
			for i := range 5 {
				draw(i)
			}
			fence()
			ms := make([]float64, 5)
			for j := range ms {
				t0 := time.Now()
				for i := range 18 {
					draw(i)
				}
				fence()
				ms[j] = float64(time.Since(t0)) / float64(time.Millisecond) / 18
			}
			sort.Float64s(ms)
			t.Logf("isolated pass %s: median %.3f ms (5 x 18 frames; %.3f..%.3f)", name, ms[2], ms[0], ms[4])
		}
		r.ToggleMode("../../assets/stylized")
	}
}
