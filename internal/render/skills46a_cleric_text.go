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
		{p.SunNeedle, "Солнечная игла", "Выстройте врагов в линию. Каждое ранение усиливает луч. Игла поджигает масло паломника.", [4][2]string{{"+6 needle damage.", "Игла наносит на 6 урона больше."}, {"+2 m needle reach.", "Луч проходит ещё 2 м."}, {"Pierce one additional foe.", "Пробивает ещё одного врага."}, {"Recover 3 HP per foe actually wounded.", "Восстановить 3 ОЗ за каждого раненого лучом врага."}}},
		{p.CenserSweep, "Взмах кадила", "Жар кадила ранит и отталкивает врагов. На ходу кадило перехватывает стрелы, заряды и сети.", [4][2]string{{"-4 mana per sweep.", "Взмах стоит на 4 маны меньше."}, {"+0.8 m interception and shove reach.", "Дальность перехвата и толчка больше на 0,8 м."}, {"Catch one additional projectile.", "Кадило перехватывает ещё один снаряд."}, {"Each catch burns the nearest visible foe within 5 m of the shot for 13.", "Перехват обжигает на 13 ближайшего видимого врага в пределах 5 м от снаряда."}}},
		{p.PilgrimOil, "Масло паломника", "Враги вязнут, союзники ускоряются. Солнечная игла или горящий враг один раз поджигает лужу.", [4][2]string{{"-2 s oil cooldown.", "Масло перезаряжается на 2 с быстрее."}, {"+0.6 m oil spread.", "Радиус лужи больше на 0,6 м."}, {"Oil effects linger 0.8 s longer on leaving.", "После выхода эффекты сохраняются ещё на 0,8 с."}, {"First contact frees each ally from slow and root.", "Первое касание героя снимает замедление и обездвиживание."}}},
		{p.JudgmentBell, "Колокол суда", "Сбросьте колокол на пути врагов. Первый удар оглушает и наносит больше урона во внутреннем круге.", [4][2]string{{"-5 mana to toll the bell.", "Удар колокола стоит на 5 маны меньше."}, {"+0.7 m impact radius.", "Радиус удара больше на 0,7 м."}, {"First toll deals +20 to rooted or stunned foes.", "Первый удар наносит +20 обездвиженным или оглушённым."}, {"A second toll deals 50% of base damage, without stun or first-toll bonuses.", "Второй удар наносит 50% базового урона, без оглушения и бонусов первого."}}},
		{p.VotiveThread, "Обетная нить", "Растяните целебную нить свечи, чтобы сильнее обжигать врагов. Стена обрывает нить.", [4][2]string{{"+3 damage on each thread beat.", "Каждый удар нити наносит на 3 урона больше."}, {"Extend casting and break range by 2 m.", "Дальность установки и обрыва нити больше на 2 м."}, {"The thread plays one extra beat.", "Нить пульсирует ещё раз."}, {"Last beat heals twice as much and cleanses.", "Последний импульс лечит вдвое сильнее и снимает ослабление и контроль."}}},
		{p.SeraphDescent, "Сошествие серафима", "Крылья по очереди стягивают врагов под удар копья. В центре живые союзники получают лечение.", [4][2]string{{"+7 damage from each wing.", "Каждое крыло наносит на 7 урона больше."}, {"+1.2 m wingspan per side.", "Размах каждого крыла больше на 1,2 м."}, {"Lance impact restores 13 more HP.", "Удар копья восстанавливает ещё 13 ОЗ."}, {"Foes wounded by a wing take 65% lance damage outside the core, within 5 m.", "Враги, раненные крылом, вне ядра и не далее 5 м от центра получают 65% урона копья."}}},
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
				return fmt.Sprintf(altarText("Wound up to %d foes within %g m. First hit %g, each later wound adds %g. Ignites oil.", "Ранит до %d целей в %g м: первый удар %g, каждый следующий на %g сильнее. Поджигает масло."), a.Count, a.Radius, a.Damage, a.BonusDamage)
			case p.CenserSweep:
				return fmt.Sprintf(altarText("Deal %g and push foes 1.5 m. Catch up to %d arrows, bolts, nets or soul sickles within %g m for %g s.", "Урон %g и толчок на 1,5 м. Перехват до %d стрел, зарядов, сетей или серпов некроманта в радиусе %g м на %g с."), a.Damage, a.Count, a.Radius, a.Duration)
			case p.PilgrimOil:
				return fmt.Sprintf(altarText("Oil %.4g m for %g s. Slow foes and hasten allies for %g s after exit. Needle or burning foe ignites once for %g.", "Масло %.4g м, %g с. Врагов замедляет, героев ускоряет (ещё %g с снаружи). Игла/горящий враг: разово %g урона."), a.Radius, a.Duration, a.SlowDuration, a.Damage)
			case p.JudgmentBell:
				return fmt.Sprintf(altarText("After 0.53 s deal %g within %g m and stun for %g s. First toll +%g within 1 m.", "Через 0,53 с урон %g в радиусе %g м и оглушение на %g с. Первый удар в пределах 1 м наносит ещё %g."), a.Damage, a.Radius, a.Stun, a.BonusDamage)
			case p.VotiveThread:
				return fmt.Sprintf(altarText("Candle within %g m. %d beats of %g damage and %g healing. Stretch to 5 m for +%g damage per beat.", "Свеча до %g м. Импульсов %d, каждый наносит %g и лечит на %g. При длине от 5 м урон каждого +%g."), a.Radius, a.Count, a.Damage, a.Healing, a.BonusDamage)
			default:
				return fmt.Sprintf(altarText("Wings deal %g within a span of %g m per side and pull 1.5 m. Lance deals %g and heals %g within 2.1 m.", "Крылья наносят %g, размах %g м на сторону. Тянут на 1,5 м к копью. В радиусе 2,1 м урон %g и лечение на %g."), a.Damage, a.Radius, a.LastDamage, a.Healing)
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
