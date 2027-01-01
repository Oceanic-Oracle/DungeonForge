package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClientSettingsOptionalAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	settings, err := LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Renderer != "3d" {
		t.Fatalf("default renderer = %q", settings.Renderer)
	}
	if settings.ReducedMotion || !settings.Fullscreen || settings.FPS != 60 || settings.EffectsVolume != 100 {
		t.Fatalf("unexpected defaults %+v", settings)
	}
	if settings.Language != "ru" {
		t.Fatal(settings.Language)
	}
	if settings.Server != "127.0.0.1:7777" {
		t.Fatalf("default server = %q", settings.Server)
	}
	settings.Language = "en"
	settings.Fullscreen = false
	settings.FPS = 144
	settings.EffectsVolume = 37
	settings.Renderer = "voxel"
	settings.Debug = true
	settings.ReducedMotion = true
	settings.Server = "26.123.45.67:7777"
	if err := SaveClientSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != settings {
		t.Fatalf("loaded settings = %+v, want %+v", loaded, settings)
	}
}

func TestDisplaySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	for _, tt := range []struct {
		data       string
		mode       DisplayMode
		saturation int
	}{
		{`{}`, DisplayBorderless, 125},
		{`{"fullscreen":true}`, DisplayBorderless, 125},
		{`{"fullscreen":false}`, DisplayWindowed, 125},
		{`{"fullscreen":true,"borderless":false,"saturation":100}`, DisplayFullscreen, 100},
		{`{"saturation":-1}`, DisplayBorderless, 50},
		{`{"saturation":190}`, DisplayBorderless, 150},
	} {
		if err := os.WriteFile(path, []byte(tt.data), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := LoadClientSettings(path)
		if err != nil || got.DisplayMode() != tt.mode || got.Saturation != tt.saturation {
			t.Fatalf("%s: mode %d, saturation %d, err %v", tt.data, got.DisplayMode(), got.Saturation, err)
		}
	}
	s := DefaultClientSettings()
	s.Saturation = 137
	for _, mode := range []DisplayMode{DisplayWindowed, DisplayFullscreen, DisplayBorderless} {
		s.SetDisplayMode(mode)
		if err := SaveClientSettings(path, s); err != nil {
			t.Fatal(err)
		}
		got, err := LoadClientSettings(path)
		if err != nil || got.DisplayMode() != mode || got != s {
			t.Fatalf("mode %d: %+v, %v", mode, got, err)
		}
	}
}

func TestEffectsVolume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	for data, want := range map[string]int{
		`{}`: 100, `{"effects_volume":0}`: 0,
		`{"effects_volume":-5}`: 0, `{"effects_volume":150}`: 100,
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := LoadClientSettings(path)
		if err != nil || got.EffectsVolume != want {
			t.Fatalf("%s: volume %d, want %d, err %v", data, got.EffectsVolume, want, err)
		}
	}
}

func TestSoundChannelSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(`{"effects_volume":0,"admin":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadClientSettings(path)
	if err != nil || s.EffectsVolume != 0 || s.CombatVolume != 100 || s.AmbienceVolume != 100 || s.InterfaceVolume != 75 {
		t.Fatal(s, err)
	}
	s.EffectsVolume, s.CombatVolume, s.AmbienceVolume, s.InterfaceVolume = 61, -1, 0, 124
	if err := SaveClientSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadClientSettings(path)
	if err != nil || got.EffectsVolume != 61 || got.CombatVolume != 0 || got.AmbienceVolume != 0 || got.InterfaceVolume != 100 || got.Admin != 1 {
		t.Fatal(got, err)
	}
}

func TestClientSettingsServerFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(`{"server":" 26.1.2.3:7777 "}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Server != "26.1.2.3:7777" || settings.Renderer != "3d" {
		t.Fatalf("partial settings = %+v", settings)
	}
	if err := os.WriteFile(path, []byte(`{"server":"  "}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err = LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Server != "127.0.0.1:7777" {
		t.Fatalf("empty server fallback = %q", settings.Server)
	}
	if err := os.WriteFile(path, []byte(`{"server":"26.1.2.3"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err = LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Server != "26.1.2.3:7777" {
		t.Fatalf("default port = %q", settings.Server)
	}
}

func TestClientSettingsRejectUnknownRenderer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(`{"renderer":"unknown"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadClientSettings(path); err == nil {
		t.Fatal("expected renderer validation error")
	}
}

func TestManualShadows3DProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	for _, old := range []string{"", "{}", `{"renderer":"voxel","fps":90}`} {
		if old != "" {
			if err := os.WriteFile(path, []byte(old), 0600); err != nil {
				t.Fatal(err)
			}
		}
		s, err := LoadClientSettings(path)
		if err != nil || !s.Shadows3D {
			t.Fatal("missing field must preserve shadows", old, s, err)
		}
	}
	s, _ := LoadClientSettings(path)
	for _, enabled := range []bool{false, true, false} {
		s.Shadows3D = enabled
		if err := SaveClientSettings(path, s); err != nil {
			t.Fatal(err)
		}
		got, err := LoadClientSettings(path)
		if err != nil || got != s || got.Renderer != "voxel" || got.FPS != 90 {
			t.Fatal(got, err)
		}
	}
}
