package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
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
			t.key, t.label, t.icon, t.cooldown = altarText("Space / Shift", "Пробел / Shift"), Text("Dash"), 3, h.DashCooldown
			t.cost, t.lines = dashTooltip(h)
			mana, _ = config.DashStats(h.Class, h.Upgrades)
			cleanse := h.Upgrades.Dash("Legendary") && (h.Class == p.Guardian || h.Class == p.Cleric)
			if !cleanse && (h.SlowUntil > now || h.RootedUntil > now) {
				t.blocked = altarText("Impaired", "Скован")
			}
		case 1:
			t.key, t.label, t.icon, t.cooldown = Text("LMB"), Text("Attack"), 5, h.AttackCooldown
			t.cost, t.lines = basicTooltip(h)
		default:
			slot := skillSlots[i-2]
			t.key = string(slot)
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
		if h.StunnedUntil > now {
			t.blocked = altarText("Stunned", "Оглушение")
		}
	}
	return items
}

func drawPassiveSlot(h p.PlayerState, x, y int32, hot bool) []string {
	var v p.Passive
	if h.Awakening != nil {
		v = h.Awakening.Current
	}
	center := rl.NewVector2(float32(x), float32(y+38))
	edge := uiBronze
	if hot {
		edge = gold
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
	lines := []string{passiveTitle(v), passiveDescription(v)}
	if warning != "" {
		lines = append(lines, warning)
		centerText("!", x+32, y+4, 20, rl.Orange)
	}
	return lines
}

func (r *Renderer) drawAbilities(h p.PlayerState, now float32) {
	hover := -1
	if !r.HideInteraction {
		for i, b := range screenHotbar().slots {
			if rl.CheckCollisionPointRec(rl.GetMousePosition(), b) {
				hover = i
				break
			}
		}
	}
	drawHotbar(h, now, hover)
}
func drawHotbar(h p.PlayerState, now float32, hover int) {
	l := screenHotbar()
	top := int32(l.bounds.Y)
	cx := int32(rl.GetScreenWidth() / 2)
	choicePanel(int32(l.bounds.X), top, int32(l.bounds.Width), int32(l.bounds.Height), uiBronze)
	items := hotbarItems(h, now)
	var lines []string
	for i, b := range l.slots {
		x, y, w := int32(b.X), int32(b.Y), int32(b.Width)
		mid := x + w/2
		hot := i == hover
		if i == 2 || i == 5 {
			rl.DrawRectangle(x-11, y+4, 1, 74, uiBronze)
		}
		if i == 5 {
			tooltip := drawPassiveSlot(h, mid, y, hot)
			if hot {
				lines = tooltip
			}
			continue
		}
		t := items[i]
		tint, edge := classColor(h.Class), uiBronze
		if i == 0 {
			tint = mist
			if t.cooldown <= 0 && t.blocked == "" {
				edge = rgb(0x71dacc)
			}
		}
		if hot {
			edge = gold
			lines = t.lines
		}
		panel(x, y, w, int32(b.Height), edge)
		if t.icon >= 0 {
			spellIcon(mid, y+32, h.Class, t.icon, tint)
		}
		if t.cooldown > 0 || t.blocked != "" {
			rl.DrawRectangle(x+1, y+1, w-2, 49, rl.Fade(ink, .78))
			if t.cooldown > 0 {
				centerText(fmt.Sprintf("%.1f", max(.1, t.cooldown)), mid, y+21, 22, gold)
			}
		}
		if i == 0 {
			rewardLine(t.key, mid, y+1, w-6, 13, gold)
		} else {
			drawText(t.key, x+5, y+3, 14, gold)
		}
		rewardLine(t.label, mid, y+49, w-5, 15, white)
		if t.blocked != "" {
			rewardLine(t.blocked, mid, y+65, w-4, 14, rgb(0xff9880))
		} else {
			rewardLine(t.cost, mid, y+65, w-4, 14, mist)
		}
	}
	if len(lines) > 0 {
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
	}
}

func hintHeight(s string, w int32) int32 {
	if textWidth(s, 16) > w-32 {
		return 38
	}
	return 20
}
