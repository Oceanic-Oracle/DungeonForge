package render

import (
	"fmt"
	"sort"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func statTime(sec int) string {
	if sec >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

type statRow struct {
	label string
	value any
}

func statRows(v p.HeroStats) []statRow {
	tr := altarText
	return []statRow{
		{tr("Damage dealt", "Нанесено урона"), v.Damage},
		{tr("Boss damage", "Урон по боссам"), v.BossDamage},
		{tr("Damage taken", "Получено урона"), v.Taken},
		{tr("Blocked", "Заблокировано"), v.Blocked},
		{tr("Healing", "Лечение"), v.Healing},
		{tr("Kills", "Убийства"), v.Kills},
		{tr("Deaths", "Смерти"), v.Deaths},
		{tr("Relics claimed", "Реликвии"), v.Relics},
		{tr("Mimics slain", "Убито мимиков"), v.Mimics},
	}
}
func statValue(v any) string {
	if n, ok := v.(float32); ok {
		if n == float32(int(n)) {
			return fmt.Sprint(int(n))
		}
		return fmt.Sprintf("%.1f", n)
	}
	return fmt.Sprint(v)
}
func statStripe(x, y, w int32, i int) {
	if i%2 == 0 {
		rl.DrawRectangle(x, y, w, 28, rgb(0x1d2b3b))
	}
}

func (m *Menu) statistics(x, y int32) {
	if m.historyBuild.runID != 0 {
		if row, ok := m.historyBuildRecord(); ok {
			m.drawRunBuildDetail(row, x, y)
			return
		}
		// A changed filter, missing record or stale selection never exposes
		// another run's build.
		m.historyBuild = historyBuildView{}
	}
	tr := altarText
	choicePanel(x-376, y-245, 752, 490, uiBronze)
	centerText(tr("STATISTICS", "СТАТИСТИКА"), x, y-229, 26, gold)
	for i, c := range []p.ClassID{"", p.Guardian, p.Ranger, p.Cleric} {
		label := tr("All classes", "Все классы")
		if c != "" {
			label = Text(config.Classes[c].Name)
		}
		if button("history.class."+string(c), x-356+int32(i)*179, y-190, 175, 35, label, m.statsClass == c) {
			m.statsClass = c
			m.runPage = 0
			m.historySelected = 0
			m.journalPage = 0
		}
	}
	if m.journalOpen {
		m.drawUpgradeJournal(x, y)
	} else if m.historyOpen {
		m.recentRuns(x, y)
	} else {
		c := m.History.Summary(m.statsClass)
		best := "—"
		if c.Wins > 0 {
			best = statTime(c.Best)
		}
		career := []statRow{
			{tr("Runs", "Забеги"), c.Runs}, {tr("Wins", "Победы"), c.Wins}, {tr("Defeats", "Поражения"), c.Runs - c.Wins},
			{tr("Win rate", "Процент побед"), fmt.Sprintf("%.1f%%", 100*float64(c.Wins)/float64(max(c.Runs, 1)))},
			{tr("Total time", "Время в игре"), statTime(c.Seconds)}, {tr("Fastest victory", "Лучшая победа"), best},
			{tr("Rooms cleared", "Зачищено залов"), c.Rooms}, {tr("Morgrave defeated", "Победы над Моргрейвом"), c.Morgrave}, {tr("Lich defeated", "Победы над Личом"), c.Lich},
		}
		for col, rows := range [][]statRow{career, statRows(c.Hero)} {
			left := x - 356 + int32(col)*363
			for i, r := range rows {
				top := y - 137 + int32(i)*30
				statStripe(left, top, 349, i)
				drawText(r.label, left+9, top+4, 17, white)
				rewardLine(statValue(r.value), left+289, top+4, 113, 18, gold)
			}
		}
		caption(tr("Completed campaigns only · Training excluded", "Только завершённые забеги в лабиринте · Без полигона"), x, y+146, 695, 16, mist)
	}
	if !m.journalOpen && (m.HistoryReadProblem || m.HistorySaveProblem) {
		warning := tr("Some run records are unreadable", "Часть итогов не прочитана")
		if m.HistorySaveProblem {
			warning = tr("Run not saved; retrying", "Итог не сохранён; повторяем")
		}
		if m.historyOpen {
			caption(warning, x-241, y+148, 220, 14, rgb(0xffcb91))
		} else {
			caption(warning, x, y+166, 695, 15, rgb(0xffcb91))
		}
	}
	if button("history.overview", x-356, y+185, 175, 40, tr("Overview", "Общая"), !m.historyOpen && !m.journalOpen) {
		m.historyOpen, m.journalOpen = false, false
	}
	if button("history.toggle", x-177, y+185, 175, 40, tr("Run history", "История забегов"), m.historyOpen) {
		m.historyOpen, m.journalOpen = true, false
		m.runPage = 0
		m.historySelected = 0
	}
	if button("history.journal", x+2, y+185, 175, 40, tr("Reward journal", "Журнал наград"), m.journalOpen) {
		m.historyOpen, m.journalOpen = false, true
		m.journalPage = 0
	}
	if button("history.back", x+181, y+185, 175, 40, Text("Back"), false) || uiKeyPressed(rl.KeyEscape) {
		m.historyOpen, m.journalOpen = false, false
		m.Home()
	}
}

const runHistoryPageSize = 5

func historyRows(history config.History, class p.ClassID) []config.RunRecord {
	var rows []config.RunRecord
	for _, v := range history {
		if class == "" || v.Hero.Class == class {
			rows = append(rows, v)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Finished == rows[j].Finished {
			return rows[i].RunID > rows[j].RunID
		}
		return rows[i].Finished > rows[j].Finished
	})
	return rows
}

func (m *Menu) recentRuns(x, y int32) {
	tr := altarText
	rows := historyRows(m.History, m.statsClass)
	columns := []int32{-298, -180, -69, 27, 105, 182, 285}
	row := func(top int32, cells []string, head bool) {
		for j, cell := range cells {
			tint := white
			if head {
				tint = gold
			}
			width := int32(74)
			if j < 3 || j == 6 {
				width = 106
			}
			rewardLine(cell, x+columns[j], top, width, 16, tint)
		}
	}
	row(y-132, []string{tr("Date", "Дата"), tr("Class", "Класс"), tr("Result", "Итог"), tr("Time", "Время"), tr("Rooms", "Залы"), tr("Damage", "Урон"), Text("Seed")}, true)
	pages := max(1, (len(rows)+runHistoryPageSize-1)/runHistoryPageSize)
	m.runPage = max(0, min(m.runPage, pages-1))
	start := m.runPage * runHistoryPageSize
	visible := rows[start:min(len(rows), start+runHistoryPageSize)]
	m.historySelected = historySelection(visible, m.historySelected)
	for i, v := range visible {
		result := tr("Defeat", "Поражение")
		if v.Won {
			result = tr("Victory", "Победа")
		}
		top := y - 101 + int32(i)*32
		hot := over(x-356, top-5, 712, 30)
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			m.historySelected = v.RunID
		}
		statStripe(x-356, top-5, 712, i)
		if m.historySelected == v.RunID {
			rl.DrawRectangle(x-356, top-5, 712, 30, uiSlate)
			rl.DrawRectangleLines(x-356, top-5, 712, 30, gold)
			rl.DrawRectangle(x-354, top-3, 3, 26, gold)
		} else if hot {
			rl.DrawRectangleLines(x-356, top-5, 712, 30, uiBronze)
		}
		row(top, []string{time.Unix(v.Finished, 0).Format("02.01 15:04"), Text(config.Classes[v.Hero.Class].Name), result, statTime(v.Seconds), fmt.Sprint(v.Rooms), statValue(v.Hero.Damage), historyTableSeed(v.Seed)}, false)
	}
	if len(rows) == 0 {
		centerText(tr("No completed runs yet", "Завершённых забегов пока нет"), x, y-15, 19, mist)
	} else {
		for _, v := range visible {
			if v.RunID == m.historySelected {
				m.drawRunHistoryDetail(v, x, y+56)
				break
			}
		}
	}
	if button("history.prev", x-114, y+141, 60, 29, "<", false) && m.runPage > 0 {
		m.runPage--
		m.historySelected = 0
	}
	if button("history.next", x+54, y+141, 60, 29, ">", false) && m.runPage+1 < pages {
		m.runPage++
		m.historySelected = 0
	}
	centerText(fmt.Sprintf("%d / %d", m.runPage+1, pages), x, y+147, 17, gold)
}

type resultView struct{ selected, page int }

func (r *Renderer) drawResults(s p.Snapshot) {
	r.drawResultsWithCompletion(s, "")
}

func victoryCompletionNotice(s p.Snapshot, completion string) string {
	if !s.Victory || s.Defeat || s.Training.Epoch != 0 {
		return ""
	}
	return completion
}

func drawCompletionNotice(completion string, x, y, width int32) {
	if completion != "" {
		caption(Text(completion), x, y, width, 16, gold)
	}
}

func (r *Renderer) drawResultsWithCompletion(s p.Snapshot, completion string) {
	completion = victoryCompletionNotice(s, completion)
	stats := s.Stats
	if stats == nil || len(stats.Heroes) == 0 {
		drawOutcome(s.Victory)
		drawCompletionNotice(completion, int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)+63, 610)
		return
	}
	tr := altarText
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	title, edge := Text("RUN OVER"), rgb(0xf4977a)
	if s.Victory {
		title, edge = Text("DUNGEON COMPLETED"), gold
	}
	rl.DrawRectangle(0, 0, x*2, y*2, rl.Fade(ink, .7))
	choicePanel(x-376, y-245, 752, 490, edge)
	rewardLine(title, x, y-229, 698, 26, edge)
	rewardLine(fmt.Sprintf("%s   ·   %s %d   ·   %s %d", statTime(stats.Seconds), tr("Rooms", "Залы"), stats.Rooms, Text("Seed"), r.Run.Seed), x, y-196, 700, 17, mist)
	heroes := stats.Heroes[:min(len(stats.Heroes), p.MaxParty)]
	view := &r.results
	if view.selected > len(heroes) {
		*view = resultView{}
	}
	width := int32(704 / (len(heroes) + 1))
	for i := 0; i <= len(heroes); i++ {
		label := tr("Party", "Отряд")
		if i > 0 {
			label = Text(config.Classes[heroes[i-1].Class].Name)
		}
		if button(fmt.Sprintf("stats.hero.%d", i), x-352+int32(i)*width, y-163, width-4, 32, label, view.selected == i) {
			view.selected = i
			view.page = 0
		}
	}
	if view.selected == 0 {
		col := int32(488 / (len(heroes) + 1))
		total := p.HeroStats{Name: tr("Total", "Всего")}
		for _, h := range heroes {
			total.Damage += h.Damage
			total.BossDamage += h.BossDamage
			total.Taken += h.Taken
			total.Blocked += h.Blocked
			total.Healing += h.Healing
			total.Kills += h.Kills
			total.Deaths += h.Deaths
			total.Relics += h.Relics
			total.Mimics += h.Mimics
		}
		for i, a := range statRows(total) {
			top := y - 87 + int32(i)*29
			statStripe(x-354, top, 708, i)
			drawText(a.label, x-342, top+4, 17, white)
		}
		for j, h := range append(heroes[:len(heroes):len(heroes)], total) {
			cx := x - 134 + int32(j)*col + col/2
			fg := white
			if j == len(heroes) {
				fg = gold
			}
			caption(h.Name, cx, y-116, col-8, 17, gold)
			for i, a := range statRows(h) {
				rewardLine(statValue(a.value), cx, y-83+int32(i)*29, col-8, 17, fg)
			}
		}
	} else {
		view.skills(heroes[view.selected-1], x, y)
	}
	caption(tr("Choose a hero for skill details   ·   Esc to exit menu", "Выберите героя для разбора навыков   ·   Esc — меню выхода"), x, y+202, 712, 16, mist)
	// The existing footer hint ends before y+220; the panel ends at y+245.
	// Skills pagination and hero rows remain above both lines.
	drawCompletionNotice(completion, x, y+222, 712)
}

func (v *resultView) skills(h p.HeroStats, x, y int32) {
	tr := altarText
	var keys []p.SkillID
	for k := range h.Skills {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := h.Skills[keys[i]], h.Skills[keys[j]]
		if a.Damage == b.Damage {
			return keys[i] < keys[j]
		}
		return a.Damage > b.Damage
	})
	const size = 8
	pages := max(1, (len(keys)+size-1)/size)
	v.page = min(v.page, pages-1)
	fields := []int32{-28, 64, 154, 239, 317}
	for i, t := range []string{tr("Uses", "Примен."), tr("Damage", "Урон"), tr("Healing", "Лечение"), tr("Block", "Блок"), tr("Kills", "Убито")} {
		rewardLine(t, x+fields[i], y-112, 81, 16, gold)
	}
	caption(h.Name, x-211, y-112, 249, 18, gold)
	start := v.page * size
	for i, k := range keys[start:min(start+size, len(keys))] {
		name := Text(config.Classes[h.Class].Abilities[k].Name)
		switch k {
		case p.BasicAttack:
			name = tr("Basic attack", "Базовая атака")
		case p.Dash:
			name = tr("Dash", "Рывок")
		}
		if name == "" {
			name = string(k)
		}
		top := y - 80 + int32(i)*28
		statStripe(x-354, top-4, 708, i)
		rewardLine(name, x-211, top, 252, 16, white)
		a := h.Skills[k]
		for j, value := range []any{a.Casts, a.Damage, a.Healing, a.Blocked, a.Kills} {
			rewardLine(statValue(value), x+fields[j], top, 78, 17, white)
		}
	}
	if pages > 1 {
		if button("stats.back", x-110, y+151, 56, 30, "<", false) && v.page > 0 {
			v.page--
		}
		if button("stats.more", x+54, y+151, 56, 30, ">", false) && v.page+1 < pages {
			v.page++
		}
		centerText(fmt.Sprintf("%d / %d", v.page+1, pages), x, y+155, 17, gold)
	}
}
