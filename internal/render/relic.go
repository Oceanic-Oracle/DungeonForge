package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"slices"
)

func relicName(k p.Relic, rank uint8) string {
	return Text([...]string{"", "Steel Feather", "Ash Cloak", "Sundial", "Hunter's Fang", "Stone Seal", "Amber Vessel", "Wind Spurs", "Hunter's Tip"}[k]) + " " + [...]string{"", "I", "II", "III"}[rank]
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
	case d.ShardDelta > 0:
		label = "+1 shard"
	case d.ShardDelta < 0:
		return relicName(d.Kind, d.Rank) + " — " + fmt.Sprintf(Text("Upgrade (-%d)"), -d.ShardDelta)
	case d.Equipped:
		label = "Equipped"
	case d.Previous >= d.Rank:
		label = "Duplicate"
	case d.Previous > 0:
		label = "Upgraded"
	}
	return relicName(d.Kind, d.Rank) + " — " + Text(label)
}

func (m *Menu) CancelRelicSelection() {
	m.selectedRelic, m.previewRelic = 0, 0
}

func (m *Menu) reservePage(r *p.Relics, spares []p.Relic, delta int) int {
	index := max(0, slices.Index(spares, m.reserveKind))
	m.reserveKind = 0
	if len(spares) > 0 {
		index = (index + delta + len(spares)) % len(spares)
		m.reserveKind = spares[index]
	}
	if delta != 0 || r.Locked || m.relicRevision != r.Revision || (m.selectedRelic != 0 && m.selectedRelic != m.reserveKind) {
		m.CancelRelicSelection()
	}
	m.relicRevision = r.Revision
	return index
}

func (m *Menu) drawRelics(r *p.Relics, x, y, width int32, send func(p.Action)) {
	cx := x + width/2
	delta := 0
	var spares []p.Relic
	for k := p.Feather; k < p.RelicCount; k++ {
		if r.Best[k] != 0 && !slices.Contains(r.Slots[:], k) {
			spares = append(spares, k)
		}
	}
	if len(spares) > 1 {
		if button(x+10, y+49, 36, 30, "<", false) {
			delta = -1
		}
		if button(x+width-46, y+49, 36, 30, ">", false) {
			delta = 1
		}
	}
	index := m.reservePage(r, spares, delta)
	reserve := m.reserveKind
	hint := "Equipped"
	switch {
	case r.Locked:
		hint = "Equipment locked"
	case m.selectedRelic != 0:
		hint = "Select a slot to replace"
	case r.Complete():
		hint = "Collection complete"
	case len(spares) > 1:
		hint = "Reserve  ·  Click item to equip"
	case reserve != 0:
		hint = "Click the reserve relic to equip"
	}
	rewardLine(fmt.Sprintf(Text("Shards %d   Cost %d"), r.Shards, config.RelicUpgradeCost), cx, y+47, width-20, 16, gold)
	rewardLine(Text(hint), cx, y+65, width-96, 14, mist)
	rows := [4]p.Relic{r.Slots[0], r.Slots[1], r.Slots[2], reserve}
	for i, k := range rows {
		top := y + 84 + int32(i)*50
		label := fmt.Sprintf("%d", i+1)
		spare := i == len(r.Slots)
		if spare {
			label = Text("Reserve")
			if len(spares) > 1 {
				label = fmt.Sprintf("%d/%d", index+1, len(spares))
			}
		}
		edge := uiBronze
		clickable := reserve != 0 && !r.Locked && (spare || m.selectedRelic != 0)
		rowWidth := width - 20
		canPreview := k != 0 && r.Best[k] < 3 && !r.Locked
		if canPreview {
			rowWidth -= 92
		}
		hot := clickable && over(x+10, top, rowWidth, 48)
		if hot || spare && m.selectedRelic != 0 {
			edge = gold
		}
		panel(x+10, top, rowWidth, 48, edge)
		rewardLine(label, x+42, top+5, 56, 15, gold)
		if k == 0 {
			if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				send(p.Action{Kind: p.ActionEquip, Relic: reserve, Choice: i, RelicRevision: r.Revision})
				m.CancelRelicSelection()
			}
			centerText(Text("Empty"), cx+32, top+15, 16, mist)
			continue
		}
		rewardLine(relicName(k, r.Best[k]), x+40+rowWidth/2, top+4, rowWidth-66, 17, white)
		rewardLine(relicEffect(k, r.Best[k]), x+10+rowWidth/2, top+26, rowWidth-6, 15, mist)
		if canPreview && button(x+width-99, top, 89, 48, Text("Improve"), m.previewRelic == k) {
			m.selectedRelic = 0
			m.previewRelic = k
		}
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			m.previewRelic = 0
			if spare && m.selectedRelic == 0 {
				m.selectedRelic = k
			} else {
				if !spare {
					send(p.Action{Kind: p.ActionEquip, Relic: reserve, Choice: i, RelicRevision: r.Revision})
				}
				m.selectedRelic = 0
			}
		}
	}
	if k := m.previewRelic; k != 0 {
		next := r.Best[k] + 1
		rewardLine(relicName(k, next), cx, y+292, width-16, 18, gold)
		rewardLine(relicEffect(k, next), cx, y+316, width-16, 16, white)
		if button(cx+4, y+354, width/2-14, 36, Text("Cancel"), false) {
			m.CancelRelicSelection()
		}
		if r.Shards < config.RelicUpgradeCost {
			rewardLine(Text("Need more shards"), cx-width/4, y+364, width/2-16, 15, mist)
		} else if button(x+10, y+354, width/2-14, 36, Text("Confirm"), true) {
			send(p.Action{Kind: p.ActionImproveRelic, Relic: k, RelicRevision: r.Revision})
			m.CancelRelicSelection()
		}
		return
	}
	const count = 3
	last := max(0, (len(r.History)-1)/count)
	if m.relicPage > 0 && button(x+10, y+286, 36, 28, "<", false) {
		m.relicPage--
	}
	if m.relicPage < last && button(x+width-46, y+286, 36, 28, ">", false) {
		m.relicPage++
	}
	m.relicPage = min(last, m.relicPage)
	rewardLine(fmt.Sprintf("%s  %d/%d", Text("Reward history"), m.relicPage+1, last+1), cx, y+291, width-96, 16, gold)
	for i := 0; i < count; i++ {
		idx := len(r.History) - 1 - m.relicPage*count - i
		if idx < 0 {
			break
		}
		rewardLine(relicResult(r.History[idx]), cx, y+322+int32(i)*25, width-20, 16, white)
	}
}
