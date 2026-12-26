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

// Cast with the regular server action -> 15 Hz snapshots -> 60 Hz render
// sampler -> the client's full Draw entry. Include a real Ranger decoy and
// the Cleric's instant blink in addition to all three normal dodges.
func TestDash48MovingFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 450, "Dash QA")
	defer rl.CloseWindow()
	defer CloseUI()
	defer LoadUIFont()()
	dir := os.Getenv("DUNGEONFORGE_DASH_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		func() {
			w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
			if err != nil {
				t.Fatal(err)
			}
			for n, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
				id := p.EntityID(n + 1)
				if err = w.AddPlayer(id, string(cl), cl); err != nil {
					t.Fatal(err)
				}
				w.Players[id].Position = p.Vec2{X: -2, Y: -5 + float32(n)*2.65}
			}
			w.Players[2].Upgrades[p.Upgrade{Ability: p.Dash, Rarity: "Legendary"}] = true
			r := New(Options{Renderer: string(mode), DisableShadows: true})
			defer r.Close()
			d, err := w.Dungeon.Public().Install()
			if err != nil {
				t.Fatal(err)
			}
			r.InstallMap(1, d)
			start := time.Unix(100, 0)
			var active, blink, rest bool
			var vmax int
			for i := 0; i <= 26; i++ {
				if i == 5 || i == 17 {
					for id, h := range w.Players {
						if i == 17 && id != 3 {
							continue
						}
						h.Aim = p.Vec2{X: 1}
						if i == 17 {
							h.Upgrades[p.Upgrade{Ability: p.Dash, Rarity: "Legendary"}] = true
							h.DashCooldown = 0
							h.Aim = p.Vec2{X: -1}
						}
						if err = w.ApplyAction(id, p.Action{Kind: p.ActionDash, Sequence: uint32(i)}); err != nil {
							t.Fatal(err)
						}
					}
				}
				if i > 0 {
					w.Step(config.FixedDelta)
				}
				if i%2 != 0 {
					continue
				}
				now := start.Add(time.Duration(i) * time.Second / 30)
				wire := w.Snapshot()
				r.interpolation.Add(wire, now)
				for k := 0; k < 4; k++ {
					s := r.interpolation.Sample(1, now.Add(time.Duration(k)*time.Second/60))
					r.UpdateCamera(s, 1, 1./60)
					r.camera.Target = v3(0, .82, -2.35)
					r.camera.Position = rl.Vector3Add(r.camera.Target, v3(2.4, 6.6, 8.5))
					r.camera.Fovy = 42
					r.Draw(s, 1, p.Vec2{X: 2}, nil, func() {
						if dir != "" && (i == 6 && (k == 1 || k == 3) || i == 8 && k == 2 || i == 18 && k == 2) {
							rl.DrawRenderBatchActive()
							im := captureFramebuffer()
							if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("dash-%s-%02d-%d.png", mode, i, k))) {
								t.Error("capture")
							}
							rl.UnloadImage(im)
						}
					}, "")
					if i == 6 && k == 2 {
						if r.dashWake.mesh.VaoID == 0 {
							t.Fatal("missing GPU wake on render thread")
						}
						active = true
						if len(s.Ghosts) != 1 || r.dashWake.count != 3*336 {
							t.Errorf("missing live dash/decoy: ghosts %d vertices %d", len(s.Ghosts), r.dashWake.count)
						}
						for _, h := range s.Players {
							var gait *groundWalk
							if r.stylized != nil {
								gait = &r.stylized.actorPoses[h.ID].walk
							} else {
								gait = r.geometry.walks[h.ID]
							}
							if gait == nil || gait.dash.weight < .7 || gait.dash.dir.X < .99 {
								t.Errorf("%v no push-off: %+v", h.Class, gait)
							}
						}
					}
					if i == 18 && k == 2 {
						blink = true
						if r.dashWake.count != 192 {
							t.Errorf("blink has traveling wake: %d", r.dashWake.count)
						}
					}
					if i == 16 && k == 3 {
						rest = true
						if r.dashWake.count != 0 {
							t.Errorf("late wake %d", r.dashWake.count)
						}
					}
					vmax = max(vmax, r.dashWake.count)
				}
			}
			if !active || !blink || !rest {
				t.Fatal("missing phases")
			}
			t.Logf("3 dashes & decoy, blink, release; peak %d batched vertices", vmax)
		}()
	}
}

// A clipped enemy evade has the same body-relative wake as a hero but a
// separate neutral palette. Check the real vertex coordinates, not its clock.
func TestDash48BlockedEnemyWakeVertices(t *testing.T) {
	route := view.Route(p.DashEffect{From: p.Vec2{}, To: p.Vec2{X: .88}})
	ink := dashColors("")
	if ink == dashColors(p.Cleric) {
		t.Fatal("hostile uses hero color")
	}
	var b kingWakeFX
	b.storage()
	cam := rl.Camera3D{Position: v3(0, 7, 10), Target: v3(0, 0, 0)}
	for _, travel := range []float32{0, .20, .43, .70, .88} {
		b.count = 0
		fold := dashStroke{.07, 2.25, -.13, .77, .32, .54, .15, ink.shadow}
		appendDashStroke(&b, route, travel, .04, 1, cam, fold)
		if (travel == 0) != (b.count == 0) {
			t.Fatal("wrong wake for clipped distance", travel, b.count)
		}
		for j := 0; j < b.count; j++ {
			x := b.xyz[3*j]
			if x < -.00001 || x > travel+.00001 {
				t.Fatalf("vertex %.3f outside actual travelled [0,%.3f] m", x, travel)
			}
		}
	}
}
