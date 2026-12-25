package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPortableModelPaths(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Проверка с пробелами", "bin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if path := nativeAssetPath(filepath.Join(dir, "assets", "stylized", "models", "warrior_quaternius.glb")); path != "assets/stylized/models/warrior_quaternius.glb" {
		t.Fatal(path)
	}
}

// This checks the published renderer, not stock GLB geometry: in 833926d
// the six files drive the skeletons and the game's own armour meshes draw.
// Point at bin/assets/stylized in an unpacked release for an actual package audit.
func TestBundledActorRigs(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1000, 460, "DungeonForge actor audit")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New(Options{Renderer: "3d", AssetRoot: os.Getenv("DUNGEONFORGE_ASSET_TEST_ROOT")})
	defer r.Close()
	s := r.stylized
	if err := r.ActorLoadError(); err != nil {
		t.Fatal(err)
	}
	s.effects = &r.effects
	camera := rl.Camera3D{Position: v3(0, 1.8, 7.1), Target: v3(0, .95, 0), Up: v3(0, 1, 0), Fovy: 23}
	s.Update(p.Snapshot{}, camera, point3{}, .18)
	rl.BeginDrawing()
	rl.ClearBackground(rgb(0x4d565f))
	rl.BeginMode3D(camera)
	for i, name := range []string{"guardian", "ranger", "cleric", "skeleton_warrior", "skeleton_archer", "skeleton_cleric"} {
		rig := s.cryptActors[name]
		s.outline = &wardOutline{}
		pos := p.Vec2{X: float32(i%3-1) * 1.95}
		if i < 3 {
			s.DrawPlayer(p.PlayerState{ID: p.EntityID(100 + i), Class: p.ClassID(name), Position: pos, Aim: p.Vec2{X: .46, Y: 1}}, 1)
		} else {
			pos.X += 40 // validate real enemy draws, outside the playable-class portrait
			kind := []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonCleric}[i-3]
			s.DrawEnemy(p.EnemyState{ID: p.EntityID(100 + i), Kind: kind, Position: pos, Aim: pos.Add(p.Vec2{Y: 1})}, p.Snapshot{Tick: 1})
		}
		used := map[uint32]bool{}
		for _, part := range s.outline.parts {
			used[part.mesh.VaoID] = true
		}
		s.outline = nil
		for _, part := range []int{maskPart, cuirassPart, mantlePart, upperArmPart, forearmPart, thighPart, shinPart, bootPart, gearPart} {
			if !used[rig.parts[part].VaoID] {
				t.Fatalf("%s missing actual rig mesh %d", name, part)
			}
		}
		t.Logf("%s: %d rig parts, %d bones, %d valid animation clips", name, len(used), s.models[name].BoneCount, len(s.animations[name]))
	}
	rl.EndMode3D()
	if dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		drawText("DUNGEONFORGE   /   3D", 32, 22, 17, rgb(0xbcd4dc))
		for i, name := range []string{"СТРАЖ", "СЛЕДОПЫТ", "КЛИРИК"} {
			x := int32(70 + i*313)
			rl.DrawRectangle(x, 406, 29, 3, rgb(0x84b9d1))
			drawText(name, x, 417, 20, rgb(0xe4edf0))
		}
		rl.DrawRenderBatchActive()
		image := captureFramebuffer()
		ok := rl.ExportImage(*image, filepath.Join(dir, "actors-published.png"))
		rl.UnloadImage(image)
		if !ok {
			t.Fatal("capture failed")
		}
	}
	rl.EndDrawing()
	m := s.models["guardian"]
	delete(s.models, "guardian")
	err := r.ActorLoadError()
	s.models["guardian"] = m
	if err == nil {
		t.Fatal("a missing player asset must block the client")
	}
}

func TestShaderUniformCache(t *testing.T) {
	s := StylizedScene{}
	if s.scalarChanged(-1, 0) || !s.scalarChanged(30, 0) || s.scalarChanged(30, 0) || !s.scalarChanged(30, 1) || !s.scalarChanged(30, 0) || !s.scalarChanged(31, 0) {
		t.Fatal("lost or repeated scalar shader upload")
	}
}

func TestIncompleteRigBlocked(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Incomplete model audit")
	defer rl.CloseWindow()
	root := t.TempDir()
	dir := filepath.Join(root, "models")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "warrior_quaternius.glb"), []byte("incomplete asset"), 0600); err != nil {
		t.Fatal(err)
	}
	r := New(Options{Renderer: "3d", AssetRoot: root})
	defer r.Close()
	err := r.ActorLoadError()
	if err == nil || !strings.Contains(err.Error(), "warrior_quaternius.glb") {
		t.Fatal("wrong diagnostic:", err)
	}
	if _, ok := r.stylized.models["guardian"]; ok {
		t.Fatal("corrupt resource silently loaded a stand-in")
	}
}
