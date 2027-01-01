package render

import (
	"strings"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var activeBindings = config.DefaultBindings()
var bindingCaptureSuppress bool

// All input dispatch and all displayed shortcuts read the same immutable,
// comparable settings value. Set on the UI/render thread only.
func SetActiveBindings(b config.Bindings) {
	if b != activeBindings {
		activeBindings = b.Normalized()
	}
}

func keyboardBindings() map[config.BindKey]int32 {
	keys := map[config.BindKey]int32{"Space": rl.KeySpace, "Escape": rl.KeyEscape, "Tab": rl.KeyTab, "Up": rl.KeyUp, "Down": rl.KeyDown, "Left": rl.KeyLeft, "Right": rl.KeyRight, "LeftShift": rl.KeyLeftShift, "RightShift": rl.KeyRightShift, "LeftControl": rl.KeyLeftControl, "RightControl": rl.KeyRightControl, "LeftAlt": rl.KeyLeftAlt, "RightAlt": rl.KeyRightAlt, "Home": rl.KeyHome, "End": rl.KeyEnd, "PageUp": rl.KeyPageUp, "PageDown": rl.KeyPageDown, "Insert": rl.KeyInsert, "Delete": rl.KeyDelete, "Minus": rl.KeyMinus, "Equal": rl.KeyEqual, "Comma": rl.KeyComma, "Period": rl.KeyPeriod, "Slash": rl.KeySlash, "Semicolon": rl.KeySemicolon, "Apostrophe": rl.KeyApostrophe, "LeftBracket": rl.KeyLeftBracket, "RightBracket": rl.KeyRightBracket, "Backslash": rl.KeyBackSlash, "Grave": rl.KeyGrave, "KPAdd": rl.KeyKpAdd, "KPSubtract": rl.KeyKpSubtract, "KPMultiply": rl.KeyKpMultiply, "KPDivide": rl.KeyKpDivide, "KPDecimal": rl.KeyKpDecimal}
	for i := 0; i < 26; i++ {
		keys[config.BindKey(string(rune('A'+i)))] = int32(rl.KeyA + i)
	}
	for i := 0; i < 10; i++ {
		n := string(rune('0' + i))
		keys[config.BindKey(n)] = int32(rl.KeyZero + i)
		keys[config.BindKey("KP"+n)] = int32(rl.KeyKp0 + i)
	}
	for i, name := range []config.BindKey{"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12"} {
		keys[name] = int32(rl.KeyF1 + i)
	}
	return keys
}

var bindKeyboard = keyboardBindings()
var bindMouse = []struct {
	key    config.BindKey
	button rl.MouseButton
}{{"MouseLeft", rl.MouseButtonLeft}, {"MouseRight", rl.MouseButtonRight}, {"MouseMiddle", rl.MouseButtonMiddle}, {"Mouse4", rl.MouseButtonSide}, {"Mouse5", rl.MouseButtonExtra}}

func bindingActive(b config.Bindings, action config.BindAction, mouseAllowed bool, keyboard func(int32) bool, mouse func(rl.MouseButton) bool) bool {
	if action >= config.BindCount {
		return false
	}
	for _, key := range b[action] {
		if key != "" && physicalBind(key, mouseAllowed, keyboard, mouse) {
			return true
		}
	}
	return false
}
func physicalBind(key config.BindKey, mouseAllowed bool, keyboard func(int32) bool, mouse func(rl.MouseButton) bool) bool {
	if code, ok := bindKeyboard[key]; ok {
		return keyboard != nil && keyboard(code)
	}
	if mouseAllowed && mouse != nil {
		for _, m := range bindMouse {
			if m.key == key {
				return mouse(m.button)
			}
		}
	}
	return false
}
func BindPressed(action config.BindAction, mouseAllowed bool) bool {
	if motion.unfocused || bindingCaptureSuppress {
		return false
	}
	return bindingActive(activeBindings, action, mouseAllowed, rl.IsKeyPressed, rl.IsMouseButtonPressed)
}
func BindDown(action config.BindAction, mouseAllowed bool) bool {
	if motion.unfocused || bindingCaptureSuppress {
		return false
	}
	return bindingActive(activeBindings, action, mouseAllowed, rl.IsKeyDown, rl.IsMouseButtonDown)
}

// Only these physical top-row keys are advertised as fixed choice selectors.
// A keypad binding, for example, remains a normal independent control.
func choiceNumberKey(code int32) bool { return code >= rl.KeyOne && code <= rl.KeyThree }

func choiceBindingPressed(b config.Bindings, action config.BindAction, keyPressed func(int32) bool) bool {
	return bindingActive(b, action, false, func(code int32) bool {
		return !choiceNumberKey(code) && keyPressed(code)
	}, nil)
}

func pauseBindingPressed(b config.Bindings, choiceDigits bool, keyPressed func(int32) bool) bool {
	if keyPressed(rl.KeyEscape) {
		return true
	}
	if choiceDigits {
		// The fixed 1/2/3 selectors belong to a choice window, even if a
		// player binds one of them to Pause.
		return choiceBindingPressed(b, config.BindPause, keyPressed)
	}
	return bindingActive(b, config.BindPause, false, keyPressed, nil)
}

func PausePressed() bool {
	return !motion.unfocused && !bindingCaptureSuppress && pauseBindingPressed(activeBindings, false, rl.IsKeyPressed)
}

// ChoicePausePressed preserves Escape and other alternate Pause inputs, but
// never steals an advertised 1/2/3 selection from an active choice window.
// Ordinary pause/settings/map navigation continues to use PausePressed.
func ChoicePausePressed() bool {
	return !motion.unfocused && !bindingCaptureSuppress && pauseBindingPressed(activeBindings, true, rl.IsKeyPressed)
}

func skillBind(slot p.AbilitySlot) config.BindAction {
	switch slot {
	case p.SlotQ:
		return config.BindSkillQ
	case p.SlotE:
		return config.BindSkillE
	default:
		return config.BindSkillR
	}
}

func bindKeyLabel(key config.BindKey) string {
	switch key {
	case "":
		return "—"
	case "MouseLeft":
		return altarText("LMB", "ЛКМ")
	case "MouseRight":
		return altarText("RMB", "ПКМ")
	case "MouseMiddle":
		return altarText("MMB", "СКМ")
	case "Mouse4":
		return altarText("Mouse 4", "Мышь 4")
	case "Mouse5":
		return altarText("Mouse 5", "Мышь 5")
	case "Space":
		return altarText("Space", "Пробел")
	case "Escape":
		return "Esc"
	case "LeftShift":
		return altarText("L Shift", "Л Shift")
	case "RightShift":
		return altarText("R Shift", "П Shift")
	case "LeftControl":
		return altarText("L Ctrl", "Л Ctrl")
	case "RightControl":
		return altarText("R Ctrl", "П Ctrl")
	case "LeftAlt":
		return altarText("L Alt", "Л Alt")
	case "RightAlt":
		return altarText("R Alt", "П Alt")
	case "Up":
		return altarText("Up", "Вверх")
	case "Down":
		return altarText("Down", "Вниз")
	case "Left":
		return altarText("Left", "Влево")
	case "Right":
		return altarText("Right", "Вправо")
	case "Minus":
		return "-"
	case "Equal":
		return "="
	case "Comma":
		return ","
	case "Period":
		return "."
	case "Slash":
		return "/"
	case "Semicolon":
		return ";"
	case "Apostrophe":
		return "'"
	case "LeftBracket":
		return "["
	case "RightBracket":
		return "]"
	case "Backslash":
		return "\\"
	case "Grave":
		return "`"
	case "KPAdd":
		return "Num +"
	case "KPSubtract":
		return "Num -"
	case "KPMultiply":
		return "Num *"
	case "KPDivide":
		return "Num /"
	case "KPDecimal":
		return "Num ."
	}
	if strings.HasPrefix(string(key), "KP") {
		return "Num " + string(key)[2:]
	}
	return string(key)
}
func bindingLabels(keys [config.BindSlots]config.BindKey) string {
	list := make([]string, 0, config.BindSlots)
	left, right := false, false
	for _, k := range keys {
		left = left || k == "LeftShift"
		right = right || k == "RightShift"
	}
	both := false
	for _, k := range keys {
		if k == "" {
			continue
		}
		if left && right && (k == "LeftShift" || k == "RightShift") {
			if !both {
				list = append(list, "Shift")
				both = true
			}
			continue
		}
		list = append(list, bindKeyLabel(k))
	}
	return strings.Join(list, " / ")
}
func BindLabel(action config.BindAction) string {
	if action >= config.BindCount {
		return ""
	}
	return bindingLabels(activeBindings[action])
}
func bindPrimary(action config.BindAction) string {
	for _, k := range activeBindings[action] {
		if k != "" {
			return bindKeyLabel(k)
		}
	}
	return ""
}
func bindControlName(action config.BindAction) string {
	names := [config.BindCount][2]string{{"Move forward", "Вперёд"}, {"Move backward", "Назад"}, {"Move left", "Влево"}, {"Move right", "Вправо"}, {"Basic attack", "Обычная атака"}, {"Dash", "Рывок"}, {"Ability slot 1", "Способность 1"}, {"Ability slot 2", "Способность 2"}, {"Ability slot 3", "Способность 3"}, {"Interact", "Взаимодействие"}, {"Inventory", "Инвентарь"}, {"Map", "Карта"}, {"Training menu", "Меню полигона"}, {"Center map on hero", "Карта: к герою"}, {"Pause / Back", "Пауза / Назад"}, {"Screenshot", "Снимок экрана"}}
	if action >= config.BindCount {
		return ""
	}
	return altarText(names[action][0], names[action][1])
}

// Physical buttons only, including buttons that are not currently assigned.
func AnyBindMouseDown() bool {
	for _, m := range bindMouse {
		if rl.IsMouseButtonDown(m.button) {
			return true
		}
	}
	return false
}

// Logical backend state is a second barrier after the physical focus probe,
// and a best-effort fallback where that probe is unavailable. Called only
// during focus reacquisition, not to monitor ordinary or unfocused input.
func AnyReportedControlDown() bool {
	if AnyBindMouseDown() || rl.IsKeyDown(rl.KeyEnter) || rl.IsKeyDown(rl.KeyBackspace) {
		return true
	}
	for _, key := range bindKeyboard {
		if rl.IsKeyDown(key) {
			return true
		}
	}
	return false
}
