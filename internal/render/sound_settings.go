package render

import (
	"fmt"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (m *Menu) soundControls(game bool, x, y, width int32) {
	heading(altarText("AUDIO", "ЗВУК"), x, y-237)
	rl.DrawRectangle(x-width/2, y-184, width, 404, ink)
	s := &m.Settings
	rows := []struct {
		label string
		value *int
	}{
		{altarText("Master", "Общая громкость"), &s.EffectsVolume},
		{altarText("Combat and abilities", "Бой и способности"), &s.CombatVolume},
		{altarText("Ambience", "Атмосфера"), &s.AmbienceVolume},
		{altarText("Interface", "Интерфейс"), &s.InterfaceVolume},
	}
	const length int32 = 440
	left := x - length/2
	for i, row := range rows {
		cy := y - 122 + int32(i)*73
		hot := over(left-10, cy-16, length+20, 32)
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			m.soundDrag = i + 1
		}
		if m.soundDrag == i+1 {
			*row.value = int(min(length, max(0, rl.GetMouseX()-left))*100+length/2) / int(length)
			if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
				m.soundDrag = 0
				if m.audio != nil {
					m.audio.preview(i, *row.value)
				}
			}
		}
		level := int32(*row.value) * length / 100
		drawText(row.label, left, cy-40, 20, white)
		value := fmt.Sprintf("%d%%", *row.value)
		drawText(value, left+length-textWidth(value, 19), cy-40, 19, gold)
		rl.DrawRectangle(left, cy-2, length, 4, uiBronze)
		rl.DrawRectangle(left, cy-2, level, 4, gold)
		tint := gold
		if hot || m.soundDrag == i+1 {
			tint = white
		}
		rl.DrawPoly(rl.NewVector2(float32(left+level), float32(cy)), 4, 10, 0, tint)
	}
	hint := Text("Changes are saved automatically")
	if m.muted {
		hint = altarText("Audio disabled by -mute", "Звук отключён параметром -mute")
	} else if m.Warning != "" {
		hint = Text(m.Warning)
	}
	caption(hint, x, y+135, width-16, 16, mist)
	if action("sound.default", x-226, y+168, 218, 42, altarText("Reset audio", "По умолчанию"), false, true) {
		d := config.DefaultClientSettings()
		s.EffectsVolume, s.CombatVolume, s.AmbienceVolume, s.InterfaceVolume = d.EffectsVolume, d.CombatVolume, d.AmbienceVolume, d.InterfaceVolume
	}
	if action("sound.back", x+8, y+168, 218, 42, Text("Back"), true, true) || !game && uiKeyPressed(rl.KeyEscape) {
		m.Back()
	}
}
