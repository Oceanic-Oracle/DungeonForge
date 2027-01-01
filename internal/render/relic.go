package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"slices"
)

func relicRank(rank uint8) string { return [...]string{"", "I", "II", "III"}[rank] }
func relicName(k p.Relic, rank uint8) string {
	return Text([...]string{"", "Steel Feather", "Ash Cloak", "Sundial", "Hunter's Fang", "Stone Seal", "Amber Vessel", "Wind Spurs", "Hunter's Tip"}[k]) + " " + relicRank(rank)
}
func relicEffect(k p.Relic, rank uint8) string {
	n := config.RelicPercent[k][rank]
	switch k {
	case p.Feather:
		return fmt.Sprintf(Text("Basic attack damage +%d%%"), n)
	case p.Cloak:
		return fmt.Sprintf(Text("Enemy projectile damage -%d%%"), n)
	case p.Sundial:
		return fmt.Sprintf(Text("Dash cooldown -%d%%"), n)
	case p.StoneSeal:
		return fmt.Sprintf(Text("First HP hit per fight -%d%%"), n)
	case p.AmberVessel:
		return fmt.Sprintf(Text("Combat mana regen +%d%%"), n)
	case p.WindSpurs:
		return fmt.Sprintf(Text("Combat dash: speed +%d%% for %ds"), n, config.SpursDuration)
	case p.HunterTip:
		return fmt.Sprintf(Text("Basic hit +%d%% at full HP"), n)
	case p.Fang:
		return fmt.Sprintf(Text("Basic hit +%d%% at %d%% HP or less"), n, config.FangHealthPercent)
	}
	return ""
}
func relicResult(d p.RelicDrop) string {
	label := "In reserve"
	switch {
	case d.Dismantled:
		return relicName(d.Kind, d.Rank) + " · " + altarText("Dismantled", "Разобрано") + " · " + Text("+1 shard")
	case d.ShardDelta > 0:
		return relicName(d.Kind, d.Previous) + " · " + Text("Duplicate") + " · " + Text("+1 shard")
	case d.ShardDelta < 0:
		return relicName(d.Kind, d.Previous) + " → " + relicRank(d.Rank) + " · " + fmt.Sprintf(Text("Upgrade (-%d)"), -d.ShardDelta)
	case d.Equipped:
		label = "Equipped"
	case d.Previous >= d.Rank:
		return relicName(d.Kind, d.Previous) + " · " + Text("Collection complete") + " +0"
	case d.Previous > 0:
		label = "Upgraded"
	}
	return relicName(d.Kind, d.Rank) + " — " + Text(label)
}

func (m *Menu) CancelRelicSelection() {
	m.relicDrag = 0
	m.selectedRelic, m.previewRelic, m.relicSlot, m.dismantlingRelic = 0, 0, 0, false
}

func waitRelic() string {
	return altarText("Waiting for server…", "Ожидание ответа сервера…")
}

func (m *Menu) RejectRelic() {
	if m.relicPending {
		m.relicPending = false
		m.CancelRelicSelection()
		m.relicError = altarText("Rejected. Check items and shards.", "Отказ. Проверьте предметы и осколки.")
	}
}

func (m *Menu) syncRelics(r *p.Relics) {
	if m.relicRevision != r.Revision {
		m.relicPending = false
		m.relicRevision = r.Revision
		m.relicError = ""
		m.relicPage = 0
		m.CancelRelicSelection()
	}
	if r.Locked {
		m.CancelRelicSelection()
	}
	if m.focusRelic == 0 || m.focusRelic < p.RelicCount && r.Best[m.focusRelic] == 0 {
		m.focusRelic = 0
		for _, k := range r.Slots {
			if k != 0 {
				m.focusRelic = k
				break
			}
		}
	}
}

func (m *Menu) startSwap(r *p.Relics) {
	m.selectedRelic = m.focusRelic
	m.relicSlot = slices.Index(r.Slots[:], m.focusRelic) + 1
}

func (m *Menu) pickRelic(r *p.Relics, k p.Relic, slot int) {
	m.relicError = ""
	if m.selectedRelic != 0 {
		if slot > 0 && !slices.Contains(r.Slots[:], m.selectedRelic) {
			m.relicSlot = slot
		}
		if slot == 0 && k != chainsIcon && slices.Contains(r.Slots[:], m.selectedRelic) {
			m.focusRelic = k
		}
		return
	}
	if k != 0 {
		m.focusRelic = k
		m.previewRelic, m.dismantlingRelic = 0, false
	}
}

func (m *Menu) drawRelics(hero p.PlayerState, x, y, width int32, send func(p.Action)) {
	r := hero.Relics
	if r == nil {
		r = &p.Relics{}
	}
	if m.focusRelic == chainsIcon && !hero.Deal.Chains {
		m.focusRelic = 0
	}
	m.syncRelics(r)
	var spares []p.Relic
	for k := p.Feather; k < p.RelicCount; k++ {
		if r.Best[k] != 0 && !slices.Contains(r.Slots[:], k) {
			spares = append(spares, k)
		}
	}
	if m.focusRelic == 0 && hero.Deal.Chains && len(spares) == 0 {
		m.focusRelic = chainsIcon
	}
	if m.focusRelic == 0 && len(spares) > 0 {
		m.focusRelic = spares[0]
	}
	left := width * 52 / 100
	available := !m.RunEnded && !hero.Dead && !r.Locked && !m.relicPending
	if !available || motion.unfocused {
		m.relicDrag = 0
	}
	if rl.IsMouseButtonPressed(rl.MouseButtonRight) {
		m.CancelRelicSelection()
	}
	swapping := m.selectedRelic != 0
	fromSlot := swapping && slices.Contains(r.Slots[:], m.selectedRelic)
	dragSlot := slices.Contains(r.Slots[:], m.relicDrag)
	short := func(k p.Relic) string {
		if k == 0 {
			return Text("Empty")
		}
		if k == chainsIcon {
			return altarText("Chains", "Цепи")
		}
		return altarText([...]string{"", "Feather", "Cloak", "Sundial", "Fang", "Seal", "Vessel", "Spurs", "Tip"}[k], [...]string{"", "Перо", "Плащ", "Часы", "Клык", "Печать", "Сосуд", "Шпоры", "Наконечник"}[k])
	}
	card := func(k p.Relic, slot int, bx, by, w, h int32) {
		target := k != chainsIcon && (swapping && (slot > 0) != fromSlot || m.relicDrag != 0 && (slot > 0) != dragSlot)
		hot := over(bx, by, w, h) && !m.relicPending && (target || !swapping && k != 0)
		active := k != 0 && k == m.focusRelic || m.relicSlot > 0 && slot == m.relicSlot
		style := buttonStyle(fmt.Sprint("relic.", slot, ".", k), hot, active)
		edge := uiBronze
		if target {
			edge = rgb(0x74d9cb)
		}
		if active || hot {
			edge = gold
		}
		panel(bx, by, w, h, edge)
		if active {
			rl.DrawRectangle(bx+1, by+1, w-2, h-2, rl.Fade(gold, .11))
			rl.DrawRectangle(bx, by+h-3, w, 3, gold)
		}
		style.gleam(bx, by, w, h)
		if slot > 0 {
			drawText(fmt.Sprint(slot), bx+7, by+5, 16, mist)
		}
		if k != 0 {
			relicIcon(k, bx+w/2, by+h/2-7, float32(h-41)/44)
			if k != chainsIcon {
				rank := relicRank(r.Best[k])
				drawText(rank, bx+w-7-textWidth(rank, 15), by+5, 15, gold)
			}
		} else {
			centerText("+", bx+w/2, by+13, 29, uiBronze)
		}
		caption(short(k), bx+w/2, by+h-24, w-6, 17, white)
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			if available && !swapping && k != 0 && k != chainsIcon {
				m.relicDrag = k
			}
			m.pickRelic(r, k, slot)
		}
		if hot && target && available && m.relicDrag != 0 && rl.IsMouseButtonReleased(rl.MouseButtonLeft) {
			m.focusRelic = m.relicDrag
			m.startSwap(r)
			m.pickRelic(r, k, slot)
		}
	}
	count := int32(3)
	if hero.Deal.Chains {
		count++
	}
	drawText(Text("Equipped"), x+14, y+55, 19, gold)
	step := (left - 18) / count
	for i, k := range r.Slots {
		card(k, i+1, x+12+int32(i)*step, y+82, step-6, 96)
	}
	if hero.Deal.Chains {
		card(chainsIcon, 0, x+12+3*step, y+82, step-6, 96)
	}
	drawText(fmt.Sprintf("%s   %d", Text("Reserve"), len(spares)), x+14, y+191, 19, gold)
	step = (left - 18) / 4
	for i, k := range spares {
		card(k, 0, x+12+int32(i%4)*step, y+217+int32(i/4)*87, step-6, 81)
	}
	if len(spares) == 0 {
		caption(altarText("Reserve is empty", "Запас пуст"), x+left/2, y+264, left-30, 18, mist)
	}
	if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		m.relicDrag = 0
	}
	if m.relicDrag != 0 {
		k := m.relicDrag
		defer func() { relicIcon(k, rl.GetMouseX()+16, rl.GetMouseY()+14, .73) }()
	}
	hint := altarText("Drag to swap   ·   Right click to cancel", "Перетащите для замены   ·   ПКМ для отмены")
	if !available {
		hint = altarText("Select a relic to inspect", "Выберите реликвию для осмотра")
	}
	caption(hint, x+left/2, y+396, left-18, 16, mist)
	x += left
	width -= left + 12
	cx := x + width/2
	panel(x, y+54, width, 363, uiBronze)
	k := m.focusRelic
	if k != 0 {
		relicIcon(k, x+29, y+79, .8)
		drawText(short(k), x+54, y+68, 19, gold)
	}
	state := Text("Reserve")
	if slices.Contains(r.Slots[:], k) {
		state = Text("Equipped")
	}
	if k == chainsIcon {
		state = Text("Until run end")
	}
	if k != 0 {
		drawText(state, x+width-17-textWidth(state, 16), y+70, 16, mist)
	}
	rl.DrawRectangle(x+13, y+101, width-26, 1, uiBronze)
	line := func(t string, top int32) { caption(t, cx, y+top, width-26, 17, white) }
	label := func(t string, top int32) { caption(t, cx, y+top, width-26, 21, gold) }
	if k == 0 {
		label(altarText("No relics yet", "Пока нет реликвий"), 181)
		line(altarText("Clear a dangerous room for a chest.", "Зачистите опасный зал, чтобы найти сундук."), 223)
		line(altarText("Duplicates give a shard.", "За повторную находку вы получите осколок."), 255)
		return
	}
	if k == chainsIcon {
		relicIcon(k, cx, y+159, 1.55)
		label(Text("Martyr's Chains"), 213)
		line(Text("Combat: -15% damage taken, -10% walk speed"), 249)
		line(Text("Dash unchanged. No HP cost."), 282)
		return
	}
	rank := r.Best[k]
	label(relicName(k, rank), 116)
	fitDescription(relicEffect(k, rank), cx, y+149, width-32, 18, 44)
	reason := ""
	switch {
	case m.RunEnded:
		reason = altarText("Run ended", "Забег завершён")
	case hero.Dead:
		reason = altarText("Unavailable while dead", "Недоступно после смерти")
	case r.Locked:
		reason = altarText("Unavailable in combat", "Недоступно в бою")
	case m.relicPending:
		reason = waitRelic()
	}
	if m.relicError != "" {
		line(m.relicError, 286)
	}
	half := (width - 34) / 2
	confirm := func(a p.Action) {
		by, label := y+354, altarText("Confirm", "Применить")
		if a.Kind == p.ActionDismantleRelic {
			// The original full-width Dismantle button occupies y+366..402.
			// Destructive confirmation must occupy a disjoint row, just as
			// the chest's preview does. A second click at the original
			// position cannot send the irreversible action.
			by, label = y+314, altarText("Disassemble", "Разобрать")
		}
		if button("relic.cancel", x+22+half, by, half, 44, Text("Cancel"), false) {
			m.CancelRelicSelection()
			return
		}
		if a.Kind != "" && action("relic.confirm", x+12, by, half, 44, label, true, true) {
			a.RelicRevision = r.Revision
			m.relicPending = true
			m.relicError = ""
			m.CancelRelicSelection()
			send(a)
		}
	}
	if available && m.selectedRelic != 0 {
		if m.relicSlot == 0 || slices.Contains(r.Slots[:], k) {
			prompt := Text("Select a slot to replace")
			if fromSlot {
				prompt = altarText("Choose from reserve", "Выберите предмет из запаса")
			}
			label(prompt, 224)
			confirm(p.Action{})
			return
		}
		old := r.Slots[m.relicSlot-1]
		label(fmt.Sprintf(altarText("Replace slot %d", "Замена в ячейке %d"), m.relicSlot), 195)
		if old == 0 {
			line(Text("Empty"), 239)
		} else {
			line(relicName(old, r.Best[old]), 230)
			fitDescription(relicEffect(old, r.Best[old]), cx, y+257, width-26, 17, 44)
			line(Text("Removed item goes to reserve"), 314)
		}
		confirm(p.Action{Kind: p.ActionEquip, Relic: k, Choice: m.relicSlot - 1})
		return
	}
	if available && m.previewRelic == k && m.dismantlingRelic {
		label(altarText("Dismantle this relic?", "Разобрать эту реликвию?"), 202)
		line(fmt.Sprintf(altarText("Shards   %d → %d", "Осколки   %d → %d"), r.Shards, r.Shards+1), 244)
		line(altarText("The item and its rank will be lost.", "Предмет и его ранг будут потеряны."), 290)
		confirm(p.Action{Kind: p.ActionDismantleRelic, Relic: k})
		return
	}
	cost := config.RelicUpgradeCost
	if rank < 3 {
		rl.DrawRectangle(x+13, y+190, width-26, 1, uiBronze)
		label(fmt.Sprintf(altarText("Next rank   %s", "Следующий ранг   %s"), relicRank(rank+1)), 201)
		fitDescription(relicEffect(k, rank+1), cx, y+231, width-26, 17, 45)
		if m.relicError == "" {
			if r.Shards < cost {
				line(fmt.Sprintf(altarText("Need %d more shards", "Не хватает осколков   %d"), cost-r.Shards), 281)
			} else {
				line(fmt.Sprintf(altarText("Shards   %d → %d", "Осколки   %d → %d"), r.Shards, r.Shards-cost), 281)
			}
		}
		if available && m.previewRelic == k {
			confirm(p.Action{Kind: p.ActionImproveRelic, Relic: k})
			return
		}
	} else {
		label(altarText("Maximum rank", "Максимальный ранг"), 211)
	}
	if !available {
		label(reason, 348)
		return
	}
	equipped := slices.Contains(r.Slots[:], k)
	swap := Text("Equip")
	if equipped {
		swap = Text("Replace")
	}
	swapWidth := half
	if rank >= 3 {
		swapWidth = width - 24
	}
	if action("relic.swap", x+12, y+313, swapWidth, 43, swap, true, !equipped || len(spares) > 0) {
		m.startSwap(r)
		m.relicError = ""
	}
	if rank < 3 && action("relic.improve", x+22+half, y+313, half, 43, fmt.Sprintf("%s  -%d", Text("Improve"), cost), false, r.Shards >= cost) {
		m.previewRelic = k
		m.relicError = ""
	}
	if button("relic.dismantle", x+12, y+366, width-24, 36, altarText("Dismantle   +1 shard", "Разобрать   +1 осколок"), false) {
		m.previewRelic, m.dismantlingRelic, m.relicError = k, true, ""
	}
}

func (m *Menu) relicLedger(r *p.Relics, x, y, width int32) {
	var history []p.RelicDrop
	if r != nil {
		history = r.History
	}
	if len(history) == 0 {
		centerText(Text("No rewards yet"), x+width/2, y+209, 20, mist)
		return
	}
	const pageSize = 7
	last := (len(history) - 1) / pageSize
	m.relicPage = min(m.relicPage, last)
	if m.relicPage > 0 && button("relic.prev", x+14, y+373, 110, 36, Text("Back"), false) {
		m.relicPage--
	}
	if m.relicPage < last && button("relic.next", x+width-124, y+373, 110, 36, Text("Next"), false) {
		m.relicPage++
	}
	centerText(fmt.Sprintf("%d / %d", m.relicPage+1, last+1), x+width/2, y+382, 18, gold)
	for i := range pageSize {
		idx := len(history) - 1 - m.relicPage*pageSize - i
		if idx < 0 {
			break
		}
		d := history[idx]
		top := y + 54 + int32(i)*44
		if i%2 == 0 {
			rl.DrawRectangle(x+12, top, width-24, 42, ink)
		}
		relicIcon(d.Kind, x+43, top+21, .78)
		drawText(relicResult(d), x+80, top+11, 18, white)
		if d.ShardDelta != 0 {
			relicIcon(shardIcon, x+width-46, top+21, .69)
		}
	}
}
