package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindings47aDefaultsConflictAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, []byte(`{"effects_volume":37,"language":"en"}`), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadClientSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults := DefaultBindings()
	if settings.Bindings != defaults || !defaults.Valid() || defaults[BindDash] != ([BindSlots]BindKey{"Space", "LeftShift", "RightShift"}) || defaults[BindAttack][0] != "MouseLeft" {
		t.Fatal("legacy/default layout lost", settings.Bindings)
	}
	b := settings.Bindings
	if err := b.Set(BindAttack, 0, "W"); err == nil || b != defaults {
		t.Fatal("duplicate stolen binding")
	}
	if err := b.Set(BindAttack, 0, ""); err == nil || b != defaults {
		t.Fatal("allowed unbound attack")
	}
	if err := b.Set(BindAttack, 0, "Mouse4"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(BindSkillE, 0, "MouseLeft"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(BindMap, 0, "MouseRight"); err == nil {
		t.Fatal("mouse overlay collision accepted")
	}
	if err := b.Set(BindForward, 0, "Escape"); err == nil {
		t.Fatal("universal cancel stolen")
	}
	if err := b.Set(BindForward, 0, "Up"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(BindDash, 2, ""); err != nil {
		t.Fatal(err)
	}
	settings.Bindings = b
	settings.Admin = 2
	if err := SaveClientSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"admin"`) || !strings.Contains(string(raw), `"Mouse4"`) {
		t.Fatal("bad serialized settings", string(raw))
	}
	again, err := LoadClientSettings(path)
	if err != nil || again.Bindings != b || again.EffectsVolume != 37 || again.Language != "en" || again.Admin != 0 {
		t.Fatal("custom bindings not restored", again, err)
	}
	settings.Admin = 1
	if err := SaveClientSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	again, err = LoadClientSettings(path)
	if err != nil || again.Admin != 1 || again.Bindings != b {
		t.Fatal("exact admin opt-in not preserved")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatal("temporary files leaked", entries, err)
	}
}

func TestBindings47aCorruptedOnlyRestoreBindings(t *testing.T) {
	for _, data := range []string{`{"bindings":{"attack":["W"]},"language":"en","fps":144}`, `{"bindings":{"attack":["nonsense"]},"language":"en","fps":144}`, `{"bindings":{"forward":[]},"language":"en","fps":144}`, `{"bindings":42,"language":"en","fps":144}`} {
		path := filepath.Join(t.TempDir(), "client.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		settings, err := LoadClientSettings(path)
		if err != nil || settings.Bindings != DefaultBindings() || settings.Language != "en" || settings.FPS != 144 {
			t.Fatal("invalid bind affected other settings", data, settings, err)
		}
	}
}
