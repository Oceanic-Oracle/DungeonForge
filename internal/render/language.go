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
	points := []rune("Ёё—–")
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

var englishRooms = map[string]string{"Приют": "Refuge", "Зал костей": "Hall of Bones", "Тихий источник": "Quiet Spring", "Галерея стрел": "Arrow Gallery", "Склеп": "Crypt", "Тронный зал": "Throne Room"}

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
		{" died", " погибает"},
		{" respawned at the checkpoint with full resources", " возрождается с полным запасом ресурсов"},
		{" activated the fountain: level gained and resources restored", " активирует фонтан и получает уровень"},
		{" selected an upgrade", " выбирает улучшение"},
		{" is on cooldown", " перезаряжается"},
	} {
		if name, ok := strings.CutSuffix(s, pair[0]); ok {

			return name + pair[1]
		}
	}
	return s
}

var translations = map[string]string{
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
	"server is full (4 players)":             "На сервере нет свободных мест",
	"name is already in use":                 "Имя уже занято",
	"name must contain 1-24 bytes":           "Длина имени должна быть от 1 до 24 байт",
	"protocol version mismatch":              "Версия протокола не совпадает",
	"%s  %s  Level %d":                       "%s  %s  Ур. %d",
	"HP %.0f / %.0f":                         "Здоровье %.0f / %.0f",
	"Mana %.0f / %.0f":                       "Мана %.0f / %.0f",
	"Ability cells are shown in the hotbar":  "Ячейки показаны на панели умений",
	"DEAD":                                   "ПОГИБ",
	" - enemies: %d":                         " — врагов: %d",
	"F - activate fountain (one full restore + level)": "F — активировать фонтан (полное восстановление и уровень)",
	"YOU DIED": "ВЫ ПОГИБЛИ",
	"The party respawns at its checkpoint after a group wipe.": "После гибели всей группы вы возродитесь на контрольной точке.",
	"DUNGEON COMPLETED": "ПОДЗЕМЕЛЬЕ ПРОЙДЕНО",
	"The group is victorious. Esc opens the exit menu.": "Ваша группа победила! Нажмите Esc, чтобы открыть меню.",
	"%.0f mana":   "%.0f маны",
	"Cells %d/%d": "Ячейки %d/%d",
	"LOCKED":      "ЗАКРЫТО",
	"Dash":        "Рывок",
	"Aegis":       "Эгида",
	"War shout":   "Боевой клич",
	"Bastion":     "Бастион",
	"Power shot":  "Мощный выстрел",
	"Snare":       "Западня",
	"Arrow fan":   "Веер стрел",
	"Heal":        "Исцеление",
	"Cleanse":     "Очищение",
	"Sanctuary":   "Святилище",
	"Dash: unlimited fixed-distance evasive movement. Costs mana and has a cooldown.": "Рывок на фиксированное расстояние. Требует маны и времени на перезарядку.",
	"LEVEL UP - choose one upgrade":                                                    "НОВЫЙ УРОВЕНЬ — выберите улучшение",
	"1  +25 maximum health (does not heal)":                                            "1  +25 к максимуму здоровья (без лечения)",
	"2  +1 maximum ordinary cell and refill it":                                        "2  +1 обычная ячейка с зарядом",
	"2  +20 maximum mana and restore 20 mana":                                          "2  +20 к максимуму маны и восстановление 20 маны",
	"3  Unlock R, or improve its power by 25%":                                         "3  Открыть R или усилить способность на 25%",
	"Room cleared. Cleric ordinary cells restored; health and mana were not restored.": "Комната зачищена. Восстановлены только обычные ячейки клирика.",
	"Dungeon completed — the party is victorious!":                                     "Подземелье пройдено! Группа победила!",
	"Choose an upgrade: 1 health, 2 ordinary cell, 3 unlock/improve R":                 "Улучшение: 1 — здоровье, 2 — ячейка, 3 — способность R",
	"Choose an upgrade: 1 health, 2 maximum mana, 3 unlock/improve R":                  "Улучшение: 1 — здоровье, 2 — мана, 3 — способность R",
	"dead players cannot act":                                                          "После гибели действия недоступны",
	"you are stunned":                                                                  "Вы оглушены",
	"basic attack is on cooldown":                                                      "Атака ещё не готова",
	"dash is on cooldown":                                                              "Рывок ещё не готов",
	"cannot dash while slowed, rooted or stunned":                                      "Рывок недоступен при замедлении, обездвиживании или оглушении",
	"not enough mana for dash":                                                         "Недостаточно маны для рывка",
	"R is locked; choose the third fountain upgrade":                                   "Чтобы открыть R, выберите третье улучшение у фонтана",
	"not enough mana":                                                                  "Недостаточно маны",
	"not enough ordinary cells":                                                        "Не хватает обычных ячеек",
	"not enough heavy cells":                                                           "Не хватает тяжёлых ячеек",
	"no injured ally in range":                                                         "Поблизости нет раненых союзников",
	"only a living player can use the fountain":                                        "Фонтан доступен только живым игрокам",
	"this player has already used the fountain":                                        "Вы уже использовали фонтан",
	"move closer to the fountain":                                                      "Подойдите ближе к фонтану",
	"no upgrade is pending":                                                            "Нет доступных улучшений",
	"connection closed":                                                                "Соединение закрыто",
	"action queue is full":                                                             "Очередь действий заполнена",
	"DEBUG  renderer=%s":                                                               "Графика: %s",
	"FPS %d  frame %.2f ms":                                                            "FPS %d  кадр %.2f мс",
	"entities P%d E%d projectile%d":                                                    "Герои %d  Враги %d  Снаряды %d",
	"GPU meshes: shared primitives":                                                    "GPU: общие примитивы",
	"draw calls %d (shadow %d)":                                                        "Отрисовки %d (тени %d)",
	"particles %d/%d  models %d":                                                       "Частицы %d/%d  Модели %d",
	"shadow map %t  torches 4 max":                                                     "Тени %t  Факелы до 4",
	"Aegis: 60% less damage for you and nearby allies, 4s.":                            "Эгида снижает урон по вам и ближайшим союзникам на 60% на 4 с.",
	"War shout: stun within 5m and force enemies to attack you.":                       "Боевой клич оглушает врагов в радиусе 5 м и заставляет их атаковать вас.",
	"Bastion: stronger group damage reduction, 6s.":                                    "Бастион сильнее снижает урон по группе на 6 с.",
	"Power shot: heavy piercing arrow. Costs 30 mana.":                                 "Мощная стрела пробивает цели насквозь. Расходует 30 маны.",
	"Snare: place a hidden slowing trap under yourself. You can see your traps.":       "Ставит под вами скрытую ловушку, замедляющую врагов. Вы видите свои ловушки.",
	"Arrow fan: seven arrows in a wide cone.":                                          "Выпускает семь стрел широким веером.",
	"Heal: restore 45 HP to the most injured nearby ally.":                             "Восстанавливает 45 здоровья самому раненому союзнику поблизости.",
	"Cleanse: remove slows, nets and stuns; +20% group damage, 4s.":                    "Снимает замедление, сети и оглушение. Повышает урон группы на 20% на 4 с.",
	"Sanctuary: group cleanse and protective shield.":                                  "Снимает отрицательные эффекты с группы и даёт защитный щит.",
	"Players": "Игроки", "Create lobby": "Создать лобби", "Lobby list": "Список лобби", "Exit": "Выход", "Player limit": "Лимит игроков", "No open lobbies": "Нет открытых лобби",
	"Join": "Войти", "Full": "Нет мест", "Taken": "Занято", "Leave lobby": "Покинуть лобби",
	"START": "СТАРТ", "Players  %d / %d": "Игроков  %d / %d", "Waiting for the host": "Ждём старта от хоста",
	"Class taken": "Этот класс уже занят", "Lobby unavailable": "Лобби недоступно", "Lobby full": "Нет свободных мест",
	"Return with your original class": "Выберите прежний класс",
}
