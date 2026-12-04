package render

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResourcePathsOptionalAndConfigurable(t *testing.T) {
	root := t.TempDir()
	defaults := loadResourcePaths(root)
	if defaults.Floor != "models/floor.glb" {
		t.Fatalf("unexpected default floor path %q", defaults.Floor)
	}
	data := []byte(`{"floor":"custom/floor.glb","stone_normal":"custom/stone_n.png"}`)
	if err := os.WriteFile(filepath.Join(root, "resources.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	configured := loadResourcePaths(root)
	if configured.Floor != "custom/floor.glb" || configured.StoneNormal != "custom/stone_n.png" {
		t.Fatalf("configuration not applied: %+v", configured)
	}
	if got := resourcePath(root, configured.Floor); got != filepath.Join(root, "custom", "floor.glb") {
		t.Fatalf("resolved path = %q", got)
	}
}

func TestResolveAssetRootFromExecutableDirectory(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets", "stylized")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(bin); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	resolved := resolveAssetRoot("assets/stylized")
	expected, err := filepath.Abs(assets)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != expected {
		t.Fatalf("resolved root = %q, want %q", resolved, expected)
	}
}
