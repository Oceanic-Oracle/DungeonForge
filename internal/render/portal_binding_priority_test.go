package render

import (
	"testing"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestPortalPickerOwnsDestinationNumberBindings(t *testing.T) {
	for _, a := range []config.BindAction{config.BindMap, config.BindPause} {
		for _, key := range []config.BindKey{"1", "2", "3"} {
			t.Run(a.String()+"/"+string(key), func(t *testing.T) {
				b := config.DefaultBindings()
				if err := b.Set(a, 1, key); err != nil {
					t.Fatal(err)
				}
				if err := b.Set(config.BindPause, 2, "P"); err != nil {
					t.Fatal(err)
				}
				pressed := func(code int32) bool { return code == bindKeyboard[key] }
				toggle, escape := chartBindingEdges(b, false, pressed)
				m := chartCamera{open: true}
				if toggle != (a == config.BindMap) || escape != (a == config.BindPause) || !m.capture(false, toggle, escape) || m.open {
					t.Fatal("ordinary map lost its numeric close binding")
				}
				m = chartCamera{open: true, portalFrom: 1}
				toggle, escape = chartBindingEdges(b, true, pressed)
				if toggle || escape || !m.capture(false, toggle, escape) || !m.open {
					t.Fatal("portal picker stole numeric destination")
				}
				// Escape, the map's nonnumeric key and another Pause alternate
				// remain available, including simultaneous number+close presses.
				for _, closeKey := range []int32{rl.KeyEscape, rl.KeyM, rl.KeyP} {
					m = chartCamera{open: true, portalFrom: 1}
					toggle, escape = chartBindingEdges(b, true, func(code int32) bool { return code == closeKey || pressed(code) })
					if !m.capture(false, toggle, escape) || m.open {
						t.Fatal("explicit nonnumeric close lost", closeKey)
					}
				}
			})
		}
	}
	// No extra reservation of other numeric input, including keypad keys.
	for _, key := range []config.BindKey{"4", "KP2"} {
		b := config.DefaultBindings()
		if err := b.Set(config.BindMap, 0, key); err != nil {
			t.Fatal(err)
		}
		toggle, escape := chartBindingEdges(b, true, func(code int32) bool { return code == bindKeyboard[key] })
		if !toggle || escape {
			t.Fatal("unrelated number key reserved", key)
		}
	}
}

func TestPortalPickerCloseHintExcludesOwnedDigits(t *testing.T) {
	old, oldLang := activeBindings, russian
	defer func() { activeBindings, russian = old, oldLang }()
	for _, tc := range []struct {
		russian bool
		close   string
	}{{false, "Close"}, {true, "Закрыть"}} {
		russian = tc.russian
		b := config.DefaultBindings()
		if err := b.Set(config.BindMap, 1, "2"); err != nil {
			t.Fatal(err)
		}
		SetActiveBindings(b)
		if got := chartCloseHint(true); got != "M / Esc   "+tc.close {
			t.Fatal("contradictory picker close hint", got)
		}
		if got := chartCloseHint(false); got != "M / 2 / Esc   "+tc.close {
			t.Fatal("ordinary map no longer advertises remap", got)
		}
		if err := b.Set(config.BindMap, 0, "1"); err != nil {
			t.Fatal(err)
		}
		if err := b.Set(config.BindMap, 2, "3"); err != nil {
			t.Fatal(err)
		}
		SetActiveBindings(b)
		if got := chartCloseHint(true); got != "Esc   "+tc.close {
			t.Fatal("picker lost clean escape-only close hint", got)
		}
		if got := chartCloseHint(false); got != "1 / 2 / 3 / Esc   "+tc.close {
			t.Fatal("ordinary all-numeric map hint changed", got)
		}
	}
}
