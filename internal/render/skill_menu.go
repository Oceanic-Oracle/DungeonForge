package render

import (
	"fmt"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type slotSelection struct {
	selected, pressed protocol.AbilitySlot
}

func (m *Menu) ResetSkillSelection() { m.skillSelection = slotSelection{} }

// A release on another slot completes a drag. A click leaves the source
// selected until the next click, including when moving into an empty slot.
func (s *slotSelection) update(p protocol.PlayerState, hot protocol.AbilitySlot, down, up bool) (protocol.Action, bool) {
	if down {
		s.pressed = hot
		if hot == "" {
			s.selected = ""
		}
	}
	if !up || s.pressed == "" {
		return protocol.Action{}, false
	}
	from := s.pressed
	s.pressed = ""
	if hot == from {
		if s.selected == "" && p.Skills[from] != "" {
			s.selected = from
			return protocol.Action{}, false
		}
		from = s.selected
	}
	s.selected = ""
	if hot == "" || from == hot || p.Skills[from] == "" {
		return protocol.Action{}, false
	}
	return protocol.Action{Kind: protocol.ActionSwapSkills, Slot: from, TargetSlot: hot}, true
}

func (m *Menu) drawSkillPanel(p protocol.PlayerState, x, y, width int32, send func(protocol.Action)) {
	panel(x, y, width, 408, uiBronze)
	cx := x + width/2
	centerText(Text("Skills"), cx, y+16, 26, gold)
	rewardLine(Text("Drag a skill or click two slots"), cx, y+50, width-20, 16, mist)
	w := (width - 40) / 3
	var hot protocol.AbilitySlot
	for i, slot := range skillSlots {
		if over(x+12+int32(i)*(w+8), y+78, w, 100) {
			hot = slot
		}
	}
	if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		m.ResetSkillSelection()
	}
	s := &m.skillSelection
	if action, ok := s.update(p, hot, rl.IsMouseButtonPressed(rl.MouseButtonLeft), rl.IsMouseButtonReleased(rl.MouseButtonLeft)); ok {
		send(action)
	}
	for i, slot := range skillSlots {
		left := x + 12 + int32(i)*(w+8)
		mid := left + w/2
		a := view.Assigned(p, slot)
		edge := rewardEdge(a.Rarity)
		panel(left, y+78, w, 100, edge)
		if hot == slot || s.selected == slot || s.pressed == slot {
			rl.DrawRectangle(left+1, y+79, w-2, 98, rl.Fade(gold, .15))
			rl.DrawRectangle(left, y+175, w, 3, gold)
		}
		centerText(string(slot), mid, y+83, 19, gold)
		name := Text("Empty")
		if id := p.Skills[slot]; id != "" {
			name = Text(a.Name)
			spellIcon(mid, y+127, p.Class, skillIcon[id], edge)
		}
		rewardLine(name, mid, y+151, w-6, 16, white)
	}
	rl.DrawRectangle(x+12, y+192, width-24, 1, uiBronze)
	drawText(Text("Reward history"), x+14, y+205, 19, gold)
	level := fmt.Sprintf(Text("Level %d"), p.Level)
	drawText(level, x+width-14-textWidth(level, 18), y+205, 18, white)
	if len(p.RewardHistory) == 0 {
		centerText(Text("No rewards yet"), cx, y+277, 17, mist)
	}
	for i, reward := range p.RewardHistory {
		title, desc, rarity, _ := rewardInfo(p, reward, false)
		row := y + 236 + int32(i)*27
		drawText(fmt.Sprint(i+1), x+15, row, 16, mist)
		rl.DrawRectangle(x+36, row, 3, 17, rewardEdge(rarity))
		if reward.Upgrade.Ability != "" {
			title += " / " + Text(rarity)
			if over(x+12, row-3, width-24, 24) {
				panel(x+10, y+77, width-20, 104, rewardEdge(rarity))
				rewardLine(title, cx, y+84, width-32, 17, gold)
				rewardDescription(desc, cx, y+111, width-38)
			}
		}
		rewardLine(title, cx+18, row, width-60, 16, white)
	}
	if id := p.Skills[s.pressed]; id != "" && hot != s.pressed {
		mx, my := rl.GetMouseX(), rl.GetMouseY()
		rl.DrawCircle(mx, my, 24, ink)
		spellIcon(mx, my, p.Class, skillIcon[id], gold)
	}
}
