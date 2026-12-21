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
	if !settings.Fullscreen || settings.FPS != 60 {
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
	settings.Renderer = "voxel"
	settings.Debug = true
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
