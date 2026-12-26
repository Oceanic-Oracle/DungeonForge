package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestBindings47aInputDispatchAndLabels(t *testing.T) {
	old := activeBindings
	defer SetActiveBindings(old)
	b := config.DefaultBindings()
	if err := b.Set(config.BindForward, 0, "Up"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(config.BindAttack, 0, "Mouse4"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(config.BindSkillQ, 0, "MouseLeft"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(config.BindDash, 0, "Z"); err != nil {
		t.Fatal(err)
	}
	if err := b.Set(config.BindMap, 0, "N"); err != nil {
		t.Fatal(err)
	}
	SetActiveBindings(b)
	keyboard := func(k int32) func(int32) bool { return func(test int32) bool { return test == k } }
	mouse := func(k rl.MouseButton) func(rl.MouseButton) bool {
		return func(test rl.MouseButton) bool { return test == k }
	}
	for _, tc := range []struct {
		a                      config.BindAction
		key                    int32
		mouse                  rl.MouseButton
		isMouse, allowed, want bool
	}{
		{config.BindAttack, 0, rl.MouseButtonSide, true, true, true}, {config.BindAttack, 0, rl.MouseButtonLeft, true, true, false}, {config.BindAttack, 0, rl.MouseButtonSide, true, false, false}, {config.BindSkillQ, 0, rl.MouseButtonLeft, true, true, true}, {config.BindSkillQ, rl.KeyQ, 0, false, true, false}, {config.BindDash, rl.KeyZ, 0, false, false, true}, {config.BindDash, rl.KeyRightShift, 0, false, false, true}, {config.BindDash, rl.KeySpace, 0, false, false, false}, {config.BindMap, rl.KeyN, 0, false, false, true}, {config.BindMap, rl.KeyM, 0, false, false, false},
	} {
		var k func(int32) bool
		var m func(rl.MouseButton) bool
		if tc.isMouse {
			m = mouse(tc.mouse)
		} else {
			k = keyboard(tc.key)
		}
		if got := bindingActive(activeBindings, tc.a, tc.allowed, k, m); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	r := &Renderer{mode: ModeStylized}
	if got := r.movement(keyboard(rl.KeyW)); got != (p.Vec2{}) {
		t.Fatal("old movement key still active", got)
	}
	if got := r.movement(keyboard(rl.KeyUp)); got.Distance(r.floorAxes().forward) > .001 {
		t.Fatal("rebound movement did not follow camera axes", got)
	}
	hero := p.PlayerState{Class: p.Guardian}
	items := hotbarItems(hero, 0)
	if items[0].key != BindLabel(config.BindDash) || items[1].key != BindLabel(config.BindAttack) || items[2].key != BindLabel(config.BindSkillQ) {
		t.Fatal("stale HUD controls", items[0].key, items[1].key, items[2].key)
	}
	if got := rewardBindLabel(p.SlotQ); got != altarText("Click", "ЛКМ") {
		t.Fatal("reward claimed a mouse-only combat bind selected a card", got)
	}
	if err := b.Set(config.BindSkillQ, 1, "Q"); err != nil {
		t.Fatal(err)
	}
	SetActiveBindings(b)
	if got := rewardBindLabel(p.SlotQ); got != "Q" {
		t.Fatal("reward did not advertise keyboard alternate", got)
	}
}

func TestBindings47aCaptureConflictsAndBack(t *testing.T) {
	m := Menu{Settings: config.DefaultClientSettings(), options: true}
	m.bindings.show()
	panel := &m.bindings
	defaults := m.Settings.Bindings
	panel.start(config.BindAttack, 0)
	if panel.assign(&m.Settings.Bindings, "W") || m.Settings.Bindings != defaults || !panel.capturing || !panel.bad {
		t.Fatal("conflict capture stole existing key or exited")
	}
	if !panel.assign(&m.Settings.Bindings, "Mouse4") || panel.capturing || m.Settings.Bindings[config.BindAttack][0] != "Mouse4" {
		t.Fatal("capture did not commit selected button")
	}
	panel.start(config.BindDash, 2)
	if !panel.assign(&m.Settings.Bindings, "") {
		t.Fatal("unable to clear alternative")
	}
	panel.restore(&m.Settings.Bindings)
	if m.Settings.Bindings != defaults {
		t.Fatal("restore defaults failed")
	}
	panel.start(config.BindAttack, 0)
	m.Back()
	if !panel.open || panel.capturing || !m.options {
		t.Fatal("Escape should cancel capture only")
	}
	m.Back()
	if panel.open || !m.options {
		t.Fatal("Back should return to settings")
	}
	m.Back()
	if m.options {
		t.Fatal("Back should leave settings")
	}
	bindingCaptureSuppress = false
}

func TestBindings47aSettingsFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GPU")
	}
	defer SetLanguage("ru")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			rl.SetConfigFlags(rl.FlagWindowHidden)
			// SDL's headless driver does not resize the default framebuffer
			// reliably. Start an actual GL context at each target size.
			bindTestWindow(rl.InitWindow, size[0], size[1])
			defer rl.CloseWindow()
			defer LoadUIFont()()
			defer CloseUI()
			for _, language := range []string{"ru", "en"} {
				SetLanguage(language)
				m := Menu{Settings: config.DefaultClientSettings(), options: true}
				m.Settings.Language = language
				draw := func(name string) {
					rl.BeginDrawing()
					rl.ClearBackground(rgb(0x293443))
					m.controls(false, int32(size[0]/2), int32(size[1]/2), 540)
					captureMenu(t, name)
					rl.EndDrawing()
				}
				draw(fmt.Sprintf("bindings-entry-%s-%d", language, size[0]))
				m.soundOptions = true
				draw(fmt.Sprintf("audio-settings-%s-%d", language, size[0]))
				m.Back()
				m.bindings.show()
				for _, page := range []int{0, 1} {
					m.bindings.page = page
					draw(fmt.Sprintf("bindings-%s-%d-%d", language, size[0], page+1))
				}
				m.bindings.start(config.BindMap, 0)
				m.bindings.assign(&m.Settings.Bindings, "W")
				draw(fmt.Sprintf("bindings-conflict-%s-%d", language, size[0]))
				bindingCaptureSuppress = false
			}
		})
	}
}

func bindTestWindow[T int | int32](init func(T, T, string), w, h int) {
	init(T(w), T(h), "Bind menu check")
}
