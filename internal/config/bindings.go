package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Physical controls are independent of protocol action names/ability slots.
// A fixed-size array keeps ClientSettings comparable (settings changes are
// detected every frame) while readable JSON permits editing/backups.
type BindAction uint8

const (
	BindForward BindAction = iota
	BindBackward
	BindLeft
	BindRight
	BindAttack
	BindDash
	BindSkillQ
	BindSkillE
	BindSkillR
	BindInteract
	BindInventory
	BindMap
	BindTraining
	BindMapCenter
	BindPause
	BindScreenshot
	BindCount
)
const BindSlots = 3

type BindKey string
type Bindings [BindCount][BindSlots]BindKey

var bindNames = [BindCount]string{"forward", "backward", "left", "right", "attack", "dash", "skill_q", "skill_e", "skill_r", "interact", "inventory", "map", "training", "map_center", "pause", "screenshot"}

func (a BindAction) String() string {
	if a >= BindCount {
		return "unknown"
	}
	return bindNames[a]
}

func DefaultBindings() Bindings {
	return Bindings{
		BindForward: {"W"}, BindBackward: {"S"}, BindLeft: {"A"}, BindRight: {"D"}, BindAttack: {"MouseLeft"},
		BindDash: {"Space", "LeftShift", "RightShift"}, BindSkillQ: {"Q"}, BindSkillE: {"E"}, BindSkillR: {"R"}, BindInteract: {"F"},
		BindInventory: {"I"}, BindMap: {"M"}, BindTraining: {"T"}, BindMapCenter: {"C"}, BindPause: {"Escape"}, BindScreenshot: {"F10"},
	}
}

func (k BindKey) Mouse() bool { return strings.HasPrefix(string(k), "Mouse") }

func ValidBindKey(key BindKey) bool {
	s := string(key)
	if len(s) == 1 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= '0' && s[0] <= '9')) {
		return true
	}
	for _, k := range []BindKey{"Space", "Escape", "Tab", "Up", "Down", "Left", "Right", "LeftShift", "RightShift", "LeftControl", "RightControl", "LeftAlt", "RightAlt", "Home", "End", "PageUp", "PageDown", "Insert", "Delete", "Minus", "Equal", "Comma", "Period", "Slash", "Semicolon", "Apostrophe", "LeftBracket", "RightBracket", "Backslash", "Grave", "KP0", "KP1", "KP2", "KP3", "KP4", "KP5", "KP6", "KP7", "KP8", "KP9", "KPAdd", "KPSubtract", "KPMultiply", "KPDivide", "KPDecimal", "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12", "MouseLeft", "MouseRight", "MouseMiddle", "Mouse4", "Mouse5"} {
		if key == k {
			return true
		}
	}
	return false
}

func (a BindAction) AllowsMouse() bool { return a <= BindInteract }

func (b Bindings) Conflict(action BindAction, slot int, key BindKey) (BindAction, int, bool) {
	if key == "" {
		return 0, 0, false
	}
	for a := BindAction(0); a < BindCount; a++ {
		for j, k := range b[a] {
			if k == key && (a != action || j != slot) {
				return a, j, true
			}
		}
	}
	return 0, 0, false
}
func validForAction(action BindAction, key BindKey) bool {
	return key == "" || ValidBindKey(key) && (!key.Mouse() || action.AllowsMouse()) && (key != "Escape" || action == BindPause)
}

// Invalid hand-edited files reset only bindings; display/audio/language
// settings remain intact. Never load a conflict or an unbound action.
func (b Bindings) Valid() bool {
	var seen = map[BindKey]bool{}
	for a := BindAction(0); a < BindCount; a++ {
		n := 0
		for _, k := range b[a] {
			if !validForAction(a, k) {
				return false
			}
			if k != "" {
				if seen[k] {
					return false
				}
				seen[k] = true
				n++
			}
		}
		if n == 0 {
			return false
		}
	}
	return true
}
func (b Bindings) Normalized() Bindings {
	if !b.Valid() {
		return DefaultBindings()
	}
	return b
}

// Conflict-safe edit; the caller can present the conflicting control rather
// than silently stealing its key. Optional alternatives may be cleared.
func (b *Bindings) Set(action BindAction, slot int, key BindKey) error {
	if action >= BindCount || slot < 0 || slot >= BindSlots || !validForAction(action, key) {
		return fmt.Errorf("invalid binding")
	}
	if _, _, ok := b.Conflict(action, slot, key); ok {
		return fmt.Errorf("binding conflict")
	}
	next := *b
	next[action][slot] = key
	if next[action] == ([BindSlots]BindKey{}) {
		return fmt.Errorf("at least one binding required")
	}
	*b = next
	return nil
}
func (b Bindings) MarshalJSON() ([]byte, error) {
	b = b.Normalized()
	m := make(map[string][BindSlots]BindKey, int(BindCount))
	for a := BindAction(0); a < BindCount; a++ {
		m[a.String()] = b[a]
	}
	return json.Marshal(m)
}
func (b *Bindings) UnmarshalJSON(data []byte) error {
	// A legacy or partially authored object starts from defaults. Malformed
	// binding data cannot make the rest of client.json unreadable.
	*b = DefaultBindings()
	var values map[string][]BindKey
	if json.Unmarshal(data, &values) != nil {
		return nil
	}
	for a := BindAction(0); a < BindCount; a++ {
		if keys, ok := values[a.String()]; ok {
			if len(keys) > BindSlots {
				*b = DefaultBindings()
				return nil
			}
			b[a] = [BindSlots]BindKey{}
			copy(b[a][:], keys)
		}
	}
	*b = b.Normalized()
	return nil
}
