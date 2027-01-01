package render

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// The client draws all UI on the raylib thread.
var uiFont rl.Font
var russian bool

func LoadUIFont() func() {
	points := []rune("→·±°Ёё—–«»")
	for c := ' '; c <= '~'; c++ {
		points = append(points, c)
	}
	for c := 'А'; c <= 'я'; c++ {
		points = append(points, c)
	}
	points = append(points, '…') // pending relic/chest status; preserve existing glyph order
	for _, path := range []string{
		filepath.Join(os.Getenv("WINDIR"), "Fonts", "seguisb.ttf"),
		filepath.Join(os.Getenv("WINDIR"), "Fonts", "arial.ttf"),
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
	} {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		f := rl.LoadFontEx(path, 32, points)
		if f.CharsCount != int32(len(points)) {
			continue
		}
		uiFont = f
		rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
		return func() { rl.UnloadFont(uiFont); uiFont = rl.Font{} }
	}
	return func() {}
}

func SetLanguage(code string) { russian = code == "ru" && uiFont.Texture.ID != 0 }
func Text(s string) string {
	if russian {
		if v, ok := translations[s]; ok {
			return v
		}
	}
	return s
}
func textWidth(s string, size int32) int32 {
	if uiFont.Texture.ID == 0 {
		return rl.MeasureText(s, size)
	}
	return int32(rl.MeasureTextEx(uiFont, s, float32(size), .4).X + .5)
}
func drawText(s string, x, y, size int32, c color.RGBA) {
	if uiFont.Texture.ID == 0 {
		rl.DrawText(s, x, y, size, c)
		return
	}
	rl.DrawTextEx(uiFont, s, rl.Vector2{X: float32(x), Y: float32(y)}, float32(size), .4, c)
}
func roomName(s string) string {
	if !russian {
		if v, ok := englishRooms[s]; ok {
			return v
		}
	}
	return s
}

var englishRooms = map[string]string{
	"Крипта душ":              "Crypt of Souls",
	"Зал павших":              "Hall of the Fallen",
	"Алтарь пробуждения":      "Awakening Altar",
	"Центр":                   "Hub",
	"Лич":                     "Lich",
	"Моргрейв":                "Morgrave",
	"Фонтан":                  "Fountain",
	"Северная галерея I":      "North gallery I",
	"Северная галерея II":     "North gallery II",
	"Северная галерея III":    "North gallery III",
	"Щитоносец и лучник":      "Shieldbearer and archer",
	"Мишени и союзники":       "Targets and allies",
	"Враги":                   "Enemies",
	"Особые":                  "Special",
	"Скелет-воин":             "Skeleton warrior",
	"Галерея":                 "Gallery",
	"Орда":                    "Horde",
	"Скелет-лучник":           "Skeleton archer",
	"Сундук · 5 скелетов":     "Chest · 5 skeletons",
	"Скелет-клирик":           "Skeleton cleric",
	"Сделка · воин и стрелок": "Deal · warrior and archer",
	"Пещерный паук":           "Cave spider",
	"Костяная крыса":          "Bone rat",
	"Воин · огненный след":    "Warrior · burning trail",
	"Взрывающийся череп":      "Exploding skull",
	"Два копейщика":           "Two spearmen",
	"Костяной голем":          "Bone golem",
	"Некромант и три воина":   "Necromancer and three warriors",
	"Одержимый рыцарь":        "Possessed knight",
	"Горгулья":                "Gargoyle",
	"Мимик":                   "Mimic",
	"Два блуждающих духа":     "Two wandering spirits",
	"Гуль и две крысы":        "Ghoul and two rats",
	"Лучник · гром":           "Archer · thunder",
	"Командир · два воина":    "Commander · 2 warriors",
	"Клирик и раненый":        "Cleric and wounded warrior",
	"Караульная":              "Guardroom", "Стрельбище": "Shooting Range", "Часовня": "Chapel", "Приют": "Refuge", "Зал костей": "Hall of Bones", "Тихий источник": "Quiet Spring", "Галерея стрел": "Arrow Gallery", "Склеп": "Crypt", "Тронный зал": "Throne Room"}

// Server events arrive as English sentences. Only translate known templates,
// keeping the player name intact even if it contains a template fragment.
func eventText(s string) string {
	if room, ok := strings.CutPrefix(s, "Combat started: "); ok {
		if russian {
			return "Начало боя: " + roomName(room)
		}
		return "Combat started: " + roomName(room)
	}
	if !russian {
		return s
	}
	if translated, ok := translations[s]; ok {
		return translated
	}
	for _, class := range []string{"Guardian", "Ranger", "Cleric"} {
		if name, ok := strings.CutSuffix(s, " joined as "+class); ok {
			return name + " входит в группу (" + Text(class) + ")"
		}
	}
	for _, pair := range [][2]string{
		{" left", " покидает группу"},
		{" revived at the fountain", " воскресает у фонтана"}, {" gained a level", " повышает уровень"},
		{" chose a starting skill", " выбирает стартовый навык"},
		{" recovered after a difficult battle", " восстанавливает здоровье после тяжёлого боя"},
		{" catches breath before the Lich", " переводит дух перед боем с Личом"},
		{" died", " погибает"},
		{" is on cooldown", " перезаряжается"},
	} {
		if name, ok := strings.CutSuffix(s, pair[0]); ok {

			return name + pair[1]
		}
	}
	return s
}

var translations = map[string]string{
	"Mimic!":                            "Мимик!",
	"Mimic defeated · +2 shards":        "Мимик повержен · +2 осколка",
	"Morgrave dropped the crypt key.":   "Моргрейв выронил ключ от крипты.",
	"The party obtained the crypt key.": "Группа получила ключ от крипты.",
	"Local server unavailable":          "Не удалось запустить локальный сервер",
	"Could not save completion":         "Не удалось сохранить прохождение",
	"Could not read progression":        "Не удалось загрузить прогресс",
	"Class completion saved (%d/3)":     "Прохождение сохранено (%d/3)",
	"Training unlocked":                 "Полигон открыт",
	"Network search incomplete":         "Поиск по сети завершён не полностью",

	"Solo game":                               "Одиночная игра",
	"Play solo":                               "Играть одному",
	"Create co-op lobby":                      "Создать лобби (2–3)",
	"Choose a hero and start immediately":     "Выберите героя и сразу начните игру",
	"Training (%d/3)":                         "Полигон (%d/3)",
	"Finish the maze with every class (%d/3)": "Пройдите лабиринт всеми классами (%d/3)",
	"Training is locked":                      "Полигон закрыт",
	"This seed is reserved for Training":      "Этот сид зарезервирован для полигона",
	"Preparing training":                      "Подготовка полигона",
	"Preparing solo game":                     "Подготовка одиночной игры",
	"Creating lobby":                          "Создание лобби",
	"Starting the dungeon":                    "Начинаем игру",
	"TRAINING / CHOOSE HERO":                  "ПОЛИГОН / ВЫБОР ГЕРОЯ",
	"SOLO / CHOOSE HERO":                      "ОДИНОЧНАЯ ИГРА / ВЫБОР ГЕРОЯ",
	"Key bindings":                            "Управление",
	"Finding network lobbies":                 "Поиск лобби в сети",
	"Direct address":                          "Адрес сервера",
	"Search address":                          "Найти",
	"Enter IP or host:port":                   "Введите IP или host:port",
	"Invalid server address":                  "Неверный адрес сервера",
	"Could not reach server":                  "Не удалось связаться с сервером",
	"No lobbies found":                        "Лобби не найдены",
	"Refresh":                                 "Обновить",
	"LAN / Radmin":                            "Локальная сеть / Radmin",
	"Host starts co-op game":                  "Кооперативную игру начинает хост",

	"Training   ·   T":    "Полигон   ·   T",
	"   /   Defeat":       "   /   Поражение",
	"   /   Victory":      "   /   Победа",
	"Retry":               "Повторить",
	"To hub":              "В центр",
	"Restore resources":   "Восстановить ресурсы",
	"Reset build":         "Сбросить сборку",
	"Immortality  /  off": "Бессмертие  /  выкл",
	"Immortality  /  on":  "Бессмертие  /  вкл",
	"Wound allies":        "Ранить союзников",
	"Return to the hub to change class, skills, relics or boss phase.": "Класс, навыки, реликвии и фазы Моргрейва доступны в центре.",
	"Hero and bosses":                  "Герой и боссы",
	"Lich   /   start fight":           "Лич   /   начать бой",
	"I · Full fight":                   "I · Полный бой",
	"Phase III":                        "III фаза",
	"Morgrave   /   starting phase":    "Моргрейв   /   начало боя",
	"Full fight":                       "Полный бой",
	"Phase II":                         "II фаза",
	"Hew · Leave the cut":              "Рубящий удар · Шаг в сторону",
	"Hunt · Cross the lane":            "Наскок · Выйдите из полосы",
	"Transformation":                   "Превращение",
	"Ordinary   %d":                    "Обычные   %d",
	"Heavy   %d":                       "Тяжёлые   %d",
	"Fallen ally":                      "Павший союзник",
	"Test revival at a fountain":       "Для проверки воскрешения у фонтана",
	"Changing class resets the build.": "Смена класса начинает новую проверку с базовой сборкой.",
	"No upgrades":                      "Без улучшений",
	"All upgrades":                     "Все улучшения",
	"Choose a chest drop or equip it directly in a slot below.": "Выбери добычу для сундука или сразу надень её в нужный слот.",
	"   /   Immortal":      "   /   Бессмертие",
	"Fountains and skills": "Фонтаны и навыки",
	"Training   /   M":     "Полигон   /   M",

	"Training": "Полигон", "Maze": "Лабиринт",
	"Seed": "Сид", "Random": "Случайный", "Copy": "Копировать", "Fixed map": "Фиксированная карта", "Server seed": "Сид сервера", "Enter a seed": "Введите сид", "Zero is not allowed": "Сид не может быть нулём", "Expected a signed integer": "Введите целое десятичное число", "Outside int64 range": "Число вне диапазона int64",
	"Select a slot to compare": "Выберите ячейку для сравнения",
	"Open chest":               "Открыть сундук", "Inspect deal": "Посмотреть сделку", "Choose reward": "Выбрать награду",
	"F — Open chest":        "F — Открыть сундук",
	"Select slot 1, 2 or 3": "Выберите слот 1, 2 или 3",
	"Equip":                 "Надеть", "Replace": "Заменить", "Now": "Сейчас", "After replacement": "После замены",
	"Take +1 shard":           "Забрать +1 осколок",
	"invalid relic upgrade":   "Улучшение недоступно. Проверьте ранг, осколки и состояние боя.",
	"invalid relic dismantle": "Разбор недоступен. Проверьте предмет и состояние боя.",
	"invalid relic swap":      "Замена недоступна. Проверьте слоты и состояние боя.",
	"expired chest offer":     "Сундук недоступен. Проверьте расстояние, бой и состав реликвий.",
	"invalid relic slot":      "Выберите доступный слот.",
	"duplicate needs no slot": "Повтор не требует выбора слота.",
	"Leave in chest":          "Оставить в сундуке", "Removed item goes to reserve": "Снятая реликвия останется в запасе",
	"M - Map":              "M - Карта",
	"Cursed fountain":      "Проклятый фонтан",
	"F - inspect the deal": "F — посмотреть сделку",
	"Martyr's Chains":      "Цепи мученика",
	"Combat: -15% damage taken, -10% walk speed": "В бою: -15% входящего урона, -10% скорости ходьбы",
	"Dash unchanged. No HP cost.":                "Рывок без изменений. Без потери ОЗ.",
	"Cannot be removed until the run ends.":      "Нельзя снять до конца забега.",
	"Take epic upgrade":                          "Взять эпическое улучшение",
	"Until run end":                              "До конца забега",
	"Take the chains":                            "Взять Цепи",
	"Deal accepted":                              "Сделка заключена",
	"Deal declined":                              "Вы отказались от сделки",
	"No eligible epic upgrades":                  "Нет подходящих эпических улучшений",
	"Requires more than 20 max HP":               "Для дара нужно больше 20 макс. ОЗ",
	"Cost for this run":                          "Цена до конца забега",
	"-20 max HP":                                 "-20 макс. ОЗ",
	"Before":                                     "До", "After": "После",
	"Accept deal": "Принять сделку", "Decline forever": "Отказаться навсегда", "Leave deal": "Отойти",
	"Declined": "Отказ",

	"First hit marks you once. Leave the rune within 1.5 s or take 6 damage.": "Первый удар оставит руну один раз за бой. Выйдите за 1,5 с или получите 6 урона.",
	"Only you pay 20 max HP for this run.":                                    "Только вы теряете 20 макс. HP до конца забега.",
	"Expires when the next fight starts.":                                     "Предложение исчезнет в начале следующего боя.",
	"1 Accept     2 Decline     Esc Leave":                                    "1 Принять     2 Отказаться     Esc Отойти",
	"invalid cursed fountain choice":                                          "Сделка недоступна",
	"Burning trail":                                                           "Пылающий след",
	"Thunderstorm":                                                            "Гроза",
	"Commander":                                                               "Командир",
	"Morgrave, Death Knight":                                                  "Моргрейв, рыцарь смерти",
	"Roar · Dash at the end":                                                  "Рык на весь зал · Рывок в конце",
	"Hook · Step aside":                                                       "Цепь · Уйдите в сторону",
	"Chain · Dash to break free":                                              "Цепь · Рывок для разрыва",
	"Shoulder charge · Step aside":                                            "Удар плечом · Уйдите в сторону",
	"Rifts · Leave the lanes":                                                 "Разломы · Выйдите из полос",
	"Summoning altar":                                                         "Алтарь призыва",
	"Exposed +30%":                                                            "Уязвимость +30%",
	"Bone rat":                                                                "Костяная крыса",
	"Exploding skull":                                                         "Взрывающийся череп",
	"+10 HP to primary heal":                                                  "+10 HP основной цели",
	"+3 m healing range":                                                      "Дальность лечения +3 м",
	"Remove control and weakness from the primary target.":                    "Снимает контроль и ослабление с основной цели.",
	"Heal a second injured hero for 50%.":                                     "Второй раненый герой получает 50% лечения.",
	"+10 direct damage":                                                       "+10 прямого урона",
	"+2 s burning":                                                            "Горение дольше на 2 с",
	"Ignite other foes within 3 m on impact.":                                 "При попадании поджигает остальных врагов в радиусе 3 м.",
	"+10 wave damage":                                                         "Урон волны +10",
	"-3 s cooldown":                                                           "КД -3 с",
	"Stun foes hit for 1.5 s.":                                                "Оглушает задетых врагов на 1,5 с.",
	"+2 HP per pulse":                                                         "+2 HP за импульс",
	"At cast, heroes inside gain 15 mana and Aegis for 2 s.":                  "При создании герои внутри получают 15 маны и Эгиду на 2 с.",
	"Heal the lowest HP fraction within %g m (including you) for %g HP.": "В радиусе %g м герой с наименьшей долей HP (включая вас) получает %g HP.",
	" Second hero: %g HP.":                                                     " Второй герой получает %g HP.",
	"%g direct + %d/s for %g s (%g total).":                                    "%g прямого урона и %d/с на %g с (всего %g).",
	" Within %g m: %g burn damage.":                                            " В радиусе %g м ещё %g урона другим врагам от горения.",
	"%g m, %g damage. Interrupt, push 3 m, remove control and weakness.":       "%g м, %g урона. Прерывает атаки, отбрасывает на 3 м, снимает контроль и ослабление.",
	"%g m for %g s. +%g HP/s, %g damage/s, 35%% protection, control immunity.": "%g м на %g с. +%g HP/с, %g урона/с, защита 35%% и иммунитет к контролю.",
	"+20% damage":                                "Урон +20%",
	"Slow the target by 50% for 2 s.":            "Замедляет цель на 50% на 2 с.",
	"Deal 25 damage to other foes within 2.5 m.": "25 урона другим врагам в радиусе 2,5 м.",
	"+1 s root duration":                         "Обездвиживание дольше на 1 с.",
	"Root all foes in range.":                    "Обездвиживает всех врагов в области.",
	"+1 s duration (10 volleys)":                 "+1 с действия, всего 10 залпов.",
	"Triple damage on the final volley.":         "Последний залп наносит тройной урон.",
	"+15 HP per archer":                          "+15 HP каждому лучнику",
	"+3 s duration":                              "Длительность +3 с",
	"Archers deal 70% of base damage.":           "Лучники наносят 70% исходного урона.",
	"Summon a third archer.":                     "Призывает третьего лучника.",
	"%.4g damage at %g m/s. Knocks back.":        "Урон %.4g, скорость %g м/с. Отбрасывает цель.",
	"first foe":                                  "первую цель",
	"all foes":                                   "всех врагов",
	"At feet, %g s, max 2. Root %s for %g s. Slow secondary targets by 50%% for %g s within %g m.": "Под ногами на %g с, до 2 шт. Обездвиживает %s на %g с. Вторичные цели замедлены на 50%% на %g с в радиусе %g м.",
	"%g m, %g s. %d volleys every 0.5 s for %g each, last %g (total %g).":                          "Радиус %g м, %g с. Залпов %d с шагом 0,5 с по %g урона, последний %g (всего %g).",
	"%d archers for %g s. %g HP each, %g damage (%g%% of base).":                                   "Лучников %d на %g с. По %g HP, урон %g (%g%% исходного).",
	"+1 m radius": "Радиус +1 м",
	"Hit 2+ enemies to regain 10 mana once per cast.": "За попадание по 2+ врагам возвращает 10 маны один раз.",
	"Strike in a full circle.":                        "Удар по полному кругу.",
	"-5 mana cost":                                    "Расход маны -5",
	"+2 m radius":                                     "Радиус +2 м",
	"+1 s duration":                                   "Длительность +1 с",
	"Remove control and weakness from everyone shielded on cast.": "При применении снимает контроль и ослабление со всех под защитой.",
	"-2 s cooldown": "Перезарядка -2 с",
	"+0.5 s stun":   "Оглушение +0,5 с",
	"Allies in range also gain 30% speed for 4 s.": "Союзники в области тоже получают +30% скорости на 4 с.",
	"-10 mana cost":    "Расход маны -10",
	"+20 temporary HP": "+20 временных HP",
	"+2 s duration":    "Длительность +2 с",
	"Direct sword kills add 1 s each, up to 5 s per cast.": "За каждое убийство прямым ударом меча +1 с, до +5 с за применение.",
	"Skill upgrade":           "Улучшение навыка",
	"%.4g damage, %g m, %d°.": "Урон %.4g, радиус %g м, сектор %d°.",
	"Remove your slow. You and allies within %g m at cast take 60%% less damage for %g s.":  "Снимает своё замедление. Вы и союзники в радиусе %g м при применении получают на 60%% меньше урона на %g с.",
	"Interrupt, stun %g s and taunt 5 s within %g m. Gain 30%% speed for %g s.":             "Враги оглушены на %g с и спровоцированы на 5 с в радиусе %g м. Срыв атак и +30%% скорости на %g с.",
	"%g s of +50%% basic damage, +40%% reach, immunity to new debuffs and %g temporary HP.": "На %g с даёт +50%% урона и +40%% дальности базовых атак, защиту от новых отрицательных эффектов и %g временных HP.",
	"Skills":                             "Навыки",
	"Relics":                             "Реликвии",
	"Steel Feather":                      "Стальное перо",
	"Ash Cloak":                          "Пепельный плащ",
	"Sundial":                            "Солнечные часы",
	"Stone Seal":                         "Каменная печать",
	"Amber Vessel":                       "Янтарный сосуд",
	"Wind Spurs":                         "Шпоры ветра",
	"Hunter's Tip":                       "Наконечник охотника",
	"First HP hit per fight -%d%%":       "Первый урон по HP за бой -%d%%",
	"Combat mana regen +%d%%":            "В бою восстановление маны +%d%%",
	"Combat dash: speed +%d%% for %ds":   "Рывок в бою даёт +%d%% скорости на %d с",
	"Basic hit +%d%% at full HP":         "Обычная атака по цели с полным HP +%d%%",
	"Reserve  ·  Click item to equip":    "Запас  ·  Нажмите, чтобы надеть",
	"Hunter's Fang":                      "Клык охотника",
	"Basic attack damage +%d%%":          "Урон обычной атаки +%d%%",
	"Enemy projectile damage -%d%%":      "Урон вражеских снарядов -%d%%",
	"Dash cooldown -%d%%":                "Перезарядка рывка -%d%%",
	"Basic hit +%d%% at %d%% HP or less": "Обычная атака +%d%% при HP цели до %d%% вкл.",
	"Equipped":                           "Надето",
	"In reserve":                         "В запасе",
	"Upgraded":                           "Улучшено",
	"Duplicate":                          "Повтор",
	"Equipment locked":                   "Действия недоступны",
	"+1 shard":                           "+1 осколок",
	"Collection complete":                "Коллекция собрана",
	"Shards %d   Cost %d":                "Осколки %d   Цена %d",
	"Improve":                            "Улучшить",
	"Confirm":                            "Да",
	"Cancel":                             "Отмена",
	"Need more shards":                   "Мало осколков",
	"Upgrade (-%d)":                      "Улучшение (-%d)",
	"Select a slot to replace":           "Выберите слот для замены",
	"Click the reserve relic to equip":   "Для замены нажмите на реликвию в запасе",
	"Reserve":                            "Запас",
	"Drag a skill or click two slots":    "Перетащите навык или нажмите два слота",
	"Reward history":                     "История выбора",
	"Level %d":                           "Уровень %d",
	"No rewards yet":                     "Наград пока нет",
	"%s / CD %.0f s":                     "%s / КД %.0f с",
	"Waiting for a teammate to choose a reward before combat.":                                          "Вход в бой откроется, когда союзники выберут награды.",
	"Reward saved until combat ends.":                                                                   "Выбор награды вернётся после боя.",
	"The entire party has fallen.":                                                                      "Вся группа погибла.",
	"Resume run":                                                                                        "Продолжить забег",
	"45 damage in a frontal semicircle, 3.5 m.":                                                         "45 урона в секторе 180 градусов перед героем, радиус 3,5 м.",
	"Remove your slow. Allies within 4 m and you take 60% less damage for 4 s.":                         "Снимает замедление со Стража. На 4 с снижает урон по нему и союзникам в радиусе 4 м на 60%.",
	"Interrupt, stun 1.5 s and taunt 5 s within 5 m. Gain 30% speed for 4 s.":                           "В радиусе 5 м срывает атаки, оглушает на 1,5 с и провоцирует на 5 с. +30% скорости на 4 с.",
	"10 s of +50% basic damage, +40% reach, immunity to new debuffs and 40 temporary HP.":               "На 10 с даёт +50% урона и +40% дальности базовых атак, защиту от новых отрицательных эффектов и 40 временных HP.",
	"Fast oversized arrow deals 50 damage and pushes the target back.":                                  "Быстрая крупная стрела наносит 50 урона и слегка отбрасывает цель.",
	"Trap at feet (15 s, max 2). Root first foe 1.5 s, slow others within 2.5 m by 50% for 3 s.":        "До двух ловушек на 15 с. Первая цель обездвижена на 1,5 с, остальные в 2,5 м замедлены на 50% на 3 с.",
	"At cursor, radius 3.5 m. Deal 10 every 0.5 s for 4 s (80 max).":                                    "Под курсором в радиусе 3,5 м наносит 10 урона каждые 0,5 с в течение 4 с, всего до 80.",
	"Two independent archers for 10 s, 30 HP each, 50% basic shot damage.":                              "Два самостоятельных лучника на 10 с. У каждого 30 HP и 50% урона базового выстрела.",
	"Restore 30 HP to the most injured ally within 8 m, including yourself.":                            "Восстанавливает 30 HP самому раненому союзнику в радиусе 8 м, включая себя.",
	"Projectile deals 30 damage plus 6 per second for 4 s.":                                             "Снаряд наносит 30 урона и ещё по 6 каждую секунду в течение 4 с.",
	"Within 5 m deal 40, interrupt and push 3 m. Remove control and weakness from allies.":              "В радиусе 5 м срывает атаки, наносит 40 урона, отбрасывает на 3 м и снимает контроль и ослабление.",
	"5 m at cursor for 8 s. Allies gain 5 HP/s, 35% protection and control immunity. Foes lose 5 HP/s.": "Круг 5 м под курсором на 8 с. Союзникам 5 HP/с, защита 35% и иммунитет к контролю. Врагам 5 урона/с.",
	"Cleave": "Рассекающий удар", "Avatar of war": "Аватар войны", "Arrow rain": "Град стрел", "Ghost hunter": "Призрачный охотник", "Holy fire": "Священный огонь", "Light wave": "Световая волна",
	"Common": "Обычная", "Rare": "Редкая", "Epic": "Эпическая", "Legendary": "Легендарная",
	"1 heavy cell": "1 тяжёлая ячейка", "1 ordinary cell": "1 обычная ячейка", "%s / %s / CD %.0f s": "%s / %s / КД %.0f с",
	"Empty": "Пусто", "Find a skill at a fountain.": "Получите навык у фонтана.",
	"Fountain - choose 1 / 2 / 3": "Фонтан — выберите 1 / 2 / 3", "+25 maximum HP": "+25 к максимуму HP", "Gain the extra HP immediately.": "Прибавка сразу восполняется.",
	"+20 maximum mana": "+20 к максимуму маны", "+1 maximum ordinary cell": "+1 к максимуму обычных ячеек", "Refill to the new maximum.": "Восполнение до нового максимума.",
	"All rewards grant a level, 50% max HP and full mana and cells.": "Любая награда даёт уровень, лечит на 50% прежнего максимума HP и восполняет ману и ячейки.",
	"Choose Q, E or R": "Выберите Q, E или R", "Replace %s with %s on %s?": "Заменить навык «%s» на «%s» в слоте %s?",
	"Upgrades stay with %s and will not transfer.": "Улучшения останутся у навыка «%s». Новый навык их не получит.",
	"Enter - confirm": "Enter — подтвердить", "Esc / Backspace - back to rewards": "Esc / Backspace — вернуться к наградам",
	"F - choose a fountain reward": "F — выбрать награду фонтана", "Wait for the first visit to a fountain.": "Союзники могут воскресить вас при первом входе в комнату фонтана.",
	"RUN OVER": "ГРУППА ПОГИБЛА", "Esc - leave and start a new run": "Esc — выйти для нового забега",
	"empty slot": "Пустой слот", "target out of reach": "Точка слишком далеко или за препятствием", "invalid aim": "Неверная цель", "cannot cast": "Навык недоступен", "invalid skill assignment": "Неверное назначение навыка", "invalid fountain choice": "Награда недоступна", "cannot use fountain": "Фонтан недоступен",

	"Settings":                               "Настройки",
	"SETTINGS":                               "НАСТРОЙКИ",
	"Exit game":                              "Выйти из игры",
	"Back":                                   "Назад",
	"Next":                                   "Вперёд",
	"Resume":                                 "Продолжить",
	"Language":                               "Язык",
	"Graphics":                               "Графика",
	"Voxel":                                  "Воксели",
	"Borderless window":                      "В окне без рамки",
	"Saturation":                             "Насыщенность",
	"Fullscreen":                             "Во весь экран",
	"Windowed":                               "В окне",
	"Performance":                            "Статистика",
	"Show":                                   "Показать",
	"Hide":                                   "Скрыть",
	"FPS limit":                              "Лимит FPS",
	"Changes are saved automatically":        "Настройки сохраняются автоматически",
	"Online game  /  The world keeps moving": "Сетевая игра продолжается, пока открыто меню",
	"Could not save settings":                "Не удалось сохранить настройки",
	"CHOOSE YOUR HERO":                       "ВЫБЕРИТЕ ГЕРОЯ",
	"SELECT":                                 "ВЫБРАТЬ",
	"Guardian":                               "Страж",
	"Ranger":                                 "Следопыт",
	"Cleric":                                 "Клирик",
	"Melee  /  Shields":                      "Ближний бой  /  Щиты",
	"Ranged  /  Traps":                       "Стрельба  /  Ловушки",
	"Healing  /  Support":                    "Лечение  /  Поддержка",
	"Connected":                              "Подключено",
	"Connecting to server":                   "Подключение к серверу",
	"Joining the party":                      "Вход в группу",
	"Preparing the dungeon":                  "Подготовка подземелья",
	"Waiting for world data":                 "Загрузка мира",
	"Waiting for hero":                       "Загрузка героя",
	"Server unavailable":                     "Сервер недоступен",
	"Entered server unavailable":             "Указанный сервер недоступен",
	"Host ended the game":                    "Хост завершил игру",
	"Connection lost":                        "Соединение потеряно",
	"  /  Retry in %ds":                      "  /  Повтор через %d с",
	"server is full (3 players)":             "На сервере нет свободных мест",
	"name is already in use":                 "Имя уже занято",
	"name must contain 1-24 bytes":           "Длина имени должна быть от 1 до 24 байт",
	"protocol version mismatch":              "Версия протокола не совпадает",
	"%s  %s  Level %d":                       "%s  %s  Ур. %d",
	"HP %.0f / %.0f":                         "Здоровье %.0f / %.0f",
	"Mana %.0f / %.0f":                       "Мана %.0f / %.0f",
	"Ability cells are shown in the hotbar":  "Ячейки показаны на панели умений",
	"DEAD":                                   "ПОГИБ",
	" - enemies: %d":                         " — врагов: %d",
	"YOU DIED":                               "ВЫ ПОГИБЛИ",
	"DUNGEON COMPLETED":                      "ПОДЗЕМЕЛЬЕ ПРОЙДЕНО",
	"The group is victorious. Esc opens the exit menu.": "Ваша группа победила! Нажмите Esc, чтобы открыть меню.",
	"%.0f mana":                 "%.0f маны",
	"Cells %d/%d":               "Ячейки %d/%d",
	"Dash":                      "Рывок",
	"Attack upgrade":            "Улучшение атаки",
	"Attack":                    "Атака",
	"LMB":                       "ЛКМ",
	"Basic attack":              "Базовая атака",
	"+15% basic attack damage.": "+15% урона базовой атаки.",
	"Every third swing that hits deals +50% damage.":                        "Каждый третий успешный взмах наносит на 50% больше урона.",
	"Every fifth swing that hits restores 5 HP.":                            "Каждый пятый успешный взмах восстанавливает 5 HP.",
	"Every third swing that hits sends a 6 m wave for 15 damage per enemy.": "Каждый третий успешный взмах выпускает волну на 6 м. По 15 урона каждому врагу на пути.",
	"+25% arrow speed.": "+25% скорости стрел.",
	"The main arrow pierces once, dealing 50% damage to the next enemy.":                    "Основная стрела пробивает первую цель и наносит второй 50% урона.",
	"Every third shot adds two arrows at +/-12 degrees for 40% damage each.":                "Каждый третий выстрел добавляет две стрелы под углами ±12° с 40% урона каждая.",
	"Recover 3 mana on bolt hit.":                                                           "Попадание болта восстанавливает 3 маны.",
	"Every fourth bolt hit heals the most injured ally within 8 m for 6 HP, including you.": "Каждое четвёртое попадание лечит на 6 HP самого раненого союзника в радиусе 8 м, включая вас.",
	"Bolts hit up to two other nearest visible enemies within 4 m for 8 damage each.":       "Болт поражает до двух ближайших видимых врагов в радиусе 4 м от первой цели. По 8 урона каждому.",
	"Dash upgrade":                                                                 "Улучшение рывка",
	"Dash up to %.0f m / %s / CD %.2f s":                                           "Рывок до %.0f м / %s / КД %.2f с",
	"Cooldown reduced by %.0f%%.":                                                  "Время перезарядки меньше на %.0f%%.",
	"Costs %d less mana.":                                                          "Расход маны меньше на %d.",
	"Gain Aegis for %d s.":                                                         "Эгида на %d с.",
	"Leave a Snare at the start. Two traps total.":                                 "Силки в начале рывка. Общий лимит — две ловушки.",
	"Burning trail deals %d damage per second for %d s.":                           "Обжигающий след наносит %d урона в секунду в течение %d с.",
	"Interrupt and stun enemies along the path for %d s.":                          "Прерывает атаки и оглушает врагов на пути на %d с.",
	"Next basic arrow deals x%d damage. Does not stack.":                           "Урон следующей базовой стрелы x%d. Заряды не копятся.",
	"Grant other allies along the path Aegis for %d s.":                            "Даёт другим союзникам на пути Эгиду на %d с.",
	"Dash through nets and slows, removing both.":                                  "Рывок доступен под сеткой и замедлением и снимает их.",
	"Leave a moving decoy with %d HP for %d s. It draws enemies and never shoots.": "Подвижная приманка с %d HP на %d с отвлекает врагов и не стреляет.",
	"Teleport through nets and slows, removing both.":                              "Телепортация доступна под сеткой и замедлением и снимает их.",
	"dash blocked":         "Путь для рывка перекрыт",
	"invalid dash upgrade": "Недоступное улучшение рывка",
	"Aegis":                "Эгида",
	"War shout":            "Боевой клич",
	"Power shot":           "Мощный выстрел",
	"Snare":                "Силки",
	"Heal":                 "Исцеление",
	"Sanctuary":            "Святилище",
	"Room cleared. Cleric recovers up to 2 ordinary cells.": "Комната зачищена. Клирик восстанавливает до 2 обычных ячеек.",
	"Room cleared. Cleric recovers 1 ordinary cell.":        "Комната зачищена. Клирик восстанавливает 1 обычную ячейку.",
	"Dungeon completed — the party is victorious!":          "Подземелье пройдено! Группа победила!",
	"dead players cannot act":                               "После гибели действия недоступны",
	"you are afraid":                                        "Вы в страхе",
	"you are stunned":                                       "Вы оглушены",
	"basic attack is on cooldown":                           "Атака ещё не готова",
	"dash is on cooldown":                                   "Рывок ещё не готов",
	"cannot dash while slowed, rooted or stunned":           "Рывок недоступен при замедлении, обездвиживании или оглушении",
	"not enough mana for dash":                              "Недостаточно маны для рывка",
	"not enough mana":                                       "Недостаточно маны",
	"not enough ordinary cells":                             "Не хватает обычных ячеек",
	"not enough heavy cells":                                "Не хватает тяжёлых ячеек",
	"no injured ally in range":                              "Поблизости нет раненых союзников",
	"this player has already used the fountain":             "Вы уже использовали фонтан",
	"clear a new encounter to awaken another fountain":      "Выиграйте новый бой, чтобы пробудить следующий фонтан",
	"move closer to the fountain":                           "Подойдите ближе к фонтану",
	"connection closed":                                     "Соединение закрыто",
	"action queue is full":                                  "Очередь действий заполнена",
	"DEBUG  renderer=%s":                                    "Графика: %s",
	"FPS %d  frame %.2f ms":                                 "FPS %d  кадр %.2f мс",
	"entities P%d E%d projectile%d":                         "Герои %d  Враги %d  Снаряды %d",
	"GPU meshes: shared primitives":                         "GPU: общие примитивы",
	"draw calls %d (shadow %d)":                             "Отрисовки %d (тени %d)",
	"particles %d/%d  models %d":                            "Частицы %d/%d  Модели %d",
	"shadow map %t  torches %d":                             "Тени %t  Факелы %d",
	"Players":                                               "Игроки", "Create lobby": "Создать лобби", "Lobby list": "Список лобби", "Exit": "Выход", "Player limit": "Лимит игроков", "No open lobbies": "Нет открытых лобби",
	"Join": "Войти", "Full": "Нет мест", "Taken": "Занято", "Leave lobby": "Покинуть лобби",
	"START": "СТАРТ", "Players  %d / %d": "Игроков  %d / %d", "Waiting for the host": "Ждём старта от хоста",
	"Class taken": "Этот класс уже занят", "Lobby unavailable": "Лобби недоступно", "Lobby full": "Нет свободных мест",
	"Return with your original class": "Выберите прежний класс",
}
