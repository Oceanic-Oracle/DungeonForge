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

// Cast through the same training commands as the game, then draw the real
// network snapshot. Compare the central playfield with the skill hidden.
func TestRanger46aTrainingCastFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(880, 540, "Falconry")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_RANGER46_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	r := New()
	defer r.Close()
	for mode := 0; mode < 2; mode++ {
		for i, tc := range []struct {
			id    p.SkillID
			tick  int
			stage string
		}{
			{p.HareTurn, 1, "countershot"}, {p.Flintskip, 1, "ricochet"}, {p.Wallpin, 1, "impact"},
			{p.Flintskip, 6, "bounce"}, {p.Wallpin, 5, "burst"},
			{p.QuarryBell, 10, "marked"}, {p.FletchingWind, 12, "curtain"},
			{p.FletchingWind, 5, "caught"}, {p.RoyalFalcon, 7, "outbound"}, {p.RoyalFalcon, 19, "return"},
			{p.PowerShot, 4, "flight"}, {p.PowerShot, 7, "impact"}, {p.PowerShot, 9, "splash"},
		} {
			w, err := simulation.NewWorldWithLayout(p.TrainingSeed, dungeon.TrainingLayout(p.TrainingSeed))
			if err != nil {
				t.Fatal(err)
			}
			w.EnableTraining("off")
			if err = w.AddPlayer(1, "Falconer", p.Ranger); err != nil {
				t.Fatal(err)
			}
			h := w.Players[1]
			h.Position = p.Vec2{X: -2.3}
			h.RoomID = "hub"
			origin := h.Position
			aim := origin.Add(p.Vec2{X: 5.5})
			foe := func(id p.EntityID, loc p.Vec2) {
				w.Enemies[id] = &simulation.Enemy{ID: id, Kind: p.SkeletonWarrior, RoomID: "hub", Position: loc, Aim: origin, HP: 900, MaxHP: 900, Radius: .48, State: "stunned", StateLeft: 5}
			}
			foe(91, aim)
			if tc.id == p.Flintskip {
				foe(92, aim.Add(p.Vec2{X: -1.25, Y: -2.4}))
			}
			epoch := w.Snapshot().Training.Epoch
			send := func(a p.Action) {
				a.Epoch = epoch
				a.Sequence = h.LastActionSequence + 1
				if err := w.ApplyAction(1, a); err != nil {
					t.Fatal(err)
				}
			}
			send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: tc.id}})
			if tc.stage == "caught" || tc.stage == "splash" {
				send(p.Action{Kind: p.ActionTraining, Command: "toggle", Upgrade: p.Upgrade{Ability: tc.id, Rarity: "Legendary"}})
			}
			send(p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: aim})
			if tc.stage == "return" {
				h.Position.Y += 1.2
			}
			for n := 0; n < tc.tick; n++ {
				if tc.stage == "caught" && n == tc.tick-2 {
					loc := origin.Add(p.Vec2{X: 2.22, Y: -.5})
					w.Projectiles[96] = &simulation.Projectile{ID: 96, OwnerID: 91, Kind: p.Arrow, Hostile: true, Position: loc, SpawnPosition: loc, Velocity: p.Vec2{X: -16}, Life: 1, Damage: 9, Height: 1, Radius: .1}
				}
				w.Step(config.FixedDelta)
			}
			s := w.Snapshot()
			if tc.stage == "flight" {
				if len(s.Projectiles) != 1 || s.Projectiles[0].Kind != p.PowerArrow || len(s.Areas) != 0 {
					t.Fatal("expected a power arrow in flight", s.Projectiles, s.Areas)
				}
			} else if len(s.Areas) != 1 || s.Areas[0].Owner != 1 || s.Areas[0].Skill != tc.id {
				t.Fatal(tc, "authoritative snapshot missing")
			}
			if tc.stage == "caught" && len(s.Areas[0].Path) != 4 || tc.stage == "return" && s.Areas[0].VolleyCount != 2 {
				t.Fatal(tc, "incorrect ability stage", s.Areas[0])
			}
			m, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(uint64(mode*10+i+1), m)
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.camera.Target = worldPosition(origin.Add(p.Vec2{X: 2.5}), .8)
			r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 6.0, 9.3))
			r.camera.Fovy = 42
			capture := func(state p.Snapshot, save bool) []color.RGBA {
				var pixels []color.RGBA
				r.Draw(state, 1, aim, nil, func() {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					if im == nil || im.Data == nil {
						t.Fatal("empty framebuffer")
					}
					defer rl.UnloadImage(im)
					pixels = rl.LoadImageColors(im)
					if save && dir != "" && !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("%d-%s-%s.png", mode, tc.id, tc.stage))) {
						t.Fatal("capture")
					}
				}, "")
				return pixels
			}
			base := s
			base.Areas = nil
			if tc.stage == "flight" {
				base.Projectiles = nil
			}
			before := capture(base, false)
			after := capture(s, true)
			if len(before) != 880*540 || len(after) != len(before) {
				t.Fatal("unexpected capture size")
			}
			changes := 0
			for y := 105; y < 410; y++ {
				for x := 100; x < 815; x++ {
					j := y*880 + x
					a, b := before[j], after[j]
					if abs32(float32(a.R)-float32(b.R))+abs32(float32(a.G)-float32(b.G))+abs32(float32(a.B)-float32(b.B)) > 44 {
						changes++
					}
				}
			}
			rl.UnloadImageColors(before)
			rl.UnloadImageColors(after)
			if changes < 300 || len(r.skillLight.quads) == 0 {
				t.Fatalf("%s / %s / %s: effect not visible (%d px)", tc.id, tc.stage, r.Mode(), changes)
			}
			t.Logf("%s / %s / %s: %d changed playfield pixels", tc.id, tc.stage, r.Mode(), changes)
		}
		if mode == 0 {
			r.ToggleMode("")
		}
	}
}
