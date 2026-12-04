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
