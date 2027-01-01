package render

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestManualShadowsOverride(t *testing.T) {
	for _, saved := range []bool{false, true} {
		m := Menu{Settings: config.DefaultClientSettings()}
		m.Settings.Shadows3D = saved
		if m.Shadows3DEnabled() != saved {
			t.Fatal("profile ignored")
		}
		for _, forced := range []bool{true, false} {
			m.ForcedShadows3D = &forced
			if m.Shadows3DEnabled() != forced || m.Settings.Shadows3D != saved {
				t.Fatal("command line altered saved preference")
			}
		}
	}
}

// Use raylib input events and the actual settings renderer. A disabled control
// must remain inert in voxel and when the command line overrides the profile.
func TestManualShadowSettingsFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable)
	rl.InitWindow(800, 540, "DungeonForge shadow settings")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	savedMotion := motion
	motion = uiMotion{}
	defer func() { motion = savedMotion }()
	defer CloseUI()
	if out := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); out != "" {
		if err := os.MkdirAll(out, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		resizeCaptureWindow(t, size[0], size[1])
		for _, lang := range []string{"ru", "en"} {
			SetLanguage(lang)
			m := Menu{Settings: config.DefaultClientSettings(), options: true}
			m.Settings.Language = lang
			rows := make(map[[32]byte]string)
			x, y := int32(size[0]/2), int32(size[1]/2)
			frame := func(tag string, px int32) {
				t.Helper()
				rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
				rl.PollInputEvents()
				if px != 0 {
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{px, y - 94}})
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
					if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
						t.Fatal("missing native click")
					}
				}
				if px == 0 {
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{4, 4}})
				}
				// Raylib input is real; a zero presentation clock makes UI
				// hover/selection transitions settle for comparable captures.
				m.BeginUIFrame(time.Time{}, true)
				rl.BeginDrawing()
				rl.ClearBackground(ink)
				m.drawFront("")
				if tag != "" {
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					if im == nil || im.Data == nil {
						t.Fatal("empty settings frame")
					}
					if int(im.Width) != size[0] || int(im.Height) != size[1] {
						rl.UnloadImage(im)
						t.Fatal("incorrect capture size", tag)
					}
					// Hash only the actual shadow control. Five variants in each
					// language must not pass with blank or identical screenshots.
					buttonPixels := make([]byte, 0, 187*34*3)
					for py := y - 110; py < y-110+34; py++ {
						for px := x + 39; px < x+226; px++ {
							c := rl.GetImageColor(*im, px, py)
							buttonPixels = append(buttonPixels, c.R, c.G, c.B)
						}
					}
					sum := sha256.Sum256(buttonPixels)
					if old, duplicate := rows[sum]; duplicate {
						rl.UnloadImage(im)
						t.Fatalf("%s and %s painted identical shadow controls", old, tag)
					}
					rows[sum] = tag
					ok := true
					if path := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); path != "" {
						ok = rl.ExportImage(*im, filepath.Join(path, fmt.Sprintf("shadows-%s-%d-%s.png", lang, size[0], tag)))
					}
					rl.UnloadImage(im)
					if !ok {
						t.Fatal("export failed", tag)
					}
				}
				rl.EndDrawing()
			}
			shadow, vox, three := x+130, x-10, x-88
			frame("default", 0)
			frame("", shadow)
			if m.Settings.Shadows3D || m.Settings.Renderer != "3d" {
				t.Fatal("3D OFF click lost", size, lang)
			}
			frame("off", 0)
			frame("", vox)
			frame("voxel", 0)
			frame("", shadow)
			if m.Settings.Shadows3D || m.Settings.Renderer != "voxel" {
				t.Fatal("voxel click changed preference", size, lang)
			}
			frame("", three)
			frame("", shadow)
			if !m.Settings.Shadows3D || m.Settings.Renderer != "3d" {
				t.Fatal("3D ON click lost", size, lang)
			}
			for _, forced := range []bool{false, true} {
				m.ForcedShadows3D = &forced
				m.Settings.Shadows3D = !forced
				frame(fmt.Sprintf("cli-%t", forced), 0)
				frame("", shadow)
				if m.Settings.Shadows3D == forced || m.Shadows3DEnabled() != forced {
					t.Fatal("CLI lock changed profile", forced)
				}
			}
		}
	}
}

// Compare settled toggled renders with independently initialized ON/OFF
// scenes, at two different positions so an accidentally retained stale
// shadow atlas cannot pass. Read both scene color and actual depth data.
func TestManualShadowAtlasFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(448, 252, "DungeonForge toggle shadow atlas")
	defer rl.CloseWindow()
	color := rl.LoadRenderTexture(448, 252)
	defer rl.UnloadRenderTexture(color)
	depth := rl.LoadRenderTexture(shadowMapSize, shadowMapSize)
	defer rl.UnloadRenderTexture(depth)
	read := rl.LoadShaderFromMemory("", bankDepthCaptureFS)
	defer rl.UnloadShader(read)
	if !rl.IsShaderValid(read) {
		t.Fatal("missing depth readback shader")
	}
	newScene := func(disabled bool) *Renderer {
		r := New(Options{Renderer: "3d", DisableShadows: disabled, AssetRoot: "../../assets/stylized"})
		if r.ActorLoadError() != nil {
			t.Fatal(r.ActorLoadError())
		}
		r.InstallMap(1, dungeon.Standard())
		return r
	}
	on := newScene(false)
	defer on.Close()
	off := newScene(true)
	defer off.Close()
	flip := newScene(true)
	defer flip.Close()
	s := flip.stylized
	rig := s.cryptActors["guardian"]
	if rig == nil || s.shadowTarget.ID != 0 || s.shadowAttempted || off.stylized.shadowTarget.ID != 0 {
		t.Fatal("disabled launch allocated or lacked rig")
	}
	room := on.dungeon.AllRooms()[0]
	at := room.Bounds.Center()
	frame := func(r *Renderer, i int) ([32]byte, [32]byte) {
		target := worldPosition(at, .9)
		target.X += float32(i) * .27
		camera := rl.NewCamera3D(rl.Vector3Add(target, v3(4, 4, 7.2)), target, v3(0, 1, 0), 43, rl.CameraPerspective)
		h := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: room.ID, Position: at.Add(p.Vec2{X: float32(i) * .6, Y: 1}), Aim: p.Vec2{Y: 1}, Resources: p.Resources{HP: 100, MaxHP: 100}}
		snap := p.Snapshot{RunID: 1, Tick: 100, Players: []p.PlayerState{h}, Rooms: []p.RoomState{{ID: room.ID, Visited: true}}}
		r.camera, r.cameraTarget = camera, target
		r.updateRoomLighting(snap)
		r.prepareScenes(snap)
		r.effects.update(snap)
		r.effects.fire = &r.flames
		var dh [32]byte
		if sk := r.stylized; sk != nil {
			sk.effects = &r.effects
			sk.time = 1
			sk.Update(snap, camera, target, 0)
			sk.RenderShadows(snap, target, r.geometry)
			if sk.shadowsEnabled {
				rl.BeginTextureMode(depth)
				rl.ClearBackground(rl.Black)
				rl.DisableColorBlend()
				rl.BeginShaderMode(read)
				rl.DrawTexture(sk.shadowTarget.Depth, 0, 0, rl.White)
				rl.EndShaderMode()
				rl.EnableColorBlend()
				rl.EndTextureMode()
				dh = bankTextureHash(t, depth.Texture)
				if sk.shadowDraws == 0 {
					t.Fatal("missing directional submissions")
				}
			} else if sk.shadowDraws != 0 {
				t.Fatal("disabled pass still drew", sk.shadowDraws)
			}
		}
		rl.BeginTextureMode(color)
		rl.ClearBackground(rgb(0x12141a))
		rl.BeginMode3D(camera)
		r.lightScene(snap)
		r.drawDungeon(snap)
		r.drawEntities(snap)
		rl.EndMode3D()
		rl.EndTextureMode()
		return bankTextureHash(t, color.Texture), dh
	}
	var targetID, depthID, shaderID uint32
	lastDepth := [32]byte{}
	for i := 0; i < 4; i++ {
		// Different renderers take turns on the same GL context; each enabled
		// reference therefore performs its own production depth binding.
		rt, rd := frame(on, i)
		rf, _ := frame(off, i)
		if rt == rf || rd == lastDepth {
			t.Fatal("unrepresentative reference", i)
		}
		lastDepth = rd
		flip.SetShadows3D(true)
		flip.SetShadows3D(true) // idempotent
		a, b := frame(flip, i)
		if a != rt || b != rd {
			t.Fatalf("ON after switch %d: different color/depth", i)
		}
		if i == 0 {
			targetID, depthID, shaderID = s.shadowTarget.ID, s.shadowTarget.Depth.ID, s.depthShader.ID
		}
		flip.SetShadows3D(false)
		flip.SetShadows3D(false)
		a, b = frame(flip, i)
		if a != rf || b != ([32]byte{}) {
			t.Fatal("OFF after switch differs from disabled launch", i)
		}
		if s.cryptActors["guardian"] != rig || s.shadowTarget.ID != targetID || s.shadowTarget.Depth.ID != depthID || s.depthShader.ID != shaderID {
			t.Fatal("resources or actor reloaded", i)
		}
	}
	flip.ToggleMode("../../assets/stylized")
	voxel, _ := frame(flip, 3)
	flip.SetShadows3D(true)
	if actual, _ := frame(flip, 3); actual != voxel {
		t.Fatal("parked shadow preference affected voxel pixels")
	}
	if flip.stylized != nil || flip.parked3D != s || s.shadowsEnabled {
		t.Fatal("voxel touched parked scene")
	}
	flip.ToggleMode("../../assets/stylized")
	a, b := frame(flip, 3)
	want, shade := frame(on, 3)
	if flip.stylized != s || s.shadowTarget.ID != targetID || a != want || b != shade {
		t.Fatal("parked scene did not restore requested current shadow")
	}

	// Unsupported shaders must not trigger repeated allocation attempts when
	// the player toggles back on, nor silently claim a working shadow map.
	unavailable := &StylizedScene{}
	for range 3 {
		unavailable.setShadowsEnabled(true)
		unavailable.setShadowsEnabled(false)
	}
	if !unavailable.shadowAttempted || unavailable.shadowsEnabled || unavailable.shadowTarget.ID != 0 {
		t.Fatal("unsupported shader did not stay safely disabled")
	}
}
