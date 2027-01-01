package render

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestStaticCustomActorReportsAssetError(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(320, 180, "Custom character asset validation")
	defer rl.CloseWindow()
	root, err := filepath.Abs(resolveAssetRoot("../../assets/stylized"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "resources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var paths map[string]string
	if err = json.Unmarshal(b, &paths); err != nil {
		t.Fatal(err)
	}
	for k, name := range paths {
		paths[k] = filepath.Join(root, filepath.FromSlash(name))
	}
	source := paths["skeleton_archer"]
	// Valid, genuinely different GLB: extend only the JSON chunk's padding.
	// Its independent animation import must not be hidden by the stock clip bank.
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	cut := 20 + int(binary.LittleEndian.Uint32(original[12:16]))
	custom := append([]byte(nil), original[:cut]...)
	custom = append(custom, ' ', ' ', ' ', ' ')
	custom = append(custom, original[cut:]...)
	binary.LittleEndian.PutUint32(custom[12:], uint32(cut-20+4))
	binary.LittleEndian.PutUint32(custom[8:], uint32(len(custom)))
	customPath := filepath.Join(t.TempDir(), "custom-archer.glb")
	if err = os.WriteFile(customPath, custom, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{{"static", paths["arrow"], false}, {"bundled", source, true}, {"animated-custom", customPath, true}} {
		func() {
			t.Log(tc.name)
			dir := t.TempDir()
			paths["skeleton_archer"] = tc.path
			b, err := json.Marshal(paths)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "resources.json"), b, 0600); err != nil {
				t.Fatal(err)
			}
			r := New(Options{Renderer: "3d", AssetRoot: dir})
			defer r.Close()
			m, ok := r.stylized.models["skeleton_archer"]
			if !ok || m.MeshCount < 1 {
				t.Fatal("the test must load actual valid geometry")
			}
			err = r.ActorLoadError()
			if tc.valid {
				if err != nil || m.Bones == nil || len(r.stylized.animations["skeleton_archer"]) != 95 {
					t.Fatal("animated model rejected", err)
				}
				if tc.path == customPath && len(r.stylized.animationSets["skeleton_archer"]) != 95 {
					t.Fatal("custom native clips were not loaded independently")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "skeleton_archer: "+filepath.Base(tc.path)) || m.BoneCount != 0 || len(r.stylized.animations["skeleton_archer"]) != 0 {
				t.Fatal("missing or misleading normal diagnostic", err)
			}
		}()
	}
}
