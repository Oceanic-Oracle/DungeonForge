package render

import (
	"fmt"

	"dungeonforge/internal/config"
	rl "github.com/gen2brain/raylib-go/raylib"
)

const bindRowsPerPage = 8

type bindingPanel struct {
	open, capturing, armed bool
	action                 config.BindAction
	slot, page             int
	notice                 string
	bad                    bool
}

func (b *bindingPanel) show() { *b = bindingPanel{open: true} }
func (b *bindingPanel) restore(keys *config.Bindings) {
	*keys = config.DefaultBindings()
	b.capturing, b.armed, b.bad = false, false, false
	b.notice = altarText("Default bindings restored.", "Стандартные бинды восстановлены.")
}
func (b *bindingPanel) back() {
	if b.capturing {
		b.capturing, b.armed = false, false
		b.notice = ""
		b.bad = false
	} else {
		*b = bindingPanel{}
	}
}
func (b *bindingPanel) start(action config.BindAction, slot int) {
	b.action, b.slot = action, slot
	b.capturing = true
	b.armed = false
	b.notice = ""
	b.bad = false
	bindingCaptureSuppress = true
}

func (b *bindingPanel) assign(keys *config.Bindings, key config.BindKey) bool {
	if key != "" && (!config.ValidBindKey(key) || key == "Escape" || key.Mouse() && !b.action.AllowsMouse()) {
		b.notice = altarText("That input is reserved or not supported for this action.", "Эта клавиша зарезервирована или не подходит для действия.")
		b.bad = true
		return false
	}
	if action, _, ok := keys.Conflict(b.action, b.slot, key); ok {
		b.notice = fmt.Sprintf(altarText("Already assigned to: %s. Change that binding first.", "Уже назначено: %s. Сначала измените этот бинд."), bindControlName(action))
		b.bad = true
		return false
	}
	if err := keys.Set(b.action, b.slot, key); err != nil {
		b.notice = altarText("Keep at least one key for each action.", "Для каждого действия нужна хотя бы одна клавиша.")
		b.bad = true
		return false
	}
	b.capturing, b.armed = false, false
	b.bad = false
	b.notice = altarText("Binding changed.", "Бинд изменён.") // memory changed; disk persistence has its own status
	return true
}

func (m *Menu) BindingCaptureActive() bool { return m.bindings.capturing }

func captureBindingInput(b *bindingPanel, keys *config.Bindings) {
	bindingCaptureSuppress = true
	if motion.unfocused {
		b.armed = false
		return
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		b.back()
		return
	}
	if !b.armed {
		// Clicking the cell opens capture but must never itself become Mouse 1.
		// Flush stale key presses and wait for every currently held button/key.
		for rl.GetKeyPressed() != 0 {
		}
		for _, code := range bindKeyboard {
			if rl.IsKeyDown(code) {
				return
			}
		}
		for _, m := range bindMouse {
			if rl.IsMouseButtonDown(m.button) {
				return
			}
		}
		b.armed = true
		return
	}
	if rl.IsKeyPressed(rl.KeyBackspace) {
		b.assign(keys, "")
		return
	}
	if code := rl.GetKeyPressed(); code != 0 {
		for key, k := range bindKeyboard {
			if k == code {
				b.assign(keys, key)
				return
			}
		}
		b.notice = altarText("This key is reserved. Try another.", "Клавиша зарезервирована. Выберите другую.")
		b.bad = true
		return
	}
	for _, m := range bindMouse {
		if rl.IsMouseButtonPressed(m.button) {
			b.assign(keys, m.key)
			return
		}
	}
}

// Standalone controls panel, opened from both home and in-game settings.
// A fixed 8-row page fits 800x540 with three independent binding cells,
// reserves ordinary pointer navigation, and exposes reset at all sizes.
func (m *Menu) drawBindings(game bool) {
	b := &m.bindings
	keys := &m.Settings.Bindings
	if !keys.Valid() {
		*keys = keys.Normalized()
	}
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	width := min(w-28, int32(900))
	left := (w - width) / 2
	top := max(int32(12), h/2-244)
	rl.DrawRectangle(left, top, width, 488, rgb(0x141c26))
	rl.DrawRectangleLines(left, top, width, 488, uiBronze)
	centerText(altarText("CONTROLS", "УПРАВЛЕНИЕ"), w/2, top+14, 26, bone)
	caption(altarText("Click a binding to change it. Esc always cancels / closes.", "Нажмите бинд, чтобы изменить. Esc всегда отменяет / закрывает."), w/2, top+49, width-20, 16, mist)
	labelWidth := min(int32(248), width*32/100)
	cellWidth := (width - labelWidth - 44) / config.BindSlots
	x0 := left + labelWidth + 12
	for j := 0; j < config.BindSlots; j++ {
		caption(fmt.Sprintf(altarText("Key %d", "Клавиша %d"), j+1), x0+int32(j)*cellWidth+cellWidth/2, top+77, cellWidth-5, 16, gold)
	}
	if b.page < 0 || b.page > 1 {
		b.page = 0
	}
	caption(fmt.Sprintf("%d / 2", b.page+1), left+width-49, top+20, 72, 16, gold)
	// Capture consumes the whole frame, never allowing a binding click to
	// fall through to a different cell or a graphics/menu action.
	capturingAtStart := b.capturing
	for row := 0; row < bindRowsPerPage; row++ {
		a := config.BindAction(b.page*bindRowsPerPage + row)
		if a >= config.BindCount {
			break
		}
		y := top + 99 + int32(row)*35
		if row%2 == 0 {
			rl.DrawRectangle(left+11, y-1, width-22, 34, rgb(0x202934))
		}
		drawText(bindControlName(a), left+20, y+7, 17, white)
		for slot, k := range keys[a] {
			active := b.capturing && b.action == a && b.slot == slot
			label := bindKeyLabel(k)
			if active {
				label = altarText("Press...", "Нажмите...")
			}
			x := x0 + int32(slot)*cellWidth
			if action(fmt.Sprintf("bind.%s.%d", a, slot), x, y, cellWidth-5, 31, label, active, !capturingAtStart) && !capturingAtStart {
				b.start(a, slot)
			}
			if active {
				// Other cells are disabled during capture; leave a visible focus
				// border on the one that is actually awaiting input.
				rl.DrawRectangleLines(x, y, cellWidth-5, 31, gold)
			}
		}
	}
	hint := b.notice
	if b.capturing && hint == "" {
		if !b.armed {
			hint = altarText("Release the current key / mouse button first.", "Сначала отпустите клавишу или кнопку мыши.")
		} else {
			hint = altarText("Press a key or mouse button. Backspace clears this slot; Esc cancels.", "Нажмите клавишу или мышь. Backspace — очистить, Esc — отменить.")
		}
	}
	if hint == "" {
		hint = altarText("Mouse bindings are available for gameplay. UI clicks and Escape stay safe.", "Кнопки мыши доступны в бою. Управление меню и Esc сохраняются.")
	}
	tint := mist
	if b.bad {
		tint = rgb(0xff9b78)
	}
	caption(hint, w/2, top+389, width-18, 17, tint)
	// Keep the real settings save/read warning visible here as well as in
	// the parent settings page, without replacing capture/conflict guidance.
	if m.Warning != "" {
		caption(Text(m.Warning), w/2, top+410, width-18, 15, rgb(0xff9b78))
	}
	y := top + 428
	small := min(int32(118), width/6)
	if action("bind.prev", left+12, y, small, 36, altarText("Previous", "Пред."), false, !capturingAtStart && b.page > 0) && !capturingAtStart {
		b.page--
		b.notice = ""
	}
	if action("bind.next", left+18+small, y, small, 36, altarText("Next", "Далее"), false, !capturingAtStart && b.page < 1) && !capturingAtStart {
		b.page++
		b.notice = ""
	}
	resetW := min(int32(210), width/4)
	if action("bind.defaults", w/2-resetW/2, y, resetW, 36, altarText("Restore defaults", "По умолчанию"), false, !capturingAtStart) && !capturingAtStart {
		b.restore(keys)
	}
	if action("bind.back", left+width-small-12, y, small, 36, Text("Back"), true, !capturingAtStart) && !capturingAtStart {
		b.back()
	}
	if capturingAtStart {
		captureBindingInput(b, keys)
	} else if !game && !b.capturing && uiKeyPressed(rl.KeyEscape) {
		b.back()
	}
}
