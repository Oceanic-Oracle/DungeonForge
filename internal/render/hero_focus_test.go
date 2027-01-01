package render

import (
	"bytes"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestHeroFocusTarget(t *testing.T) {
	a, b, c := p.PlayerState{ID: 1}, p.PlayerState{ID: 2}, p.PlayerState{ID: 3}
	s := p.Snapshot{Players: []p.PlayerState{a, b, c}}
	if focusTarget(s, a) != 1 || focusTarget(s, p.PlayerState{}) != 0 {
		t.Fatal("local identity")
	}
	a.Dead = true
	s.Players[0] = a
	if focusTarget(s, a) != 2 {
		t.Fatal("spectator target")
	}
	s.Players[1].Dead = true
	if focusTarget(s, a) != 3 {
		t.Fatal("next living target")
	}
	s.Defeat = true
	if focusTarget(s, a) != 0 {
		t.Fatal("lit a fallen hero")
	}
	b.Decoy = true
	if focusTarget(s, b) != 0 {
		t.Fatal("lit a decoy")
	}
}

// Back-to-back reads of a settled real GL scene isolate the new cue from
// animated torchlight/UI. Compare with the normal, UNFOCUSED actors in place.
func TestHeroFocusDepthAndScope(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Local hero scope")
	defer rl.CloseWindow()
	for _, mode := range []string{"3d", "voxel"} {
		func() {
			r := New(Options{Renderer: mode, AssetRoot: "../../assets/stylized"})
			defer r.Close()
			o := r.ActorLoadError()
			if o != nil {
				t.Fatal(o)
			}
			m := dungeon.Standard()
			r.InstallMap(1, m)
			room := m.Room("warrior")
			at := room.Bounds.Center()
			h := p.PlayerState{ID: 1, Class: p.Guardian, RoomID: room.ID, Position: at, Aim: p.Vec2{X: .46, Y: 1}}
			ally := h
			ally.ID = 2
			ally.Class = p.Ranger
			ally.Position.X += 4.2
			s := p.Snapshot{Tick: 128, SwarmTick: 128, RunID: 1, Players: []p.PlayerState{h, ally}, Rooms: []p.RoomState{{ID: room.ID, Visited: true}}}
			r.updateRoomLighting(s)
			r.prepareScenes(s)
			r.effects.update(s)
			r.effects.fire = &r.flames
			r.UpdateCamera(s, h.ID, 1./30)
			u := &r.geometry.focusUniform
			if r.stylized != nil {
				r.stylized.effects = &r.effects
				r.stylized.Update(s, r.camera, r.cameraTarget, 0)
				r.stylized.RenderShadows(s, r.cameraTarget, r.geometry)
				u = &r.stylized.focusUniform
			}
			if u.loc < 0 {
				t.Fatal("actual focus shader unavailable", mode)
			}
			frame := func(id p.EntityID, wall bool) []byte {
				rl.BeginDrawing()
				rl.ClearBackground(rgb(0x10141b))
				rl.BeginMode3D(r.camera)
				if wall {
					rl.DrawCube(rl.Vector3Lerp(worldPosition(at, 1), r.camera.Position, .30), 5, 7, 5, rgb(0x393c44))
				}
				r.drawViewedEntities(s, id)
				rl.EndMode3D()
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				defer rl.UnloadImage(im)
				pix := bytes.Clone(unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4))
				rl.EndDrawing()
				return pix
			}
			frame(0, false)
			orig := frame(0, false)
			focused := frame(1, false)
			if bytes.Equal(orig, focused) || !bytes.Equal(orig, frame(9999, false)) || !bytes.Equal(orig, frame(0, false)) {
				t.Fatal(mode, "missing local cue or persistent shader state")
			}
			if !bytes.Equal(frame(0, true), frame(1, true)) {
				t.Fatal(mode, "cue through opaque geometry")
			}
			loc := u.loc
			u.loc = -1
			clasp := frame(1, false)
			u.loc = loc
			foot := rl.GetWorldToScreen(worldPosition(at, .07), r.camera)
			head := rl.GetWorldToScreen(worldPosition(at, 2.1), r.camera)
			counts := [2]int{}
			for j := 0; j < len(orig); j += 4 {
				edge := !bytes.Equal(focused[j:j+3], clasp[j:j+3])
				mark := !bytes.Equal(orig[j:j+3], clasp[j:j+3])
				if !edge && !mark {
					continue
				}
				x, y := float32(j/4%800)+.5, float32(j/4/800)+.5
				if abs32(x-foot.X) > 60 || y < min(head.Y, foot.Y)-15 || y > foot.Y+20 {
					t.Fatalf("%s changed nonlocal pixel %.1f %.1f (foot %+v head %+v)", mode, x, y, foot, head)
				}
				if mark && abs32(y-foot.Y) > 17 {
					t.Fatal("shaderless marker escaped floor level")
				}
				if edge {
					counts[0]++
				}
				if mark {
					counts[1]++
				}
			}
			if counts[0] < 60 || counts[1] < 12 {
				t.Fatalf("%s insufficient visible pixels: rim=%d marker=%d", mode, counts[0], counts[1])
			}
			t.Logf("%s isolated colour differences: rim %d pixels, shaderless clasp %d; opaque wall and reset byte-exact", mode, counts[0], counts[1])
		}()
	}
}
