package render

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"strings"
)

type passiveCopy struct{ name, ru, desc, detail string }

var passiveLabels = map[p.PassiveID]passiveCopy{
	c.Counter:  {"Counterstrike", "Ответный удар", "After losing HP, your next basic swing that hits within 4 s deals +%s damage to all direct targets.", "После потери HP следующий попавший за 4 с взмах обычной атаки наносит на %s больше урона всем прямым целям."},
	c.Resolve:  {"Unbreakable", "Несокрушимость", "At 40%% HP or less before a hit, take %s less health damage.", "При 40%% HP или меньше до удара урон по здоровью ниже на %s."},
	c.Crowd:    {"In the Fray", "В гуще боя", "Hit at least two enemies with one basic swing to restore %s mana once.", "Попадание по двум и более врагам одним взмахом обычной атаки возвращает %s маны один раз."},
	c.Rush:     {"Onslaught", "Натиск", "For 2 s after a successful dash, direct basic attack hits deal +%s damage.", "В течение 2 с после успешного рывка прямой урон обычной атаки выше на %s."},
	c.Prey:     {"Easy Prey", "Лёгкая добыча", "Direct basic attack hits deal +%s damage to slowed or rooted targets. Applies once.", "Прямой урон обычной атаки по замедленной или обездвиженной цели выше на %s. Бонус действует один раз."},
	c.FarAim:   {"Long Shot", "Дальний прицел", "Direct basic attack hits deal +%s damage at a distance of 6 m or more on impact.", "Прямой урон обычной атаки выше на %s при расстоянии до цели от 6 м в момент попадания."},
	c.Roll:     {"Tumble", "Перекат", "Requires Power Shot. A successful dash cuts its remaining cooldown by %s s.", "Нужен Мощный выстрел. Успешный рывок сокращает его оставшуюся перезарядку на %s с."},
	c.Rhythm:   {"Hunting Rhythm", "Ритм охоты", "Every third basic arrow hit restores %s mana. Misses keep the count.", "Каждая третья попавшая стрела обычной атаки возвращает %s маны. Промах сохраняет счёт."},
	c.Blessing: {"Blessing", "Благословение", "Requires Heal. Restore at least 1 HP to a target to deal +%s damage on your next direct basic attack hit within 6 s.", "Нужно Исцеление. Восстановив цели хотя бы 1 HP, нанесите на %s больше урона следующим прямым попаданием обычной атакой за 6 с."},
	c.Hope:     {"Last Hope", "Последняя надежда", "Requires Heal. Each target at 35%% HP or less receives %s more healing from it.", "Нужно Исцеление. Каждой цели с 35%% HP или меньше оно восстанавливает на %s больше здоровья."},
	c.Flame:    {"Purifying Flame", "Очищающее пламя", "Direct basic attack hits deal +%s damage to targets set on fire by any hero.", "Прямой урон обычной атаки выше на %s по цели, подожжённой любым героем."},
	c.Focus:    {"Focus", "Сосредоточение", "In combat with no ordinary cells, natural mana regeneration increases by %s. Heavy cells do not count.", "Если обычных ячеек нет, восстановление маны в бою выше на %s. Тяжёлые ячейки не учитываются."},
}

func passiveName(id p.PassiveID) string { l := passiveLabels[id]; return altarText(l.name, l.ru) }
func passiveDescription(v p.Passive) string {
	l := passiveLabels[v.ID]
	value := c.PassiveValues[v.ID][v.Level-1]
	amount := fmt.Sprintf("%.0f%%", value*100)
	if v.ID == c.Crowd || v.ID == c.Rhythm || v.ID == c.Roll {
		amount = fmt.Sprint(value)
		if russian {
			amount = strings.ReplaceAll(amount, ".", ",")
		}
	}
	return fmt.Sprintf(altarText(l.desc, l.detail), amount)
}
