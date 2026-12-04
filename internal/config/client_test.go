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
	if settings.Renderer != "voxel" {
		t.Fatalf("default renderer = %q", settings.Renderer)
	}
	settings.Renderer = "3d"
	settings.Debug = true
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

func TestClientSettingsRejectUnknownRenderer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(`{"renderer":"unknown"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadClientSettings(path); err == nil {
		t.Fatal("expected renderer validation error")
	}
}
