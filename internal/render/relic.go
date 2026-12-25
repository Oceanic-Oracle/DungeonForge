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
	left := width * 54 / 100
	cx := x + left/2
	rewardLine(Text("Equipped"), cx, y+48, left-24, 16, gold)
	swapping := m.selectedRelic != 0
	fromSlot := swapping && slices.Contains(r.Slots[:], m.selectedRelic)
	card := func(k p.Relic, slot int, bx, by, w, h int32) {
		target := swapping && k != chainsIcon && (slot > 0) != fromSlot
		enabled := !m.relicPending && (target || !swapping && k != 0)
		id := fmt.Sprint("relic.", slot, ".", k)
		lift := motion.lift(id)
		by -= lift
		h += lift
		hot := enabled && over(bx, by, w, h)
		style := buttonStyle(id, hot, false)
		active := k != 0 && k == m.focusRelic || slot > 0 && slot == m.relicSlot
		edge := uiBronze
		if target {
			edge = rgb(0x82c9bf)
		}
		edge = uiMix(edge, gold, style.hover)
		if active {
			edge = gold
		}
		panel(bx, by, w, h, edge)
		style.gleam(bx, by, w, h)
		if active {
			rl.DrawRectangle(bx+2, by+2, w-4, h-4, rl.Fade(gold, .14))
		}
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			m.pickRelic(r, k, slot)
		}
		if slot > 0 {
			centerText(fmt.Sprint(slot), bx+12, by+4, 15, mist)
		}
		name := Text("Empty")
		if k == chainsIcon {
			name = altarText("Chains", "Цепи")
		} else if k != 0 {
			name = altarText([...]string{"", "Feather", "Cloak", "Sundial", "Fang", "Seal", "Vessel", "Spurs", "Tip"}[k], [...]string{"", "Перо", "Плащ", "Часы", "Клык", "Печать", "Сосуд", "Шпоры", "Наконечник"}[k])
			centerText(relicRank(r.Best[k]), bx+w-15, by+4, 14, gold)
		}
		if k != 0 {
			relicIcon(k, bx+w/2, by+h/2-5, float32(h-36)/44)
		}
		rewardLine(name, bx+w/2, by+h-21, w-6, 15, white)
	}
	step := (left - 16) / 4
	for i, k := range r.Slots {
		card(k, i+1, x+10+int32(i)*step, y+69, step-4, 90)
	}
	if hero.Deal.Chains {
		card(chainsIcon, 0, x+10+3*step, y+69, step-4, 90)
	} else {
		panel(x+10+3*step, y+69, step-4, 90, uiBronze)
		rewardLine(altarText("Chains", "Цепи"), x+8+3*step+step/2, y+106, step-8, 16, mist)
	}
	reserve := Text("Reserve")
	if hero.Deal.Chains {
		reserve += "   ·   " + altarText("Chains cannot be removed", "Цепи нельзя снять")
	}
	rewardLine(reserve, cx, y+164, left-20, 16, gold)
	step = (left - 16) / max(5, int32(len(spares)))
	for i, k := range spares {
		card(k, 0, x+10+int32(i)*step, y+186, step-4, 76)
	}
	if len(spares) == 0 {
		rewardLine(altarText("Reserve is empty", "Запас пуст"), cx, y+216, left, 17, mist)
	}
	last := max(0, (len(r.History)-1)/3)
	m.relicPage = min(m.relicPage, last)
	if m.relicPage > 0 && button("relic.prev", x+10, y+271, 36, 26, "<", false) {
		m.relicPage--
	}
	if m.relicPage < last && button("relic.next", x+left-46, y+271, 36, 26, ">", false) {
		m.relicPage++
	}
	rewardLine(fmt.Sprintf("%s   %d/%d", Text("Reward history"), m.relicPage+1, last+1), cx, y+275, left-100, 16, gold)
	for i := 0; i < 3; i++ {
		idx := len(r.History) - 1 - m.relicPage*3 - i
		if idx < 0 {
			break
		}
		d := r.History[idx]
		top := y + 305 + int32(i)*31
		relicIcon(d.Kind, x+28, top+8, .62)
		if d.ShardDelta != 0 {
			relicIcon(shardIcon, x+left-27, top+8, .5)
		}
		rewardLine(relicResult(d), cx, top, left-90, 16, white)
	}
	x += left
	width -= left + 10
	cx = x + width/2
	panel(x, y+51, width, 366, uiBronze)
	line := func(t string, top int32) { rewardLine(t, cx, y+top, width-18, 17, white) }
	relicIcon(shardIcon, x+28, y+76, .82)
	line(fmt.Sprintf(altarText("Shards   %d", "Осколки   %d"), r.Shards), 65)
	hint := altarText("Dismantle: +1 shard. Upgrade: 3 shards", "Разбор: +1 осколок. Улучшение: 3 осколка")
	if m.relicError != "" {
		hint = m.relicError
	}
	rewardLine(hint, cx, y+94, width-14, 16, mist)
	k := m.focusRelic
	if k == 0 {
		line(altarText("No relics yet", "Пока нет реликвий"), 197)
		return
	}
	if k == chainsIcon {
		relicIcon(k, cx, y+162, 1.5)
		line(Text("Martyr's Chains")+" · "+Text("Until run end"), 215)
		line(Text("Combat: -15% damage taken, -10% walk speed"), 250)
		line(Text("Dash unchanged. No HP cost."), 283)
		return
	}
	rank := r.Best[k]
	label := func(t string, top int32) { rewardLine(t, cx, y+top, width-18, 19, gold) }
	label(relicName(k, rank), 125)
	line(relicEffect(k, rank), 155)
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
	if reason != "" {
		label(reason, 309)
		return
	}
	half := (width - 30) / 2
	btn := func(right bool, name string) bool {
		bx := x + 10
		if right {
			bx += half + 10
		}
		return action("relic."+name, bx, y+360, half, 42, Text(name), !right, true)
	}
	confirm := func(a p.Action) {
		if btn(true, "Cancel") {
			m.CancelRelicSelection()
			return
		}
		if a.Kind != "" && btn(false, altarText("Confirm", "Подтвердить")) {
			a.RelicRevision = r.Revision
			m.relicPending = true
			m.relicError = ""
			m.CancelRelicSelection()
			send(a)
		}
	}
	if swapping {
		ready := m.relicSlot > 0 && !slices.Contains(r.Slots[:], k)
		if !ready {
			prompt := Text("Select a slot to replace")
			if fromSlot {
				prompt = altarText("Choose from reserve", "Выберите предмет из запаса")
			}
			label(prompt, 233)
			confirm(p.Action{})
			return
		}
		old := r.Slots[m.relicSlot-1]
		label(fmt.Sprintf("%s   ·   %d", Text("Now"), m.relicSlot), 190)
		if old == 0 {
			line(Text("Empty"), 220)
		} else {
			line(relicName(old, r.Best[old]), 215)
			line(relicEffect(old, r.Best[old]), 239)
			line(Text("Removed item goes to reserve"), 323)
		}
		label(Text("After replacement")+"   ·   "+relicName(k, rank), 267)
		line(relicEffect(k, rank), 293)
		confirm(p.Action{Kind: p.ActionEquip, Relic: k, Choice: m.relicSlot - 1})
		return
	}
	if m.previewRelic == k && m.dismantlingRelic {
		label(altarText("Dismantle this relic?", "Разобрать эту реликвию?"), 193)
		line(fmt.Sprintf(altarText("Shards   %d → %d", "Осколки   %d → %d"), r.Shards, r.Shards+1), 231)
		line(altarText("You will lose this item and its rank.", "Предмет и его ранг будут потеряны."), 267)
		confirm(p.Action{Kind: p.ActionDismantleRelic, Relic: k})
		return
	}
	cost := config.RelicUpgradeCost
	if rank == 3 {
		label(altarText("Maximum rank", "Максимальный ранг"), 215)
	} else {
		label(relicRank(rank)+" → "+relicRank(rank+1), 193)
		line(relicEffect(k, rank+1), 219)
		if r.Shards < cost {
			line(fmt.Sprintf(altarText("Cost %d   ·   Need %d more", "Цена %d   ·   Не хватает %d"), cost, cost-r.Shards), 255)
		} else {
			line(fmt.Sprintf(altarText("Cost %d   ·   Shards %d → %d", "Цена %d   ·   Осколки %d → %d"), cost, r.Shards, r.Shards-cost), 255)
			if m.previewRelic == k {
				confirm(p.Action{Kind: p.ActionImproveRelic, Relic: k})
				return
			}
			if btn(true, "Improve") {
				m.previewRelic = k
				m.relicError = ""
			}
		}
	}
	if len(r.History) > 0 {
		d := r.History[len(r.History)-1]
		if d.Kind == k && d.ShardDelta < 0 && d.Rank == rank {
			line(fmt.Sprintf(altarText("Upgrade %d   ·   %d%% → %d%%", "Улучшение %d   ·   %d%% → %d%%"), d.ShardDelta, config.RelicPercent[k][d.Previous], config.RelicPercent[k][rank]), 282)
		}
	}
	if button("relic.dismantle", x+10, y+314, width-20, 34, altarText("Dismantle   +1 shard", "Разобрать   +1 осколок"), false) {
		m.previewRelic, m.dismantlingRelic, m.relicError = k, true, ""
		return
	}
	swap := "Equip"
	if slices.Contains(r.Slots[:], k) {
		if len(spares) == 0 {
			if len(r.History) == 0 || r.History[len(r.History)-1].Kind != k || r.History[len(r.History)-1].ShardDelta >= 0 {
				line(altarText("No replacement in reserve", "В запасе нет замены"), 282)
			}
			return
		}
		swap = "Replace"
	}
	if btn(false, swap) {
		m.startSwap(r)
		m.relicError = ""
	}
}
