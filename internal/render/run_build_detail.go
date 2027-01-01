package render

import (
	"fmt"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type historyBuildTab uint8

const (
	buildSlots historyBuildTab = iota
	buildFountains
	buildModifiers
	buildPageSize = 5
)

type historyBuildView struct {
	runID uint64
	tab   historyBuildTab
	page  int
}

func (m *Menu) historyBuildRecord() (config.RunRecord, bool) {
	row, ok := m.History[m.historyBuild.runID]
	if !ok || row.RunID == 0 || row.RunID != m.historyBuild.runID || row.RunID != m.historySelected || !m.historyOpen || m.journalOpen || m.statsClass != "" && row.Hero.Class != m.statsClass {
		return config.RunRecord{}, false
	}
	return row, true
}

func (m *Menu) closeHistoryBuild() {
	id := m.historyBuild.runID
	m.historyBuild = historyBuildView{}
	// A newly saved run may have shifted the selected row to the next page.
	// Preserve its identity under the same filter, never the old row index.
	for i, row := range historyRows(m.History, m.statsClass) {
		if row.RunID == id {
			m.historySelected, m.runPage = id, i/runHistoryPageSize
			return
		}
	}
	m.historySelected = 0
}

func (m *Menu) historyBuildTab(tab historyBuildTab) {
	if m.historyBuild.tab != tab {
		m.historyBuild.tab, m.historyBuild.page = tab, 0
	}
}

// A historical receipt is valid even if the ability no longer exists in the
// current catalogue. Only names are looked up; never reconstruct a historical
// description, rarity, magnitude or loadout from the current definitions.
func historyBuildSkillName(class p.ClassID, id p.SkillID) string {
	switch id {
	case p.BasicAttack:
		return Text("Basic attack")
	case p.Dash:
		return Text("Dash")
	}
	if a, ok := config.Classes[class].Abilities[id]; ok && a.Name != "" {
		return Text(a.Name)
	}
	return altarText("Not in catalog: ", "Вне каталога: ") + string(id)
}

func historyBuildSlotName(i int) string {
	// These are the saved logical positions Q/E/R, not historical input
	// bindings or the bindings of the person browsing today's history.
	return fmt.Sprintf(altarText("Slot %d", "Слот %d"), i+1)
}

func historyBuildPosition(b *config.RunBuild, id p.SkillID) string {
	if id == p.BasicAttack || id == p.Dash {
		return altarText("Base action", "Базовое действие")
	}
	for i, s := range b.Slots {
		if id != "" && s.Skill == id {
			return historyBuildSlotName(i)
		}
	}
	return altarText("Not equipped", "Не в слотах")
}

func historyBuildModCount(b *config.RunBuild, id p.SkillID) int {
	count := 0
	for _, u := range b.FinalModifiers {
		if u.Ability == id {
			count++
		}
	}
	return count
}

func historyBuildOffSlotCount(b *config.RunBuild) int {
	count := 0
	for _, u := range b.FinalModifiers {
		if u.Ability == p.BasicAttack || u.Ability == p.Dash {
			continue
		}
		equipped := false
		for _, slot := range b.Slots {
			if slot.Skill == u.Ability {
				equipped = true
				break
			}
		}
		if !equipped {
			count++
		}
	}
	return count
}

func historyBuildUsage(row config.RunRecord, id p.SkillID) string {
	// The statistics refer to the entire run, not to the time that this
	// ability was in a particular slot or the time that a modifier was held.
	return fmt.Sprintf(altarText("Mods %d  ·  Casts %d", "Улучш. %d  ·  Примен. %d"), historyBuildModCount(row.Build, id), row.Hero.Skills[id].Casts)
}

func historyBuildPages(total, page int) (clamped, pages, start, end int) {
	pages = max(1, (total+buildPageSize-1)/buildPageSize)
	clamped = max(0, min(page, pages-1))
	start = clamped * buildPageSize
	end = min(total, start+buildPageSize)
	return
}

func (m *Menu) drawRunBuildDetail(row config.RunRecord, x, y int32) {
	tr := altarText
	choicePanel(x-376, y-245, 752, 490, uiBronze)
	rewardLine(tr("RUN BUILD", "СБОРКА ЗАБЕГА"), x-155, y-229, 370, 26, gold)
	if button("history.build.back", x+181, y-235, 175, 34, tr("Esc · Back to history", "Esc · К истории"), false) || uiKeyPressed(rl.KeyEscape) {
		m.closeHistoryBuild()
		return
	}
	known := row.Build.Known()
	outcome := tr("Defeat", "Поражение")
	if row.Won {
		outcome = tr("Victory", "Победа")
	}
	meta := fmt.Sprintf("%s  ·  %s  ·  %s", Text(config.Classes[row.Hero.Class].Name), outcome, time.Unix(row.Finished, 0).Format("02.01 15:04"))
	if known {
		meta += fmt.Sprintf(tr("  ·  Final level %d", "  ·  Уровень в конце %d"), row.Build.Level)
	}
	caption(meta, x, y-196, 712, 17, bone)
	m.drawHistorySeedLine(row, x-356, y-179, 508)
	caption(historyMapLabel(row.Layout), x, y-145, 692, 15, mist)
	if !known {
		centerText(tr("Build not recorded", "Сборка не записана"), x, y-26, 24, gold)
		fitDescription(tr("No reliable build receipt is available for this run. Its recorded statistics and seed are still available.", "Для этого забега нет достоверной записи сборки. Его сохранённая статистика и сид по-прежнему доступны."), x, y+13, 620, 18, 68)
		return
	}
	for i, label := range []string{tr("Final slots", "Итоговые слоты"), tr("Fountain cards", "Карты фонтанов"), tr("Final modifiers", "Итоговые улучшения")} {
		tab := historyBuildTab(i)
		if button(fmt.Sprintf("history.build.tab.%d", tab), x-356+int32(i)*238, y-125, 234, 34, label, m.historyBuild.tab == tab) {
			m.historyBuildTab(tab)
		}
	}
	switch m.historyBuild.tab {
	case buildFountains:
		m.drawBuildFountains(row, x, y)
	case buildModifiers:
		m.drawBuildModifiers(row, x, y)
	default:
		m.drawBuildSlots(row, x, y)
	}
	caption(tr("Names from the current catalog · rarity at recording.", "Названия из текущего каталога · редкость на момент записи."), x, y+214, 700, 15, mist)
}

func (m *Menu) drawBuildSlots(row config.RunRecord, x, y int32) {
	tr := altarText
	for i, slot := range row.Build.Slots {
		left := x - 356 + int32(i)*238
		const width = int32(234)
		edge := uiBronze
		if slot.Skill != "" {
			edge = rewardEdge(slot.Rarity)
		}
		choicePanel(left, y-79, width, 105, edge)
		caption(historyBuildSlotName(i), left+width/2, y-73, width-12, 16, mist)
		if slot.Skill == "" {
			caption(tr("Empty at finish", "Пусто в конце"), left+width/2, y-37, width-18, 18, bone)
			continue
		}
		caption(historyBuildSkillName(row.Hero.Class, slot.Skill), left+width/2, y-48, width-16, 18, bone)
		caption(Text(slot.Rarity), left+width/2, y-23, width-16, 16, edge)
		caption(historyBuildUsage(row, slot.Skill), left+width/2, y+1, width-12, 15, white)
	}
	for i, id := range []p.SkillID{p.BasicAttack, p.Dash} {
		left := x - 356 + int32(i)*359
		choicePanel(left, y+38, 353, 65, uiBronze)
		caption(historyBuildSkillName(row.Hero.Class, id), left+176, y+46, 337, 18, bone)
		caption(historyBuildUsage(row, id), left+176, y+73, 337, 16, white)
	}
	caption(fmt.Sprintf(tr("Final modifiers: %d · On skills not in final slots: %d", "Итоговых улучшений: %d · На навыках вне слотов: %d"), len(row.Build.FinalModifiers), historyBuildOffSlotCount(row.Build)), x, y+118, 700, 17, gold)
	caption(tr("Recorded casts cover the whole run, not time in a particular slot.", "Записанные применения — за весь забег, не за время в отдельном слоте."), x, y+164, 700, 16, mist)
	caption(tr("Saved slots 1/2/3 are positions, not key bindings.", "Слоты 1/2/3 — сохранённые позиции, а не назначения клавиш."), x, y+188, 700, 15, mist)
}

func historyBuildCardLabels(class p.ClassID, b *config.RunBuild, card config.RunBuildCard) (kind, name, rarity, position string) {
	tr := altarText
	switch card.Kind {
	case "skill":
		kind = tr("Skill", "Навык")
	case "modifier":
		kind = tr("Modifier", "Улучшение")
	case "stat":
		kind, name = tr("Stat", "Параметр"), tr("Health", "Здоровье")
		if card.Stat == "resource" {
			name = tr("Class resource", "Ресурс класса")
		}
		return kind, name, "—", "—"
	}
	return kind, historyBuildSkillName(class, card.Skill), Text(card.Rarity), historyBuildPosition(b, card.Skill)
}

func (m *Menu) buildPageButtons(x, y int32, pages int, prefix string) {
	if pages <= 1 {
		return
	}
	if button(prefix+".prev", x-114, y, 60, 29, "<", false) && m.historyBuild.page > 0 {
		m.historyBuild.page--
	}
	if button(prefix+".next", x+54, y, 60, 29, ">", false) && m.historyBuild.page+1 < pages {
		m.historyBuild.page++
	}
	centerText(fmt.Sprintf("%d / %d", m.historyBuild.page+1, pages), x, y+6, 17, gold)
}

func (m *Menu) drawBuildFountains(row config.RunRecord, x, y int32) {
	tr := altarText
	cards := row.Build.FountainCards
	page, pages, start, end := historyBuildPages(len(cards), m.historyBuild.page)
	m.historyBuild.page = page
	left := x - 356
	columns := [...]int32{20, 97, 290, 494, 625}
	widths := [...]int32{34, 110, 260, 120, 157}
	head := [...]string{"#", tr("Type", "Тип"), tr("Reward / target", "Награда / цель"), tr("Rarity", "Редкость"), tr("At finish", "В конце")}
	for i, label := range head {
		caption(label, left+columns[i], y-85, widths[i], 15, gold)
	}
	for i, card := range cards[start:end] {
		top := y - 61 + int32(i)*36
		rl.DrawRectangle(left, top, 712, 32, rgb(0x1d2b3b))
		edge := uiBronze
		if card.Kind != "stat" {
			edge = rewardEdge(card.Rarity)
		}
		rl.DrawRectangle(left, top, 3, 32, edge)
		kind, name, rarity, pos := historyBuildCardLabels(row.Hero.Class, row.Build, card)
		for j, label := range [...]string{fmt.Sprint(start + i + 1), kind, name, rarity, pos} {
			tint := white
			if j == 3 {
				tint = edge
			}
			caption(label, left+columns[j], top+7, widths[j], 16, tint)
		}
	}
	if len(cards) == 0 {
		centerText(tr("No fountain cards accepted in this run", "В этом забеге не принято карт фонтанов"), x, y+6, 20, mist)
	}
	m.buildPageButtons(x, y+132, pages, "history.build.fountain")
	caption(fmt.Sprintf(tr("Accepted fountain cards: %d · The starting draft is not recorded here.", "Принято карт фонтанов: %d · Стартовый выбор здесь не записывается."), len(cards)), x, y+164, 700, 16, gold)
	caption(tr("At finish describes the target's final position, not when it was acquired.", "«В конце» — итоговая позиция цели, не момент получения."), x, y+188, 700, 15, mist)
}

func (m *Menu) drawBuildModifiers(row config.RunRecord, x, y int32) {
	tr := altarText
	mods := row.Build.FinalModifiers
	page, pages, start, end := historyBuildPages(len(mods), m.historyBuild.page)
	m.historyBuild.page = page
	left := x - 356
	columns := [...]int32{207, 473, 631}
	widths := [...]int32{396, 126, 152}
	for i, label := range [...]string{tr("Target", "Цель"), tr("Rarity", "Редкость"), tr("At finish", "В конце")} {
		caption(label, left+columns[i], y-85, widths[i], 15, gold)
	}
	for i, mod := range mods[start:end] {
		top := y - 61 + int32(i)*36
		edge := rewardEdge(mod.Rarity)
		rl.DrawRectangle(left, top, 712, 32, rgb(0x1d2b3b))
		rl.DrawRectangle(left, top, 3, 32, edge)
		caption(historyBuildSkillName(row.Hero.Class, mod.Ability), left+columns[0], top+7, widths[0], 16, white)
		caption(Text(mod.Rarity), left+columns[1], top+7, widths[1], 16, edge)
		caption(historyBuildPosition(row.Build, mod.Ability), left+columns[2], top+7, widths[2], 16, white)
	}
	if len(mods) == 0 {
		centerText(tr("No modifiers in the final build", "В итоговой сборке нет улучшений"), x, y+6, 20, mist)
	}
	m.buildPageButtons(x, y+132, pages, "history.build.modifier")
	caption(fmt.Sprintf(tr("Recorded final modifiers: %d", "Записано итоговых улучшений: %d"), len(mods)), x, y+164, 700, 16, gold)
	caption(tr("Includes retained modifiers for skills not equipped at finish.", "Включены сохранившиеся улучшения навыков вне итоговых слотов."), x, y+188, 700, 15, mist)
}
