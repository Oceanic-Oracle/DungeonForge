package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Page zero deliberately retains the original training controls and their
// positions. Six additional skills per class fit on a second equal page.
const trainingSkillRows = 6

func skillBookPage(skills []p.SkillID, page int) ([]p.SkillID, int, int) {
	source := make([]p.SkillID, 0, len(skills)+2)
	source = append(source, p.BasicAttack, p.Dash)
	source = append(source, skills...)
	n := (len(source) + trainingSkillRows - 1) / trainingSkillRows
	page = max(0, min(page, n-1))
	start := page * trainingSkillRows
	return source[start:min(start+trainingSkillRows, len(source))], page, n
}

func catalogTitle(h p.PlayerState, id p.SkillID) (string, int) {
	switch id {
	case p.BasicAttack:
		return Text("Attack") + " · " + bindPrimary(config.BindAttack), 5
	case p.Dash:
		return Text("Dash"), 3
	default:
		return Text(config.Classes[h.Class].Abilities[id].Name), skillIcon[id]
	}
}

func catalogUpgrade(class p.ClassID, id p.SkillID, rarity string) string {
	switch id {
	case p.BasicAttack:
		return basicDescription(class, rarity)
	case p.Dash:
		return dashDescription(class, rarity)
	default:
		return Text(skillUpgrades[id][rarity])
	}
}

func (m *Menu) trainingSkills(x, y int32, h p.PlayerState, act func(p.Action)) {
	if m.trainingSkillDetail != "" {
		m.trainingSkillInspector(x, y, h, act)
		return
	}
	pool := config.UpgradeableSkills[h.Class]
	rows, page, n := skillBookPage(pool, m.trainingSkillPage)
	if n > 1 {
		if uiKeyPressed(rl.KeyPageDown) {
			page++
		}
		if uiKeyPressed(rl.KeyPageUp) {
			page--
		}
		if over(x+12, y+140, 712, 286) {
			if wheel := rl.GetMouseWheelMove(); wheel < 0 {
				page++
			} else if wheel > 0 {
				page--
			}
		}
		// Keep both sections visible rather than making users discover a
		// scroll bar. There are exactly two in the current class catalogs.
		w := int32(190 / n)
		for i := 0; i < n; i++ {
			label := fmt.Sprintf("%d", i+1)
			if i == 0 {
				label = altarText("Original", "Основные")
			}
			if i == 1 {
				label = altarText("New skills", "Новые")
			}
			if button(fmt.Sprint("training.book.", i), x+16+int32(i)*w, y+139, w-3, 29, label, i == page) {
				page = i
			}
		}
		rows, page, _ = skillBookPage(pool, page)
	}
	m.trainingSkillPage = page
	rewardLine(altarText("Bind to slot", "Назначить в слот"), x+288, y+149, 148, 15, mist)
	for i, rar := range config.UpgradeRarities {
		rewardLine(Text(rar), x+416+int32(i)*86, y+151, 84, 15, rewardEdge(rar))
	}
	for i, id := range rows {
		top := y + 173 + int32(i)*42
		name, icon := catalogTitle(h, id)
		active := id != p.BasicAttack && id != p.Dash
		tint := classColor(h.Class)
		if active {
			tint = rewardEdge(config.Classes[h.Class].Abilities[id].Rarity)
		}
		left := x + 16
		hot := over(left, top, 188, 35)
		style := buttonStyle("book.inspect."+string(id), hot, false)
		rl.DrawRectangle(left, top, 188, 35, uiMix(rgb(0x1b2533), rgb(0x3b4146), style.hover))
		rl.DrawRectangle(left, top, 3, 35, tint)
		// Spell glyphs can span 36 px. The row spacing allows a 1px overhang.
		spellIcon(left+24, top+17, h.Class, icon, tint)
		rewardLine(name, left+117, top+9, 136, 17, white)
		if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			m.trainingSkillDetail = id
			return
		}
		if active {
			for j, k := range skillSlots {
				if button("bind."+string(id)+string(k), x+211+int32(j)*52, top, 46, 35, bindPrimary(skillBind(k)), h.Skills[k] == id) {
					act(p.Action{Command: "bind", Slot: k, Upgrade: p.Upgrade{Ability: id}})
				}
			}
		}
		for j, rar := range config.UpgradeRarities {
			u := p.Upgrade{Ability: id, Rarity: rar}
			label := "+"
			if h.Upgrades[u] {
				label = "-"
			}
			if button("upgrade."+string(id)+rar, x+376+int32(j)*86, top, 80, 35, label, h.Upgrades[u]) {
				act(p.Action{Command: "toggle", Upgrade: u})
			}
		}
	}
	rewardLine(altarText("Click a name for the skill and all four upgrades.", "Нажми на название: описание навыка и всех четырёх улучшений."), x+368, y+420, 695, 14, mist)
	for i, label := range []string{Text("No upgrades"), Text("All upgrades")} {
		if button(fmt.Sprint("training.max.", i), x+16+int32(i)*354, y+438, 346, 40, label, false) {
			act(p.Action{Command: []string{"base", "max"}[i]})
		}
	}
}

func (m *Menu) trainingSkillInspector(x, y int32, h p.PlayerState, act func(p.Action)) {
	id := m.trainingSkillDetail
	name, icon := catalogTitle(h, id)
	if name == "" || uiKeyPressed(rl.KeyBackspace) || button("training.book.back", x+16, y+143, 130, 33, altarText("Catalog", "В каталог"), false) {
		m.trainingSkillDetail = ""
		return
	}
	var details, desc string
	tint := classColor(h.Class)
	switch id {
	case p.BasicAttack:
		details = BindLabel(config.BindAttack)
		desc = altarText("Your basic weapon attack. Each upgrade changes how it behaves.", "Базовая атака оружием класса. Улучшения меняют её свойства.")
	case p.Dash:
		_, lines := dashTooltip(h)
		details = BindLabel(config.BindDash)
		desc = lines[0]
	default:
		a := config.SkillStats(id, config.Classes[h.Class].Abilities[id], h.Upgrades)
		details = skillDetails(a)
		desc = skillEffect(id, a)
		tint = rewardEdge(a.Rarity)
	}
	spellIcon(x+185, y+165, h.Class, icon, tint)
	rewardLine(name, x+450, y+144, 493, 23, bone)
	rewardLine(details, x+450, y+173, 496, 15, tint)
	fitDescription(desc, x+368, y+198, 685, 18, 57)
	for i, rar := range config.UpgradeRarities {
		u := p.Upgrade{Ability: id, Rarity: rar}
		row := y + 261 + int32(i)*40
		rl.DrawRectangle(x+17, row, 699, 38, rgb(0x192331))
		edge := rewardEdge(rar)
		rl.DrawRectangle(x+17, row, 3, 38, edge)
		rewardLine(Text(rar), x+85, row+10, 123, 17, edge)
		fitDescription(catalogUpgrade(h.Class, id, rar), x+401, row+4, 491, 16, 32)
		state := h.Upgrades[u]
		label := "+"
		if state {
			label = "-"
		}
		if button("detail.toggle."+string(id)+rar, x+662, row+2, 49, 33, label, state) {
			act(p.Action{Command: "toggle", Upgrade: u})
		}
	}
	if id == p.BasicAttack || id == p.Dash {
		rewardLine(altarText("This action keeps its dedicated key.", "У этого действия собственная клавиша."), x+368, y+445, 680, 16, mist)
		return
	}
	rewardLine(altarText("Equip this skill", "Назначить этот навык"), x+126, y+447, 211, 17, mist)
	for j, k := range skillSlots {
		if button("detail.bind."+string(id)+string(k), x+240+int32(j)*158, y+436, 148, 41, BindLabel(skillBind(k)), h.Skills[k] == id) {
			act(p.Action{Command: "bind", Slot: k, Upgrade: p.Upgrade{Ability: id}})
		}
	}
}
