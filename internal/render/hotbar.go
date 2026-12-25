package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"strings"
)

type hotbarItem struct {
	key, label, cost, blocked string
	icon                      int
	cooldown                  float32
	lines                     []string
}

func passiveWarning(v p.Passive, skills map[p.AbilitySlot]p.SkillID) string {
	var need p.SkillID
	switch v.ID {
	case config.Roll:
		need = p.PowerShot
	case config.Hope, config.Blessing:
		need = p.Heal
	default:
		return ""
	}
	for _, slot := range skillSlots {
		if skills[slot] == need {
			return ""
		}
	}
	if need == p.Heal {
		return altarText("Inactive without Heal", "Не действует без Исцеления")
	}
	return altarText("Inactive without Power Shot", "Не действует без Мощного выстрела")
}
func hotbarItems(h p.PlayerState, now float32) [5]hotbarItem {
	var items [5]hotbarItem
	for i := range items {
		t := &items[i]
		var mana float32
		switch i {
		case 0:
			t.key, t.label, t.icon, t.cooldown = BindLabel(config.BindDash), Text("Dash"), 3, h.DashCooldown
			t.cost, t.lines = dashTooltip(h)
			mana, _ = config.DashStats(h.Class, h.Upgrades)
			cleanse := h.Upgrades.Dash("Legendary") && (h.Class == p.Guardian || h.Class == p.Cleric)
			if !cleanse && (h.SlowUntil > now || h.RootedUntil > now) {
				t.blocked = altarText("Impaired", "Скован")
			}
		case 1:
			t.key, t.label, t.icon, t.cooldown = BindLabel(config.BindAttack), Text("Attack"), 5, h.AttackCooldown
			t.cost, t.lines = basicTooltip(h)
		default:
			slot := skillSlots[i-2]
			t.key = BindLabel(skillBind(slot))
			a := view.Assigned(h, slot)
			if a.Name == "" {
				t.icon = -1
				t.label = Text("Empty")
				t.lines = []string{Text("Find a skill at a fountain.")}
				continue
			}
			id := h.Skills[slot]
			t.icon, t.label, t.lines, t.cooldown = skillIcon[id], Text(a.Name), skillTooltip(h, id, a), h.Cooldowns[slot]
			mana, t.cost = a.Mana, skillCost(a)
			if a.Ordinary > 0 || a.Heavy > 0 {
				cells, maximum := h.Resources.Ordinary, h.Resources.MaxOrdinary
				if a.Heavy > 0 {
					cells, maximum = h.Resources.Heavy, h.Resources.MaxHeavy
				}
				t.cost = fmt.Sprintf(Text("Cells %d/%d"), cells, maximum)
				if cells < a.Ordinary+a.Heavy {
					t.blocked = altarText("No cells", "Нет ячеек")
				}
			}
		}
		if h.Resources.Mana < mana {
			t.blocked = altarText("Low mana", "Нет маны")
		}
		switch {
		case h.StunnedUntil > now:
			t.blocked = altarText("Stunned", "Оглушение")
		case h.Conditions.Until(p.Fear) > now:
			t.blocked = altarText("Fear", "Страх")
		case i >= 2 && h.Conditions.Until(p.Silence) > now:
			t.blocked = altarText("Silenced", "Немота")
		}
	}
	return items
}

func (f *hudMotion) drawPassiveSlot(h p.PlayerState, x, y int32, hot bool) []string {
	var v p.Passive
	if h.Awakening != nil {
		v = h.Awakening.Current
	}
	center := rl.NewVector2(float32(x), float32(y+38))
	edge := uiMix(uiBronze, gold, buttonStyle("bar.passive", hot, false).hover)
	u := hudProgress(f.rankStart, rankTime, motion.now)
	if u < 1 {
		edge = uiMix(edge, gold, 1-u)
		rl.DrawPolyLinesEx(center, 4, 38+8*u, 0, 2, rl.Fade(gold, 1-u))
	}
	rl.DrawPoly(center, 4, 38, 0, edge)
	rl.DrawPoly(center, 4, 35, 0, ink)
	rl.DrawPolyLines(center, 4, 31, 0, edge)
	if v.ID == "" {
		return []string{altarText("Choose a passive at an awakening altar.", "Выберите пассивный навык у алтаря пробуждения.")}
	}
	tint := classColor(h.Class)
	warning := passiveWarning(v, h.Skills)
	if warning != "" {
		tint = mist
	}
	// One emblem for each passive in the class pool.
	for i, id := range config.Passives[h.Class] {
		if id == v.ID {
			spellIcon(x, y+36, h.Class, i, tint)
			break
		}
	}
	panel(x-16, y+62, 32, 20, edge)
	centerText(relicRank(uint8(v.Level)), x, y+63, 16, gold)
	if a := h.Awakening; a.ChargeLimit > 0 {
		charge := mist
		if a.Charges > 0 {
			charge = gold
		}
		panel(x-46, y+1, 33, 19, edge)
		centerText(fmt.Sprintf("%d/%d", a.Charges, a.ChargeLimit), x-30, y+2, 15, charge)
	}
	lines := []string{passiveTitle(v), passiveDescription(v)}
	if warning != "" {
		lines = append(lines, warning)
		centerText("!", x+32, y+4, 20, rl.Orange)
	}
	return lines
}

func (r *Renderer) drawAbilities(h p.PlayerState, now float32) {
	hover := -1
	if !r.HideInteraction && !motion.unfocused {
		for i, b := range screenHotbar().slots {
			if rl.CheckCollisionPointRec(rl.GetMousePosition(), b) {
				hover = i
				break
			}
		}
	}
	r.hud.drawHotbar(h, now, hover)
}
func (f *hudMotion) drawHotbar(h p.PlayerState, now float32, hover int) {
	l := screenHotbar()
	top := int32(l.bounds.Y)
	cx := int32(rl.GetScreenWidth() / 2)
	choicePanel(int32(l.bounds.X), top, int32(l.bounds.Width), int32(l.bounds.Height), uiBronze)
	items := hotbarItems(h, now)
	var lines []string
	var id string
	for i, b := range l.slots {
		x, y, w := int32(b.X), int32(b.Y), int32(b.Width)
		mid := x + w/2
		hot := i == hover
		if i == 2 || i == 5 {
			rl.DrawRectangle(x-11, y+4, 1, 74, uiBronze)
		}
		if i == 5 {
			tooltip := f.drawPassiveSlot(h, mid, y, hot)
			if hot {
				lines = tooltip
				id = fmt.Sprintf("hotbar.%d.%s.%v", h.ID, h.Class, f.passive)
			}
			continue
		}
		t := items[i]
		var skill p.SkillID
		if i >= 2 {
			skill = h.Skills[skillSlots[i-2]]
		}
		tint, edge := classColor(h.Class), uiBronze
		if i == 0 {
			tint = mist
			if t.cooldown <= 0 && t.blocked == "" {
				edge = rgb(0x71dacc)
			}
		}
		if hot {
			lines = t.lines
			id = fmt.Sprintf("hotbar.%d.%s.%d.%s", h.ID, h.Class, i, skill)
		}
		style := buttonStyle(fmt.Sprint("bar.", i), hot, false)
		edge = uiMix(edge, gold, style.hover)
		panel(x, y, w, int32(b.Height), edge)
		style.gleam(x, y, w, int32(b.Height))
		if t.icon >= 0 {
			spellIcon(mid, y+32, h.Class, t.icon, tint)
		}
		drawReady(mid, y, f.slots[i].update(skill, t, &motion))
		if t.cooldown > 0 || t.blocked != "" {
			rl.DrawRectangle(x+1, y+1, w-2, 49, rl.Fade(ink, .78))
			if t.cooldown > 0 {
				centerText(fmt.Sprintf("%.1f", max(.1, t.cooldown)), mid, y+21, 22, gold)
			}
		}
		if i == 0 || textWidth(t.key, 14) > w-10 {
			key := t.key
			if textWidth(key, 10) > w-6 {
				key = strings.SplitN(key, " / ", 2)[0]
			}
			rewardLine(key, mid, y+1, w-6, 13, gold)
		} else {
			drawText(t.key, x+5, y+3, 14, gold)
		}
		costY := y + 65
		if textWidth(t.label, 12) > w-5 {
			// Use the full slot for multiword names. Maintaining a tiny
			// one-line label still lets some localized names cross the border.
			lines, n := fittedLines(t.label, w-5, 12, 29)
			for j, line := range lines {
				rewardLine(line, mid, y+46+int32(j)*(n+1), w-5, n, white)
			}
			if len(lines) > 1 {
				costY = y + 70
			}
		} else {
			rewardLine(t.label, mid, y+49, w-5, 15, white)
		}
		if t.blocked != "" {
			rewardLine(t.blocked, mid, costY, w-4, 14, rgb(0xff9880))
		} else {
			rewardLine(t.cost, mid, costY, w-4, 14, mist)
		}
	}
	if alpha := motion.hotbarHintAlpha(id); alpha > 0 && len(lines) > 0 {
		hudFade(alpha, func() {
			width := min(810, int32(rl.GetScreenWidth())-36)
			height := int32(16)
			for _, line := range lines {
				height += hintHeight(line, width)
			}
			y := top - height - 54
			choicePanel(cx-width/2, y, width, height, gold)
			for _, line := range lines {
				step := hintHeight(line, width)
				fitDescription(line, cx, y+8, width-32, 16, step)
				y += step
			}
		})
	}
}

func hintHeight(s string, w int32) int32 {
	return 1 + int32(len(wrapSkillText(s, w-32, 16)))*19
}
