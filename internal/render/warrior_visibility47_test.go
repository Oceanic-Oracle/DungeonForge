package render

import (
	"fmt"
	"os"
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

// Every other field in the actor state (including the current PhaseTick)
// comes from a real server simulation. Only the test encounter formation
// and hero invulnerability are arranged to observe repeated attacks.
func warriorVisibilityTape47(t *testing.T) (samples []p.Snapshot) {
	t.Helper()
	w := simulation.NewWorld(42)
	if err := w.AddPlayer(1, "Still", p.Ranger); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	room := w.Dungeon.Room("hall")
	center := room.Bounds.Center()
	w.Dungeon.Props = nil
	room.Spawns = []dungeon.Spawn{{Kind: p.SkeletonWarrior, Position: center}}
	h.Position, h.RoomID = center.Add(p.Vec2{Y: 3.2}), room.ID
	h.InvulnerableUntil = 60
	for range 250 {
		w.Step(config.FixedDelta)
		s := w.Snapshot()
		if len(s.Enemies) != 1 || s.Enemies[0].Kind != p.SkeletonWarrior || s.Enemies[0].Dead {
			t.Fatalf("living warrior missing from real server snapshot at %d: %+v", s.Tick, s.Enemies)
		}
		samples = append(samples, s)
	}
	return samples
}

func TestWarrior47AttackNeverEmergesUnderFloor(t *testing.T) {
	samples := warriorVisibilityTape47(t)
	observed := map[string]bool{}
	interp := view.NewInterpolator()
	origin := time.Unix(1, 0)
	// Test every authoritative tick plus interpolated half-frames across
	// each change to windup, contact, or recovery. A newly stamped attack
	// used to incorrectly move the actor -1.68m below ground.
	for _, s := range samples {
		e := s.Enemies[0]
		observed[e.State] = true
		if height := summonHeight(e, s.Tick); height != 0 {
			t.Fatalf("live %s age %d sank %.3fm", e.State, s.Tick-e.PhaseTick, height)
		}
		at := origin.Add(time.Duration(s.Tick) * (time.Second / p.TickRate))
		interp.Add(s, at)
		for _, fraction := range []float64{0, .5, 1} {
			out := interp.Sample(1, at.Add(time.Duration(float64(time.Second/p.TickRate)*fraction)))
			if height := summonHeight(out.Enemies[0], out.Tick); height != 0 {
				t.Fatalf("interpolated living warrior sank %.3fm at %d/%f", height, out.Tick, fraction)
			}
		}
	}
	for _, attack := range []string{"lunge", "stun_attack", "attack", "recover"} {
		if !observed[attack] {
			t.Fatalf("real trace never exercised %q: %v", attack, observed)
		}
	}
}

func TestWarrior47OnlyEmergingHasSummonHeight(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher} {
		for _, start := range []uint64{0, 100} {
			e := p.EnemyState{Kind: kind, State: p.Emerging, PhaseTick: start}
			first, mid, last := summonHeight(e, start), summonHeight(e, start+7), summonHeight(e, start+config.HordeRise)
			if first >= -1.6 || mid <= first || mid >= 0 || last != 0 {
				t.Fatalf("real summon rise was lost: %.3f, %.3f, %.3f", first, mid, last)
			}
			for _, state := range []string{"move", "attack", "stun_attack", "lunge", "recover", "stunned", "dead"} {
				e.State = state
				if summonHeight(e, start) != 0 {
					t.Fatal("non-emergence state sang below floor", state)
				}
			}
			e.State, e.Dead = p.Emerging, true
			if summonHeight(e, start) != 0 {
				t.Fatal("corpse began emerging")
			}
		}
	}
}

// Use opaque ground and camera-space pixel comparison. No UI, particles
// or healthbar can masquerade as an alive actor in this offscreen check.
func TestWarrior47VisibleThroughRealAttackFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(320, 256, "Warrior visible during attack")
	defer rl.CloseWindow()
	samples := warriorVisibilityTape47(t)
	target := rl.LoadRenderTexture(320, 256)
	defer rl.UnloadRenderTexture(target)
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		{
			r := New(Options{Renderer: string(mode), DisableShadows: true})
			defer r.Close()
			r.InstallMap(1, dungeon.Standard())
			idlePixels, minLive, frames := 0, 320*256, 0
			for i, s := range samples {
				e := s.Enemies[0]
				age := s.Tick - e.PhaseTick
				// Every third simulation tick around each real committed
				// attack; also sample the exact tick that starts windup.
				if i != 0 && age != 0 && (i%3 != 0 || age > 30) {
					continue
				}
				if frames >= 60 {
					break
				}
				s.Players, s.Hits, s.Dashes, s.Projectiles = nil, nil, nil, nil
				s.SwarmTick = float64(s.Tick)
				camera := rl.NewCamera3D(worldPosition(e.Position.Add(p.Vec2{X: 2.6, Y: 4}), 2.45), worldPosition(e.Position, .9), v3(0, 1, 0), 37, rl.CameraPerspective)
				r.camera = camera
				r.updateRoomLighting(s)
				r.effects.update(s)
				if r.stylized != nil {
					r.stylized.effects = &r.effects
					r.stylized.time = float32(s.Tick) / p.TickRate
					r.stylized.Update(s, camera, camera.Target, 0)
				}
				draw := func(actor bool) []uint32 {
					rl.BeginTextureMode(target)
					rl.ClearBackground(rgb(0x263344))
					rl.BeginMode3D(camera)
					// The same physical floor occludes any accidentally
					// underground geometry in both rendering paths.
					rl.DrawCube(worldPosition(e.Position, -.11), 12, .22, 12, rgb(0x4c4945))
					if actor {
						r.drawEntities(s)
					}
					rl.EndMode3D()
					rl.EndTextureMode()
					im := rl.LoadImageFromTexture(target.Texture)
					if im == nil {
						t.Fatal("unable to read offscreen frame")
					}
					defer rl.UnloadImage(im)
					pixels := rl.LoadImageColors(im)
					defer rl.UnloadImageColors(pixels)
					out := make([]uint32, len(pixels))
					for k, px := range pixels {
						out[k] = uint32(px.R)<<16 | uint32(px.G)<<8 | uint32(px.B)
					}
					return out
				}
				empty, actor := draw(false), draw(true)
				count := 0
				for k, px := range actor {
					if px != empty[k] {
						count++
					}
				}
				if i == 0 {
					idlePixels = count
				}
				if idlePixels < 400 || count < idlePixels/3 {
					t.Errorf("%s %s tick %d age %d: visible pixels=%d idle=%d", mode, e.State, s.Tick, age, count, idlePixels)
					break
				}
				minLive = min(minLive, count)
				frames++
				if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" && age == 0 && (e.State == "lunge" || e.State == "stun_attack" || e.State == "attack") {
					_ = os.MkdirAll(dir, 0755)
					image := rl.LoadImageFromTexture(target.Texture)
					rl.ImageFlipVertical(image)
					rl.ExportImage(*image, fmt.Sprintf("%s/warrior-%s-%s-%d.png", dir, mode, e.State, s.Tick))
					rl.UnloadImage(image)
				}
			}
			if frames < 20 {
				t.Error("not enough sampled frames", mode, frames)
			}
			t.Logf("%s: %d real server snapshots, min %d actor pixels vs %d at spawn", mode, frames, minLive, idlePixels)
		}
	}
}
