package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (m *Menu) TrainingPanel(s p.Snapshot, hero p.PlayerState, send func(p.Action)) {
	id := "training"
	if m.trainingReset {
		id = "reset"
	}
	uiWindow(id, func() { m.trainingContents(s, hero, send) })
}

func (m *Menu) trainingContents(s p.Snapshot, hero p.PlayerState, send func(p.Action)) {
	t := s.Training
	x, y := int32(rl.GetScreenWidth()/2)-368, int32(rl.GetScreenHeight()/2)-246
	hub := hero.RoomID == "hub" && !s.Defeat && !s.Victory
	h := int32(178)
	if hub {
		h = 492
	} else {
		y += 140
	}
	if m.trainingReset {
		y = int32(rl.GetScreenHeight()/2) - 88
		choicePanel(x+36, y+10, 664, 156, gold)
		rewardLine(altarText("Reset build?", "Сбросить сборку?"), x+368, y+22, 620, 23, gold)
		fitDescription(altarText("Your level, skills, upgrades, passive, relics and shards will be lost. Your class stays the same.", "Вы потеряете уровень, навыки, улучшения, пассивку, реликвии и осколки. Класс сохранится."), x+368, y+54, 610, 18, 50)
		if choiceButton("reset.back", x+60, y+110, 300, 40, altarText("Esc   Back", "Esc   Назад"), false, true) {
			m.trainingReset = false
		}
		if choiceButton("reset.confirm", x+376, y+110, 300, 40, altarText("Enter   Reset", "Enter   Сбросить"), true, true) || uiKeyPressed(rl.KeyEnter) {
			send(p.Action{Kind: p.ActionTraining, Command: "reset"})
			m.trainingReset = false
			m.TrainingOpen = false
		}
		return
	}
	choicePanel(x, y, 736, h, uiBronze)
	title := Text("Training") + "   ·   " + BindLabel(config.BindTraining)
	if s.Defeat {
		title += Text("   /   Defeat")
	} else if s.Victory {
		title += Text("   /   Victory")
	}
	drawText(title, x+18, y+13, 22, gold)
	if hub && !hero.Dead {
		for i, v := range []struct{ cmd, label string }{
			{"conditions", altarText("Test effects", "Тест эффектов")},
			{"stun", altarText("Stun self", "Оглушить себя")},
			{"cleanse", altarText("Cleanse", "Очистить")},
		} {
			if button("training."+v.cmd, x+194+int32(i)*159, y+7, 152, 32, v.label, false) {
				send(p.Action{Kind: p.ActionTraining, Command: v.cmd})
				m.TrainingOpen = false
				return
			}
		}
	}
	if !s.Defeat && !s.Victory && button("training.close", x+676, y+7, 44, 32, "X", false) {
		m.TrainingOpen = false
	}
	act := func(a p.Action) { a.Kind = p.ActionTraining; send(a) }
	for i, v := range []struct{ name, cmd string }{{Text("Retry"), "repeat"}, {Text("To hub"), "center"}, {Text("Restore resources"), "restore"}, {Text("Reset build"), "reset"}} {
		widths := []int32{148, 126, 230, 190}
		if choiceButton("training."+v.cmd, x+[]int32{14, 168, 300, 536}[i], y+48, widths[i], 40, v.name, false, true) {
			if v.cmd == "reset" {
				m.trainingReset = true
				return
			}
			act(p.Action{Command: v.cmd})
			m.TrainingOpen = false
		}
	}
	state := Text("Immortality  /  off")
	if t.Immortal {
		state = Text("Immortality  /  on")
	}
	if button("training.immortal", x+14, y+96, 212, 36, state, t.Immortal) {
		act(p.Action{Command: "immortal"})
	}
	if !hub {
		if hero.RoomID == "spirits" && !hero.Dead && button("training.cleanse", x+246, y+96, 224, 36, altarText("Cleanse", "Очистить"), false) {
			act(p.Action{Command: "cleanse"})
			m.TrainingOpen = false
		}
		if hero.RoomID == "ghoul" && !hero.Dead && len(s.Players) == 1 {
			for _, room := range s.Rooms {
				if room.ID == hero.RoomID && room.State == "active" && button("training.infect", x+246, y+96, 288, 36, altarText("Infected ally · 8s", "Заражённый союзник · 8 с"), false) {
					act(p.Action{Command: "infect_ally"})
					m.TrainingOpen = false
				}
			}
		}
		if hero.RoomID == "yard" && button("training.wound", x+246, y+96, 224, 36, Text("Wound allies"), false) {
			act(p.Action{Command: "wound"})
		}
		drawText(altarText("Return to the hub to change your build or choose a boss.", "Вернитесь в центр для настройки сборки или выбора босса."), x+18, y+145, 16, mist)
		return
	}
	if m.trainingClass != hero.Class {
		m.ResetTrainingPassive()
		m.trainingClass = hero.Class
	}
	for i, label := range []string{Text("Hero and bosses"), Text("Skills"), Text("Relics"), altarText("Passives", "Пассивки")} {
		if button(fmt.Sprint("training.tab.", i), x+[]int32{234, 394, 502, 614}[i], y+96, []int32{154, 102, 106, 112}[i], 36, label, m.trainingPage == i) {
			m.trainingPage = i
		}
	}
	switch m.trainingPage {
	case 3:
		m.trainingPassives(x, y, hero, act)
	case 0:
		for i, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
			if button("training.class."+string(c), x+16+int32(i)*236, y+143, 228, 38, Text(config.Classes[c].Name), c == hero.Class) {
				act(p.Action{Command: "class", Class: c})
			}
		}
		drawText(Text("Morgrave   /   starting phase"), x+18, y+190, 18, gold)
		for i, label := range []string{Text("Full fight"), Text("Transformation"), Text("Phase II")} {
			if button(fmt.Sprint("training.boss.", i), x+16+int32(i)*236, y+214, 228, 36, label, t.Boss == i) {
				act(p.Action{Command: "boss", Choice: i})
			}
		}
		drawText(Text("Lich   /   start fight"), x+18, y+259, 18, gold)
		for i, label := range []string{Text("I · Full fight"), Text("Phase II"), Text("Phase III")} {
			if button(fmt.Sprint("training.lich.", i+1), x+16+int32(i)*236, y+283, 228, 36, label, t.LichPhase == i+1) {
				act(p.Action{Command: "lich", Choice: i + 1})
				m.TrainingOpen = false
				return
			}
		}
		r := hero.Resources
		for i, label := range []string{fmt.Sprintf("HP   %.0f", r.MaxHP), fmt.Sprintf(Text("Ordinary   %d"), r.MaxOrdinary), fmt.Sprintf(Text("Heavy   %d"), r.MaxHeavy)} {
			left := x + 16 + int32(i)*236
			centerText(label, left+112, y+347, 18, white)
			for j, label := range []string{"-", "+"} {
				if button(fmt.Sprint("training.resource.", i, j), left+int32(j)*185, y+338, 40, 36, label, false) {
					act(p.Action{Command: []string{"health", "ordinary", "heavy"}[i], Choice: 2*j - 1})
				}
			}
		}
		if button("training.ally", x+16, y+390, 255, 42, Text("Fallen ally"), false) {
			act(p.Action{Command: "fallen"})
		}
		drawText(Text("Test revival at a fountain"), x+290, y+401, 17, mist)
		drawText(Text("Changing class resets the build."), x+18, y+457, 16, mist)
	case 1:
		for i, label := range []string{Text("Common"), Text("Rare"), Text("Epic"), Text("Legendary")} {
			centerText(label, x+416+int32(i)*86, y+151, 15, mist)
		}
		for i, id := range append([]p.SkillID{p.BasicAttack, p.Dash}, config.UpgradeableSkills[hero.Class]...) {
			top := y + 173 + int32(i)*42
			name := Text(config.Classes[hero.Class].Abilities[id].Name)
			if i == 0 {
				name = Text("Attack") + " · " + bindPrimary(config.BindAttack)
			} else if i == 1 {
				name = Text("Dash")
			}
			rewardLine(name, x+108, top+8, 185, 18, white)
			if i >= 2 {
				for j, k := range []p.AbilitySlot{"Q", "E", "R"} {
					if button("bind."+string(id)+string(k), x+211+int32(j)*52, top, 46, 35, bindPrimary(skillBind(k)), hero.Skills[k] == id) {
						act(p.Action{Command: "bind", Slot: k, Upgrade: p.Upgrade{Ability: id}})
					}
				}
			}
			for j, rar := range config.UpgradeRarities {
				u := p.Upgrade{Ability: id, Rarity: rar}
				on := hero.Upgrades[u]
				label := "-"
				if on {
					label = "+"
				}
				if button("upgrade."+string(id)+rar, x+376+int32(j)*86, top, 80, 35, label, on) {
					act(p.Action{Command: "toggle", Upgrade: u})
				}
			}
		}
		for i, label := range []string{Text("No upgrades"), Text("All upgrades")} {
			if button(fmt.Sprint("training.max.", i), x+16+int32(i)*354, y+438, 346, 40, label, false) {
				act(p.Action{Command: []string{"base", "max"}[i]})
			}
		}
	case 2:
		drawText(Text("Choose a chest drop or equip it directly in a slot below."), x+18, y+161, 18, mist)
		for i := 0; i < int(p.RelicCount-1); i++ {
			for j := 0; j < 3; j++ {
				k := p.Relic(i + 1)
				rank := uint8(j + 1)
				relicIcon(k, x+29+int32(j)*236, y+199+int32(i)*29, .55)
				if button(fmt.Sprint("drop.", k, rank), x+43+int32(j)*236, y+186+int32(i)*29, 201, 27, relicName(k, rank), t.Drop == k && t.Rank == rank) {
					act(p.Action{Command: "drop", Relic: k, Choice: j + 1})
				}
			}
		}
		for i := 0; i < 3; i++ {
			label := fmt.Sprintf("%d   —", i+1)
			if r := hero.Relics; r != nil && r.Slots[i] != 0 {
				label = fmt.Sprintf("%d   %s", i+1, relicName(r.Slots[i], r.Best[r.Slots[i]]))
			}
			if button(fmt.Sprint("equip.", i), x+16+int32(i)*236, y+421, 228, 46, label, false) {
				act(p.Action{Command: "equip", Choice: i})
			}
		}
	}
}

func (m *Menu) ToggleTraining(escape bool) {
	if !escape || !m.trainingReset {
		m.TrainingOpen = !m.TrainingOpen
	}
	m.trainingReset = false
}
func (m *Menu) ResetTrainingPassive() { m.trainingReset = false; m.trainingPassive = p.Passive{} }

func (m *Menu) trainingPassives(x, y int32, hero p.PlayerState, act func(p.Action)) {
	var current p.Passive
	if hero.Awakening != nil {
		current = hero.Awakening.Current
	}
	centerText(altarText("Current", "Сейчас")+"   /   "+passiveTitle(current), x+368, y+153, 20, gold)
	ids := config.Passives[hero.Class]
	v := &m.trainingPassive
	if v.ID == "" {
		*v = current
		if v.ID == "" {
			*v = p.Passive{ID: ids[0], Level: 1}
		}
	}
	for i, id := range ids {
		if button("passive."+string(id), x+16+int32(i%2)*355, y+188+int32(i/2)*45, 348, 39, passiveName(id), id == v.ID) {
			v.ID = id
		}
	}
	for i, label := range []string{"I", "II", "III"} {
		if button(fmt.Sprint("level.", i), x+16+int32(i)*237, y+287, 230, 36, label, v.Level == i+1) {
			v.Level = i + 1
		}
	}
	fitDescription(passiveDescription(*v), x+368, y+329, 678, 18, 74)
	rewardLine(passiveWarning(*v, hero.Skills), x+368, y+404, 668, 17, gold)
	if button("passive.remove", x+16, y+431, 348, 42, altarText("Remove", "Снять"), false) {
		act(p.Action{Command: "unpassive"})
	}
	if button("passive.apply", x+371, y+431, 348, 42, altarText("Apply", "Применить"), true) {
		act(p.Action{Command: "passive", Passive: *v})
	}
}

func (r *Renderer) trainingHints(s p.Snapshot, hero p.PlayerState) {
	label := BindLabel(config.BindTraining) + "  ·  " + Text("Training")
	if s.Training.Immortal {
		label += Text("   /   Immortal")
	}
	drawText(label, int32(rl.GetScreenWidth())-34-textWidth(label, 17), max(88, lichHintY(s, 64)+24), 17, gold)
	for _, edge := range r.dungeon.Transitions {
		for _, side := range []struct {
			id   p.RoomID
			door string
		}{{edge.To, edge.Exit}, {edge.From, edge.Entry}} {
			g := r.dungeon.Doors[side.door]
			if g == nil || hero.Position.Distance(g.Position) > 13 {
				continue
			}
			room := r.dungeon.Room(side.id)
			if room.ID == "hub" || (room.Name == "Враги" || room.Name == "Особые") && edge.From != "hub" {
				continue
			}
			if hero.RoomID == room.ID || room.Combat() && hero.RoomID != "hub" && hero.Position.Distance(g.Position) > 8 {
				continue
			}
			if current := r.dungeon.Room(hero.RoomID); current != nil && current.Combat() {
				continue
			}
			pos := rl.GetWorldToScreen(worldPosition(g.Position, 2.4), r.camera)
			name := roomName(room.Name)
			if room.ID == "spring1" && edge.From == "hub" {
				name = altarText("Fountains, altar & Lich", "Фонтаны, алтарь и Лич")
			}
			if room.ID == "spring2" && edge.From == "spring1" {
				name = altarText("Fountain & altar", "Фонтан и алтарь")
			}
			if room.ID == "king" || room.ID == "lich" {
				name += "  ·  T"
			}
			width := textWidth(name, 16) + 20
			x := max(width/2+4, min(int32(rl.GetScreenWidth())-width/2-4, int32(pos.X)))
			y := max(int32(117), min(int32(abilityPanel().Y)-86, int32(pos.Y)))
			panel(x-width/2, y, width, 26, uiBronze)
			centerText(name, x, y+5, 16, gold)
		}
	}
}

// Group the legend by gallery, independently of graph order.
var trainingRooms = [...]p.RoomID{
	"hub", "spring1", "spring2", "yard",
	"warrior", "archer", "cleric", "rat", "skull", "ghoul", "spirits", "spears",
	"horde", "chest", "curse", "trail", "thunder", "command", "heal",
	"king", "altar", "lich",
}

func (r *Renderer) trainingMap(hero p.PlayerState) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	choicePanel(8, 8, w-16, h-16, uiBronze)
	m := r.trainingProjection(float32(w), float32(h))
	for _, c := range r.dungeon.Corridors {
		m.drawRect(c, uiBronze, uiBronze, 1)
	}
	drawText(Text("Training")+"   /   "+BindLabel(config.BindMap), 26, 23, 22, gold)
	for _, room := range r.dungeon.Rooms {
		edge := mist
		if room.ID == hero.RoomID {
			edge = gold
		}
		m.drawRect(room.Bounds, rgb(0x203345), edge, 2)
	}

	for i, id := range trainingRooms {
		room := r.dungeon.Room(id)
		if room == nil {
			continue
		}
		n := i + 1
		pos := m.point(room.Bounds.Center())
		tint := mist
		if room.ID == hero.RoomID {
			tint = gold
		} else {
			centerText(fmt.Sprint(n), int32(pos.X), int32(pos.Y)-8, 16, white)
		}
		top := 34 + int32(i)*(h-66)/int32(len(trainingRooms))
		if i == 1 || i == 4 || i == 12 || i == 19 {
			rl.DrawRectangle(w-278, top-5, 246, 1, uiBronze)
		}
		drawText(fmt.Sprintf("%2d   %s", n, roomName(room.Name)), w-278, top, 17, tint)
	}
	rl.DrawCircleV(m.point(hero.Position), 8, ink)
	rl.DrawCircleV(m.point(hero.Position), 5, gold)
	drawText(altarText("M / Esc   Close", "M / Esc   Закрыть"), 26, 51, 17, mist)
}
