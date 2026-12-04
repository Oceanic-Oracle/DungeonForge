package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type ClientSettings struct {
	Renderer string `json:"renderer"`
	Debug    bool   `json:"debug"`
	Assets   string `json:"assets"`
}

func DefaultClientSettings() ClientSettings {
	return ClientSettings{Renderer: "voxel", Assets: "assets/stylized"}
}

func LoadClientSettings(path string) (ClientSettings, error) {
	settings := DefaultClientSettings()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return DefaultClientSettings(), fmt.Errorf("parse %s: %w", path, err)
	}
	if settings.Renderer != "voxel" && settings.Renderer != "3d" {
		return DefaultClientSettings(), fmt.Errorf("%s: renderer must be voxel or 3d", path)
	}
	if settings.Assets == "" {
		settings.Assets = "assets/stylized"
	}
	return settings, nil
}

func SaveClientSettings(path string, settings ClientSettings) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
