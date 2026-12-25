package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
)

func init() {
	type words struct {
		id       p.SkillID
		ru, info string
		up       [4][2]string
	}
	list := []words{
		{p.ShieldBash, "Удар щитом", "Таранит ближайшего врага перед Стражем и сбивает его атаку.", [4][2]string{{"-4 mana per ram.", "Таран щитом стоит на 4 маны меньше."}, {"+0.35 s stagger.", "Оглушение щитом длится на 0,35 с дольше."}, {"Shove staggered foes 1.6 m.", "Оттолкнуть оглушённых врагов на 1,6 м."}, {"Catch up to three foes with the shield.", "Кромка щита задевает до трёх врагов."}}},
		{p.IronStep, "Стальной шаг", "Резко продвинуться по свободной полосе, рассекая врагов. Не даёт неуязвимости.", [4][2]string{{"-1.5 s between rushes.", "Перезарядка шага на 1,5 с короче."}, {"+1.2 m rush distance.", "Дальность шага больше на 1,2 м."}, {"A hit grants haste for 1.3 s.", "Попадание даёт ускорение на 1,3 с."}, {"A second cut at the finish deals 19 damage.", "На выходе из шага второй взмах наносит 19 урона."}}},
		{p.Riposte, "Ответный выпад", "Принять один удар спереди, поглотить 70% урона и ответить выпадом.", [4][2]string{{"-1.5 s riposte cooldown.", "Перезарядка выпада на 1,5 с короче."}, {"+0.4 s parry window.", "Окно парирования дольше на 0,4 с."}, {"A successful parry restores 7 mana.", "Успешное парирование возвращает 7 маны."}, {"The counter reaches up to three foes.", "Ответный выпад задевает до трёх врагов."}}},
		{p.ChainGrasp, "Цепной гарпун", "Цепляет врага по направлению прицела и подтягивает его. Боссы получают урон без перемещения.", [4][2]string{{"-5 mana to cast the hook.", "Бросок гарпуна стоит на 5 маны меньше."}, {"+2 m hook reach.", "Дальность цепи больше на 2 м."}, {"Pin the pulled foe for 0.85 s.", "Удержать притянутую цель на 0,85 с."}, {"A forked chain hooks two foes.", "Раздвоенная цепь цепляет двух врагов."}}},
		{p.Earthsplitter, "Линия разлома", "Расколоть пол перед собой: каменные зубья по очереди бьют в точках выхода.", [4][2]string{{"+5 damage per stone tooth.", "Каждый каменный зуб наносит на 5 урона больше."}, {"One extra tooth extends the fault.", "Ещё один каменный зуб удлиняет разлом."}, {"Splinters slow struck foes for 1.4 s.", "Осколки замедляют задетых врагов на 1,4 с."}, {"A return wave strikes for 65% damage.", "Обратная волна наносит 65% урона."}}},
		{p.LastBastion, "Последний штандарт", "Поставить штандарт, который тратит заряды, защищая героев рядом. Последний заряд поражает врагов.", [4][2]string{{"-10 mana to plant the standard.", "Установка штандарта стоит на 10 маны меньше."}, {"+1.2 m protection radius.", "Дальность защиты больше на 1,2 м."}, {"One additional guard charge.", "Штандарт получает ещё один заряд защиты."}, {"The final burst heals nearby heroes for 18 HP.", "Последний заряд восстанавливает героям рядом 18 ОЗ."}}},
	}
	for i, k := range list {
		id := k.id
		a := config.Classes[p.Guardian].Abilities[id]
		translations[a.Name] = k.ru
		translations[a.Effect] = k.info
		up := map[string]string{}
		for j, rar := range config.UpgradeRarities {
			up[rar] = k.up[j][0]
			translations[k.up[j][0]] = k.up[j][1]
		}
		skillUpgrades[id] = up
		skillIcon[id] = i + 6
		expandedIcons[skillIconKey{p.Guardian, i + 6}] = func(x, y int32, c color.RGBA) { guardian46aIcon(id, x, y, c) }
		expandedVisuals[id] = guardian46aVisual
		expandedDescriptions[id] = func(a config.Ability) string {
			switch id {
			case p.ShieldBash:
				return fmt.Sprintf(altarText("%g damage; stagger %d foe(s) for %g s. Range %g m.", "Урон %g; оглушение до %d целей на %g с. Дальность %g м."), a.Damage, a.Count, a.Stun, a.Radius)
			case p.IronStep:
				return fmt.Sprintf(altarText("Rush up to %g m; deal %g along the path. No invulnerability.", "Шаг до %g м; %g урона по пути. Без неуязвимости."), a.Radius, a.Damage)
			case p.Riposte:
				return fmt.Sprintf(altarText("Brace %g s. Block 70%% of one frontal hit; strike up to %d foe(s) for %g.", "Стойка %g с. Поглотить 70%% урона одного удара спереди; ответить по %d целям на %g."), a.Duration, a.Count, a.Damage)
			case p.ChainGrasp:
				return fmt.Sprintf(altarText("Hook up to %d foe(s) within %g m. %g damage; drag up to 4.5 m.", "Зацепить до %d целей в пределах %g м. Урон %g, притяжение до 4,5 м."), a.Count, a.Radius, a.Damage)
			case p.Earthsplitter:
				return fmt.Sprintf(altarText("%d advancing teeth, %g damage each within %g m of impact.", "%d каменных зуба по очереди: %g урона в пределах %g м от каждого."), a.Count, a.Damage, a.Radius)
			default:
				return fmt.Sprintf(altarText("For %g s, absorb %g per hit within %g m (%d charges). Final burst: %g damage.", "На %g с: поглощает %g урона за удар в пределах %g м (%d заряда). Разрушение: %g урона."), a.Duration, a.TemporaryHP, a.Radius, a.Count, a.Damage)
			}
		}
	}
}

// All icons have unique silhouettes at both hotbar and reward-card size.
func guardian46aIcon(id p.SkillID, x, y int32, c color.RGBA) {
	ln := func(q ...int32) {
		for i := 2; i < len(q); i += 2 {
			rl.DrawLineEx(rl.Vector2{X: float32(x + q[i-2]), Y: float32(y + q[i-1])}, rl.Vector2{X: float32(x + q[i]), Y: float32(y + q[i+1])}, 2.4, c)
		}
	}
	switch id {
	case p.ShieldBash:
		ln(-7, -13, 4, -16, 13, -10, 11, 4, 0, 14, -7, 4, -7, -13)
		ln(-16, -9, -11, -7)
		ln(-18, -1, -11, 0)
		ln(-16, 7, -11, 5)
		ln(0, -6, 5, -2, 0, 4)
	case p.IronStep:
		ln(-15, 8, 2, 4, 13, -13, 8, -14, -4, 0, -12, 1)
		ln(-15, 13, 0, 10, 7, 4)
		ln(-16, -4, -7, -6)
	case p.Riposte:
		ln(-14, 12, 10, -11, 14, -15, 14, -9, -8, 15)
		ln(-13, 4, -3, 14)
		ln(-12, -13, -6, -10, -1, -5)
		ln(2, 1, 13, 12)
		ln(3, 10, 10, 3)
	case p.ChainGrasp:
		ln(-15, 12, -14, 5, -9, 3, -7, 5, -8, 11, -12, 14, -15, 12)
		ln(-7, 6, -6, -1, 0, -5, 3, -2, 0, 4, -7, 6)
		ln(1, -5, 13, -16, 13, -7, 7, -5)
	case p.Earthsplitter:
		ln(-16, 10, -9, 5, -10, -3, -5, 2, 0, -6, 2, -14, 6, -5, 12, -10, 11, -2, 16, -3)
		ln(-12, 15, -3, 8, 1, 8, 5, 2, 10, 2)
	case p.LastBastion:
		ln(-9, 15, -9, -15, -11, -12)
		ln(-9, -12, 2, -15, 13, -12, 8, -4, 13, 1, 2, -1, -8, 3)
		ln(-15, 14, -9, 10, -4, 15)
		ln(-4, -6, 1, -10, 5, -7)
	}
}
