package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type DisplayMode int

const (
	DisplayWindowed DisplayMode = iota
	DisplayBorderless
	DisplayFullscreen
)

const (
	MinSaturation     = 50
	DefaultSaturation = 125
	MaxSaturation     = 150
)

type ClientSettings struct {
	Bindings        Bindings `json:"bindings"`
	Admin           int      `json:"admin,omitempty"`
	EffectsVolume   int      `json:"effects_volume"`
	CombatVolume    int      `json:"combat_volume"`
	AmbienceVolume  int      `json:"ambience_volume"`
	InterfaceVolume int      `json:"interface_volume"`
	ReducedMotion   bool     `json:"reduced_motion"`
	Language        string   `json:"language"`
	Fullscreen      bool     `json:"fullscreen"`
	Borderless      bool     `json:"borderless"`
	Saturation      int      `json:"saturation"`
	FPS             int      `json:"fps"`
	Shadows3D       bool     `json:"shadows_3d"`
	Renderer        string   `json:"renderer"`
	Debug           bool     `json:"debug"`
	Assets          string   `json:"assets"`
	Server          string   `json:"server"`
}

func DefaultClientSettings() ClientSettings {
	return ClientSettings{Bindings: DefaultBindings(), EffectsVolume: 100, CombatVolume: 100, AmbienceVolume: 100, InterfaceVolume: 75,
		Language: "ru", Fullscreen: true, Borderless: true, Saturation: DefaultSaturation,
		FPS: 60, Shadows3D: true, Renderer: "3d", Assets: "assets/stylized", Server: "127.0.0.1:7777"}
}

// Older profiles only have fullscreen. They used a monitor-sized window,
// so the default for the new borderless field preserves that behavior.
func (s ClientSettings) DisplayMode() DisplayMode {
	if !s.Fullscreen {
		return DisplayWindowed
	}
	if s.Borderless {
		return DisplayBorderless
	}
	return DisplayFullscreen
}

func (s *ClientSettings) SetDisplayMode(mode DisplayMode) {
	s.Fullscreen = mode != DisplayWindowed
	s.Borderless = mode == DisplayBorderless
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
	settings.CombatVolume = min(100, max(0, settings.CombatVolume))
	settings.AmbienceVolume = min(100, max(0, settings.AmbienceVolume))
	settings.InterfaceVolume = min(100, max(0, settings.InterfaceVolume))
	settings.Saturation = min(MaxSaturation, max(MinSaturation, settings.Saturation))
	settings.Bindings = settings.Bindings.Normalized()
	if settings.Admin != 1 {
		settings.Admin = 0
	}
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
	settings.Bindings = settings.Bindings.Normalized()
	if settings.Admin != 1 {
		settings.Admin = 0
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// Write beside the old file, flush the new data, then replace it. A
	// failed save never truncates the previous valid settings (including
	// custom bindings); os.Rename uses the platform replacement operation.
	f, err := os.CreateTemp(filepath.Dir(path), ".client-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	mode := os.FileMode(0o644)
	if info, e := os.Stat(path); e == nil {
		mode = info.Mode().Perm()
	}
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, path)
}
