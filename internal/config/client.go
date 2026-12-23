package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type ClientSettings struct {
	EffectsVolume int    `json:"effects_volume"`
	ReducedMotion bool   `json:"reduced_motion"`
	Language      string `json:"language"`
	Fullscreen    bool   `json:"fullscreen"`
	FPS           int    `json:"fps"`
	Renderer      string `json:"renderer"`
	Debug         bool   `json:"debug"`
	Assets        string `json:"assets"`
	Server        string `json:"server"`
}

func DefaultClientSettings() ClientSettings {
	return ClientSettings{EffectsVolume: 100, Language: "ru", Fullscreen: true, FPS: 60, Renderer: "3d", Assets: "assets/stylized", Server: "127.0.0.1:7777"}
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
	settings.EffectsVolume = min(100, max(0, settings.EffectsVolume))
	if settings.Renderer != "voxel" && settings.Renderer != "3d" {
		return DefaultClientSettings(), fmt.Errorf("%s: renderer must be voxel or 3d", path)
	}
	if settings.Language != "en" && settings.Language != "ru" {
		settings.Language = DefaultClientSettings().Language
	}
	if settings.FPS < 30 || settings.FPS > 240 {
		settings.FPS = 60
	}
	if settings.Assets == "" {
		settings.Assets = "assets/stylized"
	}
	settings.Server = strings.TrimSpace(settings.Server)
	if settings.Server == "" {
		settings.Server = DefaultClientSettings().Server
	} else if !strings.Contains(settings.Server, ":") {
		settings.Server += ":7777"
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
