package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type ResourcePaths struct {
	Floor           string `json:"floor"`
	Wall            string `json:"wall"`
	Column          string `json:"column"`
	Torch           string `json:"torch"`
	Player          string `json:"player"`
	Guardian        string `json:"guardian"`
	Ranger          string `json:"ranger"`
	Cleric          string `json:"cleric"`
	Mage            string `json:"mage"`
	Knight          string `json:"knight"`
	Rogue           string `json:"rogue"`
	Arrow           string `json:"arrow"`
	SkeletonWarrior string `json:"skeleton_warrior"`
	SkeletonArcher  string `json:"skeleton_archer"`
	SkeletonCleric  string `json:"skeleton_cleric"`
	Banner          string `json:"banner"`
	Barrel          string `json:"barrel"`
	Table           string `json:"table"`
	Chest           string `json:"chest"`
	Rubble          string `json:"rubble"`
	Doorway         string `json:"doorway"`
	StoneAlbedo     string `json:"stone_albedo"`
	StoneNormal     string `json:"stone_normal"`
	WallAlbedo      string `json:"wall_albedo"`
	WallNormal      string `json:"wall_normal"`
	WoodAlbedo      string `json:"wood_albedo"`
	WoodNormal      string `json:"wood_normal"`
	MetalAlbedo     string `json:"metal_albedo"`
	MetalNormal     string `json:"metal_normal"`
}

func defaultResourcePaths() ResourcePaths {
	return ResourcePaths{
		Floor: "models/floor.glb", Wall: "models/wall.glb", Column: "models/column.glb",
		Torch: "models/torch.glb", Player: "models/player.glb",
		Guardian: "models/warrior_quaternius.glb", Ranger: "models/ranger_quaternius.glb", Cleric: "models/cleric_quaternius.glb",
		Mage: "models/mage.glb", Knight: "models/knight.glb", Rogue: "models/rogue.glb", Arrow: "models/arrow.gltf",
		SkeletonWarrior: "models/skeleton_warrior.glb", SkeletonArcher: "models/skeleton_archer.glb", SkeletonCleric: "models/skeleton_cleric.glb",
		Banner: "models/banner.glb", Barrel: "models/barrel.glb", Table: "models/table.glb",
		Chest: "models/chest.glb", Rubble: "models/rubble.glb", Doorway: "models/doorway.glb",
		StoneAlbedo: "textures/stone_albedo.png", StoneNormal: "textures/stone_normal.png",
		WallAlbedo: "textures/wall_albedo.png", WallNormal: "textures/wall_normal.png",
		WoodAlbedo: "textures/wood_albedo.png", WoodNormal: "textures/wood_normal.png",
		MetalAlbedo: "textures/metal_albedo.png", MetalNormal: "textures/metal_normal.png",
	}
}

func loadResourcePaths(root string) ResourcePaths {
	paths := defaultResourcePaths()
	data, err := os.ReadFile(filepath.Join(root, "resources.json"))
	if err != nil {
		if !os.IsNotExist(err) {
			rl.TraceLog(rl.LogWarning, "STYLIZED: cannot read resources.json: %v", err)
		}
		return paths
	}
	if err := json.Unmarshal(data, &paths); err != nil {
		rl.TraceLog(rl.LogWarning, "STYLIZED: invalid resources.json, using defaults: %v", err)
		return defaultResourcePaths()
	}
	return paths
}

func resolveAssetRoot(configured string) string {
	if configured == "" {
		configured = "assets/stylized"
	}
	candidates := []string{configured}
	if !filepath.IsAbs(configured) {
		candidates = append(candidates, filepath.Join("..", configured), filepath.Join("..", "..", configured))
		if executable, err := os.Executable(); err == nil {
			directory := filepath.Dir(executable)
			candidates = append(candidates, filepath.Join(directory, configured), filepath.Join(directory, "..", configured))
		}
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil || !info.IsDir() {
			continue
		}
		absolute, err := filepath.Abs(candidate)
		if err == nil {
			return absolute
		}
		return candidate
	}
	return configured
}

func resourcePath(root, name string) string {
	if name == "" || filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

// raylib 5.5 opens a native narrow-character path on Windows. The portable
// launcher runs inside bin: an ASCII resource name relative to that directory
// works even if the user's Downloads/extraction directory contains Cyrillic.
// Keep the canonical absolute path for Go's Unicode-aware IO and cache keys.
func nativeAssetPath(path string) string {
	if path == "" {
		return path
	}
	if cwd, err := os.Getwd(); err == nil {
		if relative, err := filepath.Rel(cwd, path); err == nil && len(relative) == utf8.RuneCountInString(relative) {
			return filepath.ToSlash(relative)
		}
	}
	return filepath.ToSlash(path)
}
