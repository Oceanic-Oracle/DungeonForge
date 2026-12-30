package render

import (
	"fmt"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func altDown() bool { return rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt) }

func (m *Menu) HandleDisplayShortcut() {
	if m.bindings.capturing || motion.unfocused || !rl.IsKeyPressed(rl.KeyEnter) || !altDown() {
		return
	}
	if m.Settings.Fullscreen {
		m.Settings.SetDisplayMode(config.DisplayWindowed)
	} else {
		m.Settings.SetDisplayMode(config.DisplayBorderless)
	}
}

func (m *Menu) displayModes(x, y int32) {
	drawText(altarText("DISPLAY", "ЭКРАН"), x-226, y-27, 16, gold)
	shortcut := "Alt + Enter"
	drawText(shortcut, x+226-textWidth(shortcut, 16), y-27, 16, mist)
	mode := m.Settings.DisplayMode()
	if button("settings.window", x-226, y, 108, 36, Text("Windowed"), mode == config.DisplayWindowed) {
		m.Settings.SetDisplayMode(config.DisplayWindowed)
	}
	if button("settings.borderless", x-112, y, 180, 36, Text("Borderless window"), mode == config.DisplayBorderless) {
		m.Settings.SetDisplayMode(config.DisplayBorderless)
	}
	if button("settings.fullscreen", x+74, y, 152, 36, Text("Fullscreen"), mode == config.DisplayFullscreen) {
		m.Settings.SetDisplayMode(config.DisplayFullscreen)
	}
}

type displaySlider int

const (
	noSlider displaySlider = iota
	saturationSlider
	fpsSlider
)

const sliderWidth int32 = 220

func sliderValue(offset int32, low, high int) int {
	return low + (int(min(sliderWidth, max(0, offset)))*(high-low)+int(sliderWidth)/2)/int(sliderWidth)
}

func (m *Menu) displaySlider(id displaySlider, x, y int32) {
	s := &m.Settings
	label, suffix, value := Text("Saturation"), "%", &s.Saturation
	low, high := config.MinSaturation, config.MaxSaturation
	if id == fpsSlider {
		label, suffix, value = Text("FPS limit"), "", &s.FPS
		low, high = 30, 240
	}

	left := x + 2
	hot := over(left-10, y-16, sliderWidth+20, 32)
	if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		m.drag = id
	}
	if m.drag == id {
		*value = sliderValue(rl.GetMouseX()-left, low, high)
		if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
			m.drag = noSlider
		}
	}
	drawText(label, x-222, y-9, 18, white)
	number := fmt.Sprintf("%d%s", *value, suffix)
	drawText(number, left-24-textWidth(number, 18), y-9, 18, gold)
	length := int32(*value-low) * sliderWidth / int32(high-low)
	rl.DrawRectangle(left, y-2, sliderWidth, 4, uiBronze)
	rl.DrawRectangle(left, y-2, length, 4, gold)
	if id == saturationSlider {
		// 100% is the original palette.
		mark := left + int32(100-low)*sliderWidth/int32(high-low)
		rl.DrawRectangle(mark-1, y-6, 2, 12, bone)
	}
	tint := gold
	if hot || m.drag == id {
		tint = white
	}
	rl.DrawPoly(rl.NewVector2(float32(left+length), float32(y)), 4, 9, 0, tint)
}
