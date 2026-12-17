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
	points := []rune("Ёё—–«»")
	for c := ' '; c <= '~'; c++ {
		points = append(points, c)
	}
	for c := 'А'; c <= 'я'; c++ {
		points = append(points, c)
	}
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

var englishRooms = map[string]string{"Караульная": "Guardroom", "Стрельбище": "Shooting Range", "Часовня": "Chapel", "Приют": "Refuge", "Зал костей": "Hall of Bones", "Тихий источник": "Quiet Spring", "Галерея стрел": "Arrow Gallery", "Склеп": "Crypt", "Тронный зал": "Throne Room"}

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
	"Skills":                          "Навыки",
	"Drag a skill or click two slots": "Перетащите навык или нажмите два слота",
	"Reward history":                  "История выбора",
	"Level %d":                        "Уровень %d",
	"No rewards yet":                  "Наград пока нет",
	"%s / CD %.0f s":                  "%s / КД %.0f с",
	"Waiting for a teammate to choose a reward before combat.":                                          "Вход в бой откроется, когда союзники выберут награды.",
	"Reward saved until combat ends.":                                                                   "Выбор награды вернётся после боя.",
	"The entire party has fallen.":                                                                      "Вся группа погибла.",
	"Resume run":                                                                                        "Продолжить забег",
	"45 damage in a frontal semicircle, 3.5 m.":                                                         "45 урона в секторе 180 градусов перед героем, радиус 3,5 м.",
	"Remove your slow. Allies within 4 m and you take 60% less damage for 4 s.":                         "Снимает замедление со Стража. На 4 с снижает урон по нему и союзникам в радиусе 4 м на 60%.",
	"Interrupt, stun 1.5 s and taunt 5 s within 5 m. Gain 30% speed for 4 s.":                           "В радиусе 5 м срывает атаки, оглушает на 1,5 с и провоцирует на 5 с. +30% скорости на 4 с.",
	"10 s of +50% basic damage, +40% reach, control immunity and 40 temporary HP.":                      "На 10 с даёт +50% урона и +40% дальности базовых атак, иммунитет к контролю и 40 временных HP.",
	"Fast oversized arrow deals 50 damage and pushes the target back.":                                  "Быстрая крупная стрела наносит 50 урона и слегка отбрасывает цель.",
	"Trap at feet (15 s, max 2). Root first foe 1.5 s, slow others within 2.5 m by 50% for 3 s.":        "До двух ловушек на 15 с. Первая цель обездвижена на 1,5 с, остальные в 2,5 м замедлены на 50% на 3 с.",
	"At cursor, radius 3.5 m. Deal 10 every 0.5 s for 4 s (80 max).":                                    "Под курсором в радиусе 3,5 м наносит 10 урона каждые 0,5 с в течение 4 с, всего до 80.",
	"Two independent archers for 10 s, 30 HP each, 50% basic shot damage.":                              "Два самостоятельных лучника на 10 с. У каждого 30 HP и 50% урона базового выстрела.",
	"Restore 45 HP to the most injured ally within 8 m, including yourself.":                            "Восстанавливает 45 HP самому раненому союзнику в радиусе 8 м, включая себя.",
	"Projectile deals 30 damage plus 6 per second for 4 s.":                                             "Снаряд наносит 30 урона и ещё по 6 каждую секунду в течение 4 с.",
	"Within 5 m deal 40, interrupt and push 3 m. Remove nets and slows from allies.":                    "В радиусе 5 м срывает атаки, наносит 40 урона, отбрасывает на 3 м и снимает сетки и замедления.",
	"5 m at cursor for 8 s. Allies gain 6 HP/s, 35% protection and control immunity. Foes lose 5 HP/s.": "Круг 5 м под курсором на 8 с. Союзникам 6 HP/с, защита 35% и иммунитет к контролю. Врагам 5 урона/с.",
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
	"Resume":                                 "Продолжить",
	"Language":                               "Язык",
	"Graphics":                               "Графика",
	"Voxel":                                  "Воксели",
	"Display":                                "Режим экрана",
	"Fullscreen":                             "Во весь экран",
	"Windowed":                               "В окне",
	"Performance":                            "Статистика",
	"Show":                                   "Показать",
	"Hide":                                   "Скрыть",
	"FPS limit   %d":                         "Лимит FPS   %d",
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
	"%.0f mana":                          "%.0f маны",
	"Cells %d/%d":                        "Ячейки %d/%d",
	"Dash":                               "Рывок",
	"Dash upgrade":                       "Улучшение рывка",
	"Dash up to %.0f m / %s / CD %.2f s": "Рывок до %.0f м / %s / КД %.2f с",
	"Cooldown reduced by %.0f%%.":        "Время перезарядки меньше на %.0f%%.",
	"Costs %d less mana.":                "Расход маны меньше на %d.",
	"Gain Aegis for %d s.":               "Эгида на %d с.",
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
	"Room cleared. Cleric ordinary cells restored; health and mana were not restored.": "Комната зачищена. Восстановлены только обычные ячейки клирика.",
	"Dungeon completed — the party is victorious!":                                     "Подземелье пройдено! Группа победила!",
	"dead players cannot act":                     "После гибели действия недоступны",
	"you are stunned":                             "Вы оглушены",
	"basic attack is on cooldown":                 "Атака ещё не готова",
	"dash is on cooldown":                         "Рывок ещё не готов",
	"cannot dash while slowed, rooted or stunned": "Рывок недоступен при замедлении, обездвиживании или оглушении",
	"not enough mana for dash":                    "Недостаточно маны для рывка",
	"not enough mana":                             "Недостаточно маны",
	"not enough ordinary cells":                   "Не хватает обычных ячеек",
	"not enough heavy cells":                      "Не хватает тяжёлых ячеек",
	"no injured ally in range":                    "Поблизости нет раненых союзников",
	"this player has already used the fountain":   "Вы уже использовали фонтан",
	"move closer to the fountain":                 "Подойдите ближе к фонтану",
	"connection closed":                           "Соединение закрыто",
	"action queue is full":                        "Очередь действий заполнена",
	"DEBUG  renderer=%s":                          "Графика: %s",
	"FPS %d  frame %.2f ms":                       "FPS %d  кадр %.2f мс",
	"entities P%d E%d projectile%d":               "Герои %d  Враги %d  Снаряды %d",
	"GPU meshes: shared primitives":               "GPU: общие примитивы",
	"draw calls %d (shadow %d)":                   "Отрисовки %d (тени %d)",
	"particles %d/%d  models %d":                  "Частицы %d/%d  Модели %d",
	"shadow map %t  torches %d":                   "Тени %t  Факелы %d",
	"Players":                                     "Игроки", "Create lobby": "Создать лобби", "Lobby list": "Список лобби", "Exit": "Выход", "Player limit": "Лимит игроков", "No open lobbies": "Нет открытых лобби",
	"Join": "Войти", "Full": "Нет мест", "Taken": "Занято", "Leave lobby": "Покинуть лобби",
	"START": "СТАРТ", "Players  %d / %d": "Игроков  %d / %d", "Waiting for the host": "Ждём старта от хоста",
	"Class taken": "Этот класс уже занят", "Lobby unavailable": "Лобби недоступно", "Lobby full": "Нет свободных мест",
	"Return with your original class": "Выберите прежний класс",
}
