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
		name, ru string
		up       [4][2]string
	}
	for i, s := range []words{
		{p.SunNeedle, "Солнечная игла", "Узкий луч прошивает первых двух врагов на одной линии.", [4][2]string{{"+6 needle damage.", "Игла наносит на 6 урона больше."}, {"+2 m needle reach.", "Луч проходит ещё 2 м."}, {"Pierce one additional foe.", "Пробивает ещё одного врага."}, {"Recover 3 HP per foe actually wounded.", "Восстановить 3 ОЗ за каждого раненого лучом врага."}}},
		{p.CenserSweep, "Взмах кадила", "Кадило отталкивает ближних врагов и перехватывает стрелы, магические снаряды скелетов и сети.", [4][2]string{{"-4 mana per sweep.", "Взмах стоит на 4 маны меньше."}, {"+0.8 m interception and shove reach.", "Дальность перехвата и толчка больше на 0,8 м."}, {"Catch one additional projectile.", "Кадило перехватывает ещё один снаряд."}, {"Each catch scorches a nearby foe for 13.", "Каждый перехват обжигает ближайшего врага на 13 урона."}}},
		{p.PilgrimOil, "Масло паломника", "Разлить масло у курсора. Враги вязнут, а союзники ускоряются.", [4][2]string{{"-2 s oil cooldown.", "Масло перезаряжается на 2 с быстрее."}, {"+0.6 m oil spread.", "Радиус лужи больше на 0,6 м."}, {"Oil effects linger 0.8 s longer on leaving.", "После выхода эффекты сохраняются ещё на 0,8 с."}, {"First contact frees each ally from slow and root.", "При первом контакте с каждого союзника снимаются замедление и обездвиживание."}}},
		{p.JudgmentBell, "Колокол суда", "Призрачный колокол падает у курсора с задержкой, ранит и ненадолго оглушает.", [4][2]string{{"-5 mana to toll the bell.", "Удар колокола стоит на 5 маны меньше."}, {"+0.7 m impact radius.", "Радиус удара больше на 0,7 м."}, {"First toll deals +20 to rooted or stunned foes.", "Первый удар наносит +20 обездвиженным или оглушённым."}, {"A second toll deals half damage without stunning.", "Второй удар наносит половину урона без оглушения."}}},
		{p.VotiveThread, "Обетная нить", "Ставите свечу. Нить между ней и клириком трижды бьёт врагов и лечит союзников. Теряет силу за стеной.", [4][2]string{{"+3 damage on each thread beat.", "Каждый удар нити наносит на 3 урона больше."}, {"Extend casting and break range by 2 m.", "Дальность установки и обрыва нити больше на 2 м."}, {"The thread plays one extra beat.", "Нить пульсирует ещё раз."}, {"Last beat heals twice as much and cleanses.", "Последний импульс лечит вдвое сильнее и снимает ослабление и контроль."}}},
		{p.SeraphDescent, "Сошествие серафима", "Крылья по очереди бьют слева и справа. Затем в центре опускается копьё: врагам урон, живым союзникам лечение.", [4][2]string{{"+7 damage from each wing.", "Каждое крыло наносит на 7 урона больше."}, {"+1.2 m wingspan per side.", "Размах каждого крыла больше на 1,2 м."}, {"Lance impact restores 13 more HP.", "Удар копья восстанавливает ещё 13 ОЗ."}, {"Wing-marked foes within 5 m outside the center take 65% lance damage.", "Враги, задетые крылом, получают 65% урона копья даже вне центра (до 5 м)."}}},
	} {
		id := s.id
		a := config.Classes[p.Cleric].Abilities[id]
		translations[a.Name] = s.name
		translations[a.Effect] = s.ru
		up := map[string]string{}
		for j, r := range config.UpgradeRarities {
			up[r] = s.up[j][0]
			translations[s.up[j][0]] = s.up[j][1]
		}
		skillUpgrades[id] = up
		skillIcon[id] = i + 6
		expandedIcons[skillIconKey{p.Cleric, i + 6}] = func(x, y int32, c color.RGBA) { c46Icon(id, x, y, c) }
		expandedVisuals[id] = c46Visual
		expandedDescriptions[id] = func(a config.Ability) string {
			switch id {
			case p.SunNeedle:
				return fmt.Sprintf(altarText("Pierces %d foes for %g each; reach %g m.", "Пробивает до %d врагов на %g урона; дальность %g м."), a.Count, a.Damage, a.Radius)
			case p.CenserSweep:
				return fmt.Sprintf(altarText("Shove nearby foes. For %g s catch up to %d arrows, bolts or nets within %g m.", "Оттолкнуть врагов. За %g с перехватить до %d стрел, зарядов скелета или сетей в радиусе %g м."), a.Duration, a.Count, a.Radius)
			case p.PilgrimOil:
				return fmt.Sprintf(altarText("Oil: %g m for %g s. Foes slow, allies gain haste; both linger %g s.", "Лужа %g м на %g с: враги замедлены, союзники ускорены ещё %g с после выхода."), a.Radius, a.Duration, a.SlowDuration)
			case p.JudgmentBell:
				return fmt.Sprintf(altarText("After 0.53 s: %g damage within %g m; stagger for %g s.", "Через 0,53 с: %g урона в радиусе %g м и оглушение на %g с."), a.Damage, a.Radius, a.Stun)
			case p.VotiveThread:
				return fmt.Sprintf(altarText("Set a candle within %g m. %d thread beats: %g damage and %g healing each.", "Поставить свечу в пределах %g м. Импульсов нити: %d; каждый наносит %g урона и лечит на %g ОЗ."), a.Radius, a.Count, a.Damage, a.Healing)
			default:
				return fmt.Sprintf(altarText("Each wing: %g damage, %g m. Lance: %g damage and %g healing.", "Крыло: %g урона, размах %g м. Копьё: %g урона и %g ОЗ союзникам."), a.Damage, a.Radius, a.LastDamage, a.Healing)
			}
		}
	}
}

// Six silhouettes readable at hotbar scale: lancet, swinging censer, a tipped
// ampoule, bell and clapper, candle on its thread, and a winged lance.
func c46Icon(id p.SkillID, x, y int32, c color.RGBA) {
	line := func(v ...int32) {
		for i := 2; i < len(v); i += 2 {
			rl.DrawLineEx(rl.Vector2{X: float32(x + v[i-2]), Y: float32(y + v[i-1])}, rl.Vector2{X: float32(x + v[i]), Y: float32(y + v[i+1])}, 2.4, c)
		}
	}
	switch id {
	case p.SunNeedle:
		line(-16, 14, 9, -14, 16, -16, 13, -8, -16, 14)
		line(-13, -3, -9, -3)
		line(-11, -5, -11, -1)
		line(7, 7, 13, 7)
		line(10, 4, 10, 10)
	case p.CenserSweep:
		line(-12, -14, -4, -15, 6, 0)
		line(-4, -15, 13, 0)
		line(3, 0, 15, 0, 12, 8, 7, 9, 3, 0)
		line(-16, 2, -11, 11, -2, 15, 7, 14)
		line(9, -3, 8, -7, 11, -10)
	case p.PilgrimOil:
		line(-15, -8, -10, -14, 1, -7, -3, -1, -15, -8)
		line(-1, -6, 4, -3, 1, 1, -4, -1)
		line(4, 3, 7, 7, 4, 10, 2, 8, 4, 3)
		line(-9, 12, -2, 14, 10, 13, 15, 10)
	case p.JudgmentBell:
		line(-14, 7, -10, 2, -8, -9, -4, -13, 4, -13, 8, -9, 10, 2, 14, 7, -14, 7)
		line(-4, 10, 0, 14, 4, 10)
		line(-13, -9, -16, -4)
		line(13, -9, 16, -4)
	case p.VotiveThread:
		line(5, 11, 5, -2, 12, -2, 12, 11, 5, 11)
		line(8, -5, 5, -8, 9, -16, 11, -9, 8, -5)
		line(-15, -4, -11, 4, -4, 8, 5, 7)
		line(-14, 0, -12, -6, -8, -2)
	case p.SeraphDescent:
		line(0, -16, 0, 14, -3, 8, 0, 16, 3, 8)
		line(-2, -4, -9, -12, -16, -14, -12, -5, -4, 0)
		line(-14, -3, -9, 4, -4, 5)
		line(2, -4, 9, -12, 16, -14, 12, -5, 4, 0)
		line(14, -3, 9, 4, 4, 5)
	}
}
