package render

import (
	"fmt"
	"slices"
	"strings"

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

const (
	historyPageSize = 6
	historyTop      = 250
	historyStep     = 20
	historyNav      = 371
)

func (m *Menu) ResetRewardHistory() {
	m.showLedger = false
	m.historyPage = 0
	m.upgrades = false
	m.showRelics = false
	m.relicPage = 0
	m.focusRelic = 0
	m.relicPending = false
	m.relicError = ""
	m.CancelRelicSelection()
}

func (m *Menu) historyRange(count, move int) (first, end, pages int) {
	pages = max(1, (count+historyPageSize-1)/historyPageSize)
	m.historyPage = max(0, min(m.historyPage+move, pages-1))
	first = m.historyPage * historyPageSize
	return first, min(first+historyPageSize, count), pages
}

func historyRowY(y int32, slot int) int32 { return y + historyTop + int32(slot)*historyStep }

func historyHover(first, end int, x, y, width int32, mouse rl.Vector2) int {
	if mouse.X < float32(x+12) || mouse.X >= float32(x+width-12) {
		return -1
	}
	top := float32(historyRowY(y, 0) - 1)
	if mouse.Y < top || mouse.Y >= top+float32((end-first)*historyStep) {
		return -1
	}
	return first + int((mouse.Y-top)/historyStep)
}

func (m *Menu) drawSkillPanel(p protocol.PlayerState, x, y, width int32, send func(protocol.Action)) {
	cx := x + width/2
	tab := (width - 32) / 3
	if action("inventory.hero", x+10, y+6, tab, 36, altarText("Hero & skills", "Герой и навыки"), !m.showRelics && !m.showLedger, true) {
		m.showRelics, m.showLedger = false, false
		m.CancelRelicSelection()
	}
	if action("inventory.relics", x+16+tab, y+6, tab, 36, Text("Relics"), m.showRelics, true) {
		m.showRelics, m.showLedger = true, false
		m.ResetSkillSelection()
	}
	if action("inventory.ledger", x+22+2*tab, y+6, tab, 36, altarText("Relic history", "История реликвий"), m.showLedger, true) {
		m.showLedger, m.showRelics = true, false
		m.CancelRelicSelection()
		m.ResetSkillSelection()
	}
	if m.showLedger {
		m.relicLedger(p.Relics, x, y, width)
		return
	}
	if m.showRelics {
		m.drawRelics(p, x, y, width, send)
		return
	}
	side := width / 3
	heroSummary(p, x, y+30, side)
	x += side
	width -= side
	cx = x + width/2
	rl.DrawRectangle(x, y+60, 1, 341, uiBronze)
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
		style := buttonStyle("bind."+string(slot), hot == slot, false)
		style.gleam(left, y+78, w, 100)
		if s.selected == slot || s.pressed == slot {
			rl.DrawRectangle(left+1, y+79, w-2, 98, rl.Fade(gold, .15))
			rl.DrawRectangle(left, y+175, w, 3, gold)
		}
		caption(BindLabel(skillBind(slot)), mid, y+83, w-10, 19, gold)
		name := Text("Empty")
		if id := p.Skills[slot]; id != "" {
			name = Text(a.Name)
			spellIcon(mid, y+127, p.Class, skillIcon[id], edge)
		}
		rewardLine(name, mid, y+151, w-6, 16, white)
	}
	rl.DrawRectangle(x+12, y+192, width-24, 1, uiBronze)
	history := p.RewardHistory
	if button("history.list", x+12, y+196, 168, 28, Text("Reward history"), !m.upgrades) {
		m.upgrades = false
		m.historyPage = 0
	}
	if button("history.upgrades", x+184, y+196, 149, 28, altarText("Upgrades", "Улучшения"), m.upgrades) {
		m.upgrades = true
		m.historyPage = 0
	}
	if m.upgrades {
		history = nil
		for u, owned := range p.Upgrades {
			if owned {
				history = append(history, protocol.Reward{Upgrade: u})
			}
		}
		slices.SortFunc(history, func(a, b protocol.Reward) int {
			if a.Upgrade.Ability != b.Upgrade.Ability {
				return strings.Compare(string(a.Upgrade.Ability), string(b.Upgrade.Ability))
			}
			return strings.Compare(a.Upgrade.Rarity, b.Upgrade.Rarity)
		})
	}
	level := fmt.Sprintf(Text("Level %d"), p.Level)
	drawText(level, x+width-14-textWidth(level, 18), y+205, 18, white)
	if p.Deal.Chains {
		rewardLine(Text("Martyr's Chains"), cx, y+228, width-20, 16, rgb(0xd0a6e2))
	} else if p.Deal.Declined && p.Deal.Upgrade.Ability == "" {
		rewardLine(Text("Declined"), cx, y+228, width-20, 16, rgb(0xd0a6e2))
	} else if p.Deal.Resolved() {
		title, _, _, _ := rewardInfo(p, protocol.Reward{Upgrade: p.Deal.Upgrade}, false)
		label := Text("Declined")
		if p.Deal.Accepted {
			label = Text("-20 max HP")
		}
		rewardLine(label+" / "+title+" / "+Text("Epic"), cx, y+228, width-20, 16, rgb(0xd0a6e2))
	}
	if len(history) == 0 {
		centerText(Text("No rewards yet"), cx, y+277, 17, mist)
	}
	first, end, pages := m.historyRange(len(history), 0)
	if pages > 1 {
		move := 0
		if first > 0 && button("history.prev", x+12, y+historyNav, 94, 28, Text("Back"), false) {
			move = -1
		}
		if end < len(history) && button("history.next", x+width-106, y+historyNav, 94, 28, Text("Next"), false) {
			move = 1
		}
		if move != 0 {
			first, end, pages = m.historyRange(len(history), move)
		}
		centerText(fmt.Sprintf("%d / %d", m.historyPage+1, pages), cx, y+historyNav+5, 18, gold)
	}
	hover := historyHover(first, end, x, y, width, rl.GetMousePosition())
	hintID := ""
	if hover >= 0 {
		hintID = fmt.Sprint("history.", m.upgrades, ".", hover)
	}
	showHint := motion.hint(hintID)
	for i := first; i < end; i++ {
		reward := history[i]
		title, desc, rarity, _ := rewardInfo(p, reward, false)
		row := historyRowY(y, i-first)
		drawText(fmt.Sprint(i+1), x+15, row, 16, mist)
		rl.DrawRectangle(x+36, row, 3, 17, rewardEdge(rarity))
		if reward.Upgrade.Ability != "" {
			title += " / " + Text(rarity)
			if showHint && hover == i {
				panel(x+10, y+77, width-20, 104, rewardEdge(rarity))
				rewardLine(title, cx, y+84, width-32, 17, gold)
				rewardDescription(desc, cx, y+111, width-38)
			}
		}
		rewardLine(title, cx+18, row, width-60, 16, white)
	}
	// Inspect an equipped skill without beginning a swap. Its tooltip uses
	// the whole history pane, not a one-line truncation above the slot.
	if id := p.Skills[hot]; id != "" && s.pressed == "" && motion.hint("inventory.skill."+string(id)) {
		lines := skillTooltip(p, id, view.Assigned(p, hot))
		contentWidth := width - 44
		size := int32(16)
		var heights []int32
		var total int32
		for ; size >= 11; size-- {
			heights = heights[:0]
			total = 0
			for _, line := range lines {
				ht := int32(len(wrapSkillText(line, contentWidth, size)))*(size+3) + 2
				heights = append(heights, ht)
				total += ht
			}
			if total <= 194 || size == 11 {
				break
			}
		}
		panel(x+9, y+191, width-18, 210, uiBronze)
		top := y + 198
		for i, line := range lines {
			fitDescription(line, cx, top, contentWidth, size, heights[i])
			top += heights[i]
		}
	}
	if id := p.Skills[s.pressed]; id != "" && hot != s.pressed {
		mx, my := rl.GetMouseX(), rl.GetMouseY()
		rl.DrawCircle(mx, my, 24, ink)
		spellIcon(mx, my, p.Class, skillIcon[id], gold)
	}
}
