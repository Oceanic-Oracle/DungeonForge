package render

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Compare a normally retiring renderer with the former cache lifetime. Both
// receive identical, fixed-clock poses; observe actual color and shadow pixels.
func TestActorRetirementFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(448, 252, "Actor lifetime and interpolation")
	defer rl.CloseWindow()
	image := rl.LoadRenderTexture(448, 252)
	defer rl.UnloadRenderTexture(image)
	depth := rl.LoadRenderTexture(shadowMapSize, shadowMapSize)
	defer rl.UnloadRenderTexture(depth)
	read := rl.LoadShaderFromMemory("", bankDepthCaptureFS)
	defer rl.UnloadShader(read)
	if !rl.IsShaderValid(read) {
		t.Fatal("failed to create depth readback shader")
	}
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			ref := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer ref.Close()
			got := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer got.Close()
			for _, r := range []*Renderer{ref, got} {
				r.InstallMap(1, dungeon.Standard())
			}
			room := ref.dungeon.AllRooms()[0]
			at := room.Bounds.Center()
			target := worldPosition(at, .9)
			camera := rl.NewCamera3D(rl.Vector3Add(target, v3(4, 4, 7.2)), target, v3(0, 1, 0), 43, rl.CameraPerspective)
			colors, depths := map[[32]byte]bool{}, map[[32]byte]bool{}
			for i := 0; i < 12; i++ {
				tick := uint64(20 + 2*i)
				hero := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: room.ID, Position: at.Add(p.Vec2{X: -.3 + float32(i)*.07, Y: 1}), Velocity: p.Vec2{X: 1}, Aim: p.Vec2{Y: 1}, Resources: p.Resources{HP: 100, MaxHP: 100}}
				ally := hero
				ally.ID = 2
				ally.Class = p.Cleric
				ally.Position = at.Add(p.Vec2{X: -1.6})
				if i >= 3 && i <= 5 {
					ally.Position.X += 50
				}
				snap := p.Snapshot{RunID: 1, Tick: tick, Players: []p.PlayerState{hero, ally}, Rooms: []p.RoomState{{ID: room.ID, Visited: true}}}
				ghost := hero
				ghost.ID = 77
				ghost.Class = p.Ranger
				// A moving voxel summon uses wall-clock bobbing. Keep this archer
				// stationary for reproducible paired pixels; the party and enemies move.
				ghost.Velocity = p.Vec2{}
				ghost.Position = at.Add(p.Vec2{X: -1, Y: 1.75})
				if i < 4 {
					snap.Ghosts = []p.PlayerState{ghost}
				}
				for n, k := range []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonCleric} {
					if n == 1 && i >= 6 {
						continue
					}
					e := p.EnemyState{ID: p.EntityID(20 + n), RoomID: room.ID, Kind: k, Position: at.Add(p.Vec2{X: float32(n)*1.12 - .8, Y: -.9 + float32(i%3)*.07}), Aim: at.Add(p.Vec2{X: .8, Y: 1}), HP: 80, MaxHP: 80, Velocity: p.Vec2{X: .6}}
					if n == 1 && i >= 3 {
						e.Dead = true
						e.HP = 0
						e.Velocity = p.Vec2{}
					}
					if n == 2 && i%4 == 0 {
						// The voxel healing glow pulses from wall time. Compare its
						// ranged pose, and the 3D rig's fixed-clock healing motion.
						e.State = "shoot"
						if mode == "3d" {
							e.State = "heal"
						}
						e.Velocity = p.Vec2{}
					}
					snap.Enemies = append(snap.Enemies, e)
				}
				ref.interpolation.Add(snap, time.Now())
				got.AddSnapshot(snap)
				render := func(r *Renderer) (color, shade [32]byte) {
					s := r.interpolation.Sample(1, time.Now().Add(time.Second))
					r.camera, r.cameraTarget = camera, target
					r.updateRoomLighting(s)
					r.prepareScenes(s)
					r.updateGates(s.Doors, 1.0/30)
					r.effects.update(s)
					r.effects.fire = &r.flames
					if sk := r.stylized; sk != nil {
						sk.effects = &r.effects
						sk.time = float32(i) / 15
						sk.Update(s, camera, target, 0)
						sk.RenderShadows(s, target, r.geometry)
						rl.BeginTextureMode(depth)
						rl.ClearBackground(rl.Black)
						rl.DisableColorBlend()
						rl.BeginShaderMode(read)
						rl.DrawTexture(sk.shadowTarget.Depth, 0, 0, rl.White)
						rl.EndShaderMode()
						rl.EnableColorBlend()
						rl.EndTextureMode()
						shade = bankTextureHash(t, depth.Texture)
					}
					rl.BeginTextureMode(image)
					rl.ClearBackground(rgb(0x12141a))
					rl.BeginMode3D(camera)
					r.lightScene(s)
					r.drawDungeon(s)
					r.drawEntities(s)
					r.drawSkills(s)
					rl.EndMode3D()
					rl.EndTextureMode()
					color = bankTextureHash(t, image.Texture)
					return
				}
				a, b := render(ref)
				x, y := render(got)
				if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); i == 7 && dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					capture := rl.LoadImageFromTexture(image.Texture)
					if capture == nil || capture.Data == nil {
						t.Fatal("empty color target")
					}
					rl.ImageFlipVertical(capture)
					ok := rl.ExportImage(*capture, filepath.Join(dir, "retired-poses-"+mode+".png"))
					rl.UnloadImage(capture)
					if !ok {
						t.Fatal("could not write color frame")
					}
				}
				if x != a || y != b {
					t.Fatalf("%s frame %d: changed color/depth %x/%x vs %x/%x", mode, i, x, y, a, b)
				}
				colors[x] = true
				depths[y] = true
				if i == 7 && got.stylized != nil && (got.stylized.actorPoses[21] != nil || got.stylized.actorPoses[77] != nil || ref.stylized.actorPoses[21] == nil || ref.stylized.actorPoses[77] == nil || got.stylized.actorPoses[2] == nil) {
					t.Fatal("paired image did not exercise retired/returning actors")
				}
			}
			if len(colors) < 8 || mode == "3d" && len(depths) < 8 {
				t.Fatalf("%s inactive frames: color=%d depth=%d", mode, len(colors), len(depths))
			}
			if mode == "3d" {
				t.Logf("3D: 12 identical color and shadow pairs; %d distinct color and %d distinct depth frames", len(colors), len(depths))
			} else {
				t.Logf("voxel: 12 identical color pairs; %d distinct frames (no shadow target)", len(colors))
			}
		}()
	}
}
