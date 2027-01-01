package render

import (
	"fmt"
	"sort"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Only recorded keys appear; do not walk the complete class/rarity catalogue
// to draw silhouettes, locked names, completion denominators or unseen skills.
func journalRows(j config.UpgradeJournal, class p.ClassID, rarity string) []config.UpgradeJournalEntry {
	var rows []config.UpgradeJournalEntry
	for _, e := range j {
		if (class != "" && e.Key.Class != class) || (rarity != "" && e.Key.Rarity != rarity) {
			continue
		}
		rows = append(rows, e)
	}
	sort.Slice(rows, func(i, k int) bool {
		a, b := rows[i].Key, rows[k].Key
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		if a.Rarity != b.Rarity {
			return a.Rarity == "Legendary"
		}
		return a.Ability < b.Ability
	})
	return rows
}

func skillJournalRows(j config.SkillJournal, class p.ClassID, rarity string) []config.SkillJournalEntry {
	var rows []config.SkillJournalEntry
	for _, e := range j {
		if (class != "" && e.Key.Class != class) || (rarity != "" && e.ObservedRarity != rarity) {
			continue
		}
		rows = append(rows, e)
	}
	sort.Slice(rows, func(i, k int) bool {
		a, b := rows[i], rows[k]
		if a.Key.Class != b.Key.Class {
			return a.Key.Class < b.Key.Class
		}
		if a.ObservedRarity != b.ObservedRarity {
			return a.ObservedRarity == "Legendary"
		}
		return a.Key.Skill < b.Key.Skill
	})
	return rows
}

func journalRowInfo(e config.UpgradeJournalEntry) (string, string) {
	u := p.Upgrade{Ability: e.Key.Ability, Rarity: e.Key.Rarity}
	title, desc, _, _ := rewardInfo(p.PlayerState{Class: e.Key.Class}, p.Reward{Upgrade: u}, false)
	if u.Ability != p.BasicAttack && u.Ability != p.Dash {
		title = altarText("Upgrade: ", "Улучшение: ") + title
	}
	// Use the existing reward descriptions, not invented statistics or a
	// claim that this modifier's condition ever actually triggered.
	return title, desc
}

func skillJournalRowInfo(e config.SkillJournalEntry) (string, string) {
	// Current BASE description, never an imagined upgraded variant. The row
	// uses ObservedRarity separately, since current skill rarity can change.
	title, desc, _, _ := rewardInfo(p.PlayerState{Class: e.Key.Class}, p.Reward{Skill: e.Key.Skill}, false)
	return title, desc
}

type journalDisplayRow struct {
	class                              p.ClassID
	title, description, rarity, source string
}

// The display layout is shared, but the list has exactly one source at a
// time. A legendary skill and its legendary modifier never combine counts.
func (m *Menu) journalDisplay() []journalDisplayRow {
	var rows []journalDisplayRow
	if m.journalSkills {
		for _, e := range skillJournalRows(m.SkillJournal, m.statsClass, "") {
			title, desc := skillJournalRowInfo(e)
			rows = append(rows, journalDisplayRow{e.Key.Class, title, desc, e.ObservedRarity, altarText("Base skill", "Навык")})
		}
		return rows
	}
	for _, e := range journalRows(m.UpgradeJournal, m.statsClass, "") {
		title, desc := journalRowInfo(e)
		source := altarText("Fountain", "Фонтан")
		if e.Source == "deal" {
			source = altarText("Deal", "Сделка")
		}
		rows = append(rows, journalDisplayRow{e.Key.Class, title, desc, e.Key.Rarity, source})
	}
	return rows
}

func (m *Menu) drawUpgradeJournal(x, y int32) {
	tr := altarText
	const pageSize = 3
	if button("journal.modifiers", x-356, y-143, 354, 30, tr("Modifiers", "Модификаторы"), !m.journalSkills) {
		m.journalSkills = false
		m.journalPage = 0
	}
	if button("journal.skills", x+2, y-143, 354, 30, tr("Base skills", "Базовые навыки"), m.journalSkills) {
		m.journalSkills = true
		m.journalPage = 0
	}
	all := m.journalDisplay()
	var rows []journalDisplayRow
	for _, r := range all {
		if m.journalRarity == "" || m.journalRarity == r.rarity {
			rows = append(rows, r)
		}
	}
	for i, rarity := range []string{"", "Epic", "Legendary"} {
		label := tr("All", "Все")
		if rarity == "Epic" {
			label = tr("Epic", "Эпические")
		} else if rarity == "Legendary" {
			label = tr("Legendary", "Легендарные")
		}
		count := 0
		for _, r := range all {
			if rarity == "" || r.rarity == rarity {
				count++
			}
		}
		label = fmt.Sprintf("%s · %d", label, count)
		if button("journal.rarity."+rarity, x-356+int32(i)*238, y-109, 234, 30, label, m.journalRarity == rarity) {
			m.journalRarity = rarity
			m.journalPage = 0
			// Update the filtered view in the click frame as well.
			rows = rows[:0]
			for _, r := range all {
				if rarity == "" || r.rarity == rarity {
					rows = append(rows, r)
				}
			}
		}
	}
	pages := max(1, (len(rows)+pageSize-1)/pageSize)
	m.journalPage = max(0, min(m.journalPage, pages-1))
	start := m.journalPage * pageSize
	for i, e := range rows[start:min(len(rows), start+pageSize)] {
		top := y - 70 + int32(i)*58
		left := x - 356
		edge := rewardEdge(e.rarity)
		rl.DrawRectangle(left, top, 712, 56, rgb(0x1d2b3b))
		rl.DrawRectangle(left, top, 3, 56, edge)
		name := Text(config.Classes[e.class].Name) + "  ·  " + e.title
		rewardLine(name, left+230, top+4, 444, 18, bone)
		rewardLine(Text(e.rarity)+" · "+e.source, left+582, top+4, 240, 16, edge)
		fitDescription(e.description, x, top+23, 684, 15, 32)
	}
	if len(rows) == 0 {
		message, hint := tr("No recorded upgrades in this filter", "В этом разделе пока нет полученных улучшений"), tr("Choose an Epic or Legendary modifier in the maze to start the journal.", "Возьмите эпическое или легендарное улучшение в лабиринте.")
		if m.journalSkills {
			message, hint = tr("No recorded base skills in this filter", "В этом разделе пока нет полученных навыков"), tr("Choose an Epic or Legendary base skill in the maze.", "Возьмите эпический или легендарный навык в лабиринте.")
		}
		centerText(message, x, y-10, 19, mist)
		caption(hint, x, y+24, 690, 16, bone)
	}
	if pages > 1 {
		if button("journal.prev", x-114, y+108, 60, 29, "<", false) && m.journalPage > 0 {
			m.journalPage--
		}
		if button("journal.next", x+54, y+108, 60, 29, ">", false) && m.journalPage+1 < pages {
			m.journalPage++
		}
		centerText(fmt.Sprintf("%d / %d", m.journalPage+1, pages), x, y+114, 17, gold)
	}
	readProblem, saveProblem := m.JournalReadProblem, m.JournalSaveProblem
	if m.journalSkills {
		readProblem, saveProblem = m.SkillJournalReadProblem, m.SkillJournalSaveProblem
	}
	if saveProblem {
		caption(tr("Save failed; retrying.", "Ошибка записи; повторяем."), x-243, y+114, 218, 14, rgb(0xffcb91))
	} else if readProblem {
		caption(tr("Some entries unreadable.", "Часть записей недоступна."), x-243, y+114, 218, 14, rgb(0xffcb91))
	}
	caption(tr("Obtained since this version, including unfinished maze runs. Training excluded.", "Получено с этой версии, включая незавершённые забеги. Без полигона."), x, y+142, 700, 15, mist)
	note := tr("Obtained does not mean the effect was tested.", "Получено не означает, что эффект был испытан.")
	if m.journalSkills {
		note = tr("Not proof of use · client rarity at recording; current description.", "Не значит испытано · редкость клиента при записи, описание текущее.")
	}
	caption(note, x, y+162, 700, 15, mist)
}
