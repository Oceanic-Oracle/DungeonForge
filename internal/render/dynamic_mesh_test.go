package render

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestNativeAnimationAllocation(t *testing.T) {
	// raylib may later take ownership of these channels. Check the same
	// allocator pair used for the rig, even on a headless build.
	if nativeAnimationBuffer(0) != nil {
		t.Fatal("empty channel must not allocate")
	}
	p := nativeAnimationBuffer(12)
	if p == nil {
		t.Fatal("allocation failed")
	}
	defer rayMemFree(p)
	a := unsafe.Slice((*float32)(p), 12)
	for i, v := range a {
		if v != 0 {
			t.Fatal("nonzero animation channel", i, v)
		}
		a[i] = float32(i + 1)
	}
}

func TestRetainedEffectsUpload(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(128, 128, "Retained effect meshes")
	defer rl.CloseWindow()
	mat := rl.LoadMaterialDefault()
	defer rl.UnloadMaterial(mat)
	r := &Renderer{geometry: &PrimitiveGeometry{material: mat}}
	r.flames.init()
	defer r.flames.close()
	r.kingWake.storage()
	r.fracture.storage()
	defer r.kingWake.close()
	defer r.fracture.close()
	r.fracture.tri(v3(0, 0, 0), v3(0, 0, 1), v3(1, 0, 0), 0xffffff)
	r.kingWake.tri(wakeVertex{v3(0, 0, 0), rl.White}, wakeVertex{v3(0, 0, 1), rl.White}, wakeVertex{v3(1, 0, 0), rl.White})
	var first [3]uint32
	for i := 0; i < 2; i++ {
		rl.BeginDrawing()
		r.flames.flush(3, r.flames.mat)
		r.kingWake.drawMesh()
		r.fracture.drawMesh(r)
		rl.EndDrawing()
		now := [3]uint32{r.flames.mesh.VaoID, r.kingWake.mesh.VaoID, r.fracture.mesh.VaoID}
		for j, id := range now {
			if id == 0 {
				t.Fatalf("effect %d has no GPU mesh", j)
			}
		}
		if i == 0 {
			first = now
		} else if now != first {
			t.Fatalf("reallocated on next frame: %v -> %v", first, now)
		}
	}
}

// Real production submissions: both the volume uniform array and a dash
// mask texture must belong to standalone pointer-free backing storage.
func TestNativeFireUploads(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(128, 128, "Fire uploads")
	defer rl.CloseWindow()
	r := &Renderer{dungeon: &dungeon.Dungeon{Rooms: []*dungeon.Room{{Bounds: dungeon.Rect{Min: p.Vec2{X: -5, Y: -5}, Max: p.Vec2{X: 5, Y: 5}}}}}}
	r.camera = rl.NewCamera3D(v3(2, 5, 4), v3(0, 0, 0), v3(0, 1, 0), 42, rl.CameraPerspective)
	b := &r.flames
	b.init()
	defer b.close()
	if b.clock < 0 || b.wake.shader.ID == 0 {
		t.Fatal("missing fire shaders")
	}
	path := firePath{path: []p.Vec2{{}, {X: 2, Y: 1}}, radius: .9}
	var first uint32
	for i := 0; i < 2; i++ {
		rl.BeginDrawing()
		rl.BeginMode3D(r.camera)
		b.add(flame{root: v3(.2, .1, .2), height: .8, width: .6, alpha: 1, palette: hostileFire})
		r.drawCombatFire(.3)
		b.wake.used = 0
		r.drawClericWake(path, .3, 1)
		rl.EndMode3D()
		rl.EndDrawing()
		if len(b.wake.slots) != 1 || b.wake.slots[0].texture.ID == 0 {
			t.Fatal("missing or duplicate mask")
		}
		id := b.wake.slots[0].texture.ID
		if i == 0 {
			first = id
		} else if id != first {
			t.Fatalf("dash mask texture reallocated: %v -> %v", first, id)
		}
	}
}
