package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	_ "embed"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"strings"
)

var bone = rgb(0xf5e9d1)

func caption(label string, x, y, width, size int32, c color.RGBA) {
	r := []rune(strings.Join(strings.Fields(label), " "))
	if len(r) > 128 {
		r = append(r[:125], '.', '.', '.')
	}
	for size > 15 && textWidth(string(r), size) > width {
		size--
	}
	if textWidth(string(r), size) > width {
		for len(r) > 0 && textWidth(string(r)+"...", size) > width {
			r = r[:len(r)-1]
		}
		r = append(r, '.', '.', '.')
	}
	centerText(string(r), x, y, size, c)
}
func ornament(x, y, half int32) {
	rl.DrawRectangle(x-half, y, half*2, 1, uiBronze)
	rl.DrawPoly(rl.Vector2{X: float32(x), Y: float32(y)}, 4, 8, 0, gold)
	rl.DrawPoly(rl.Vector2{X: float32(x), Y: float32(y)}, 4, 4, 0, ink)
}
func heading(title string, x, y int32) {
	centerText(title, x, y, 30, bone)
	ornament(x, y+39, 144)
}
func action(id string, x, y, w, h int32, label string, active, enabled bool) bool {
	hot := enabled && over(x, y, w, h)
	s := buttonStyle(id, hot, active && enabled)
	bg := uiMix(uiMix(rgb(0x202934), gold, s.active), rgb(0xffdf98), s.hover)
	// Interpolating both colours would make them identical mid-transition.
	fg := bone
	if int(bg.R)*3+int(bg.G)*6+int(bg.B) >= 1220 {
		fg = ink
	}
	if !enabled {
		bg, fg = rgb(0x151b24), mist
	}
	rl.DrawRectangle(x, y, w, h, bg)
	s.gleam(x, y, w, h)
	if s.active > 0 && enabled {
		rl.DrawPoly(rl.Vector2{X: float32(x + 16), Y: float32(y + h/2)}, 4, 5*s.active, 0, fg)
	}
	caption(label, x+w/2, y+h/2-10, w-44, 20, fg)
	return hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}

//go:embed hero_portraits.png
var heroPortraitPNG []byte

// Square portraits are packed left to right at their native UI size.
var heroPortraitIndex = map[p.ClassID]int{p.Guardian: 0, p.Ranger: 1, p.Cleric: 2}

func heroEmblem(x, y int32, id p.ClassID) {
	index, ok := heroPortraitIndex[id]
	if !ok {
		return
	}
	if motion.portraits.ID == 0 {
		img := rl.LoadImageFromMemory(".png", heroPortraitPNG, int32(len(heroPortraitPNG)))
		if !rl.IsImageValid(img) {
			return
		}
		motion.portraits = rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
	}

	// Echo the diamond dividers used by the menu headings.
	fade := rl.Fade(uiBronze, 0)
	rl.DrawRectangleGradientH(x-86, y, 50, 1, fade, uiBronze)
	rl.DrawRectangleGradientH(x+36, y, 50, 1, uiBronze, fade)
	for _, dx := range []int32{-45, 45} {
		at := rl.Vector2{X: float32(x + dx), Y: float32(y)}
		rl.DrawPoly(at, 4, 5, 0, gold)
		rl.DrawPoly(at, 4, 3, 0, ink)
	}

	size := float32(motion.portraits.Height)
	src := rl.Rectangle{X: float32(index) * size, Width: size, Height: size}
	pos := rl.Vector2{X: float32(x) - size/2, Y: float32(y) - size/2}
	rl.DrawTextureRec(motion.portraits, src, pos, rl.White)
}

func (m *Menu) ResetOverlay() {
	m.soundOptions, m.soundDrag = false, 0
	m.inventory, m.direct, m.confirm, m.options, m.Resume = false, false, false, false, false
	m.drag = noSlider
	m.ResetSkillSelection()
	m.CancelRelicSelection()
	m.bindings = bindingPanel{}
}
func (m *Menu) OpenInventory(direct bool) { m.inventory = true; m.direct = direct }
func (m *Menu) Back() {
	switch {
	case m.soundOptions:
		m.soundOptions, m.soundDrag = false, 0
	case m.bindings.open:
		m.bindings.back()
	case m.confirm:
		m.confirm = false
	case m.options:
		m.options = false
		m.drag = noSlider
	case m.previewRelic != 0 || m.selectedRelic != 0:
		m.CancelRelicSelection()
	case m.skillSelection != (slotSelection{}):
		m.ResetSkillSelection()
	case m.inventory && !m.direct:
		m.inventory = false
	default:
		m.ResetOverlay()
		m.Resume = true
	}
}
func (m *Menu) InventoryVisible() bool { return m.inventory }
func (m *Menu) InventoryMovementAllowed() bool {
	return m.inventory && !m.options && !m.confirm && !m.bindings.open
}
func (m *Menu) InventoryKey() {
	if m.options || m.confirm || m.InventoryBlocked && !m.inventory {
		return
	}
	if m.inventory {
		m.Back()
	} else {
		m.OpenInventory(false)
	}
}

func (m *Menu) Overlay(hero p.PlayerState, send func(p.Action)) {
	id := "pause"
	switch {
	case m.options:
		id = "settings"
	case m.inventory:
		id = "inventory"
	case m.confirm:
		id = "leave"
	}
	uiWindow(id, func() { m.overlayContents(hero, send) })
}
func (m *Menu) overlayContents(hero p.PlayerState, send func(p.Action)) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	x, y := w/2, h/2
	if m.options && m.drag == saturationSlider {
		// Reveal the actual dungeon during the drag, keeping the control
		// exactly under the pointer until the button is released.
		panel(x-242, y+saturationY-22, 484, 44, uiBronze)
		m.displaySlider(saturationSlider, x, y+saturationY)
		return
	}
	rl.DrawRectangle(0, 0, w, h, rl.Fade(ink, .88))
	switch {
	case m.options:
		m.controls(true, x, y, 540)
	case m.inventory:
		width := min(960, w-40)
		left := x - width/2
		panel(left, y-242, width, 484, uiBronze)
		drawText(altarText("Inventory", "Инвентарь"), left+20, y-233, 28, bone)
		shards := 0
		if hero.Relics != nil {
			shards = hero.Relics.Shards
		}
		relicIcon(shardIcon, x-70, y-217, .76)
		centerText(fmt.Sprintf(altarText("Shards   %d", "Осколки   %d"), shards), x+10, y-227, 19, gold)
		back := action("inventory.back", left+width-180, y-236, 168, 38, "Esc  ·  "+Text("Back"), false, true)
		if back {
			m.Back()
		}
		m.drawSkillPanel(hero, left, y-192, width, send)
	case m.confirm:
		heading(altarText("Leave lobby?", "Покинуть лобби?"), x, y-100)
		if action("exit.cancel", x-213, y, 207, 48, Text("Cancel"), true, true) {
			m.confirm = false
		}
		if action("exit.leave", x+6, y, 207, 48, Text("Leave lobby"), false, true) {
			m.Leave = true
		}
	default:
		heading("DungeonForge", x, y-211)
		for i, label := range []string{Text("Resume"), altarText("Inventory", "Инвентарь") + "   ·   " + bindPrimary(config.BindInventory), Text("Settings"), Text("Leave lobby")} {
			if i == 1 && m.InventoryBlocked {
				reason := altarText("Inventory unavailable", "Инвентарь недоступен")
				if hero.Dead {
					reason = altarText("Unavailable while dead", "Недоступно после смерти")
				}
				if m.RunEnded {
					reason = altarText("Run ended", "Забег завершён")
				}
				label = reason
			}
			if action(fmt.Sprint("pause.", i), x-165, y-149+int32(i)*54, 330, 46, label, i == 0, i != 1 || !m.InventoryBlocked) {
				switch i {
				case 0:
					m.Resume = true
				case 1:
					m.OpenInventory(false)
				case 2:
					m.options = true
				case 3:
					m.confirm = true
				}
			}
		}
		m.copySeed(x, y+86)
		caption(Text("Online game  /  The world keeps moving"), x, y+149, 700, 19, gold)
	}
}

func heroSummary(hero p.PlayerState, x, y, width int32) {
	mid := x + width/2
	heroEmblem(mid, y+56, hero.Class)
	caption(Text(config.Classes[hero.Class].Name), mid, y+101, width, 23, bone)
	caption(hero.Name, mid, y+131, width-16, 16, mist)
	r := hero.Resources
	centerText(fmt.Sprintf("HP  %.0f / %.0f", r.HP, r.MaxHP), mid, y+163, 17, bone)
	centerText(fmt.Sprintf("%s  %.0f / %.0f", altarText("Mana", "Мана"), r.Mana, r.MaxMana), mid, y+185, 17, bone)
	if r.MaxOrdinary > 0 {
		caption(fmt.Sprintf("%s  %d/%d  ·  %d/%d", altarText("Charges", "Заряды"), r.Ordinary, r.MaxOrdinary, r.Heavy, r.MaxHeavy), mid, y+207, width-8, 16, bone)
	}
	ornament(mid, y+243, width/2-24)
	title := altarText("Passive", "Пассивка")
	desc := altarText("No passive yet", "Пассивка ещё не выбрана")
	if a := hero.Awakening; a != nil && a.Current.ID != "" {
		title = passiveTitle(a.Current)
		desc = passiveDescription(a.Current)
		if warning := passiveWarning(a.Current, hero.Skills); warning != "" {
			desc = warning + ". " + desc
		}
	}
	caption(title, mid, y+264, width-14, 18, gold)
	fitDescription(desc, mid, y+295, width-22, 16, 104)
}
func CanOpenInventory(s p.Snapshot, hero p.PlayerState, present, choosing, deal bool) bool {
	return present && !choosing && !deal && !hero.Dead && !s.Defeat && !s.Victory && s.WaitingHost == 0
}
