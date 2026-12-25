package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"slices"
)

var (
	gold     = color.RGBA{232, 191, 119, 255}
	uiBronze = color.RGBA{137, 110, 76, 255}
	uiSlate  = color.RGBA{30, 44, 61, 255}
	ink      = color.RGBA{10, 16, 27, 249}
	mist     = color.RGBA{166, 189, 201, 255}
)

func centerText(s string, x, y, size int32, c color.RGBA) {
	drawText(s, x-textWidth(s, size)/2, y, size, c)
}
func panel(x, y, w, h int32, edge color.RGBA) {
	rl.DrawRectangle(x-2, y+3, w+4, h, color.RGBA{0, 0, 0, 100})
	rl.DrawRectangleGradientV(x, y, w, h, uiSlate, ink)
	rl.DrawRectangleLines(x, y, w, h, edge)
}
func over(x, y, w, h int32) bool {
	if motion.unfocused {
		return false
	}
	p := rl.GetMousePosition()
	return p.X >= float32(x) && p.X < float32(x+w) && p.Y >= float32(y) && p.Y < float32(y+h)
}
func button(id string, x, y, w, h int32, label string, active bool) bool {
	hot := over(x, y, w, h)
	s := buttonStyle(id, hot, active)
	u := max(s.active, s.hover)
	edge, fg := uiMix(uiBronze, gold, u), uiMix(white, gold, u)
	rl.DrawRectangle(x, y, w, h, rgb(0x202934))
	rl.DrawRectangle(x, y+h-2, w, 2, edge)
	if u > 0 {
		rl.DrawRectangle(x+1, y+1, w-2, h-2, rl.Fade(gold, .14*u))
		rl.DrawRectangle(x, y, 3, h, rl.Fade(gold, u))
	}
	if s.active > 0 {
		span := int32(float32(w-6) * s.active)
		rl.DrawRectangle(x+(w-span)/2, y+h-3, span, 3, gold)
	}
	s.gleam(x, y, w, h)
	caption(label, x+w/2, y+h/2-9, w-8, 18, fg)
	return hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}

type menuScreen uint8

const (
	homeScreen menuScreen = iota
	lobbyListScreen
	createScreen
	trainingScreen
)

type Menu struct {
	screen                     menuScreen
	focus                      int
	inventory, direct, confirm bool
	Retry, RetryAvailable      bool
	InventoryBlocked           bool
	upgrades                   bool
	Lobbies                    []protocol.LobbyInfo
	Party                      protocol.LobbyInfo
	Request                    protocol.MessageKind
	Target                     protocol.LobbyInfo
	LobbyError                 string
	Leave                      bool
	page, limit                int
	Server                     protocol.LobbySettings
	seed                       seedEditor
	TrainingOpen               bool
	trainingPage               int
	trainingReset              bool
	trainingPassive            protocol.Passive
	trainingClass              protocol.ClassID
	Settings                   config.ClientSettings
	Selected                   protocol.ClassID
	Resume, Quit               bool
	Warning                    string
	options, drag              bool
	skillSelection             slotSelection
	historyPage                int
	showRelics                 bool
	focusRelic                 protocol.Relic
	relicSlot                  int // one-based, zero while choosing
	relicPending, RunEnded     bool
	relicError                 string
	relicPage                  int
	selectedRelic              protocol.Relic
	previewRelic               protocol.Relic
	relicRevision              uint32
}

func (m *Menu) InSettings() bool { return m.options }
func (m *Menu) AtHome() bool     { return m.screen == homeScreen && m.Party.ID == 0 }
func (m *Menu) NeedsServer() bool {
	return m.screen == trainingScreen || m.screen == createScreen || m.screen == lobbyListScreen || m.Request != "" || m.Party.ID != 0
}
func (m *Menu) Home() {
	m.ResetOverlay()
	m.screen = homeScreen
	m.LobbyError = ""
	m.Request = ""
	m.page = 0
	m.Retry = false
	m.seed.focus = false
	m.seed.all = false
}

func (m *Menu) Front(loading string) {
	rl.BeginDrawing()
	m.drawFront(loading)
	finishFrame()
}

const (
	heroTop          = -195
	heroHeight       = 286
	heroCopyTop      = 99
	heroBackTop      = 148
	seedButtonHeight = 34
)

func (m *Menu) drawFront(loading string) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	backdrop(max(w, 1), max(h, 2))
	id := fmt.Sprint("front.", m.screen)
	switch {
	case m.options:
		id = "settings"
	case loading != "":
		id = "loading"
	case m.Party.ID != 0:
		id = "classes"
	}
	uiWindow(id, func() { m.frontContents(loading, w, h) })
}

func (m *Menu) frontContents(loading string, w, h int32) {
	x, y := w/2, h/2
	if m.AtHome() && !m.options && loading == "" {
		m.mainMenu(w/4, y)
		return
	}
	rl.DrawRectangle(0, 0, w, h, rl.Fade(ink, .84))
	if m.options {
		m.controls(false, x, y, 540)
		return
	}
	if loading != "" {
		caption(loading, x, y-40, min(w-60, 680), 23, bone)
		rl.DrawRectangle(x-180, y+20, 360, 3, uiBronze)
		offset := int32(0)
		if !motion.reduced {
			offset = int32(140 * math.Sin(rl.GetTime()*3))
		}
		rl.DrawRectangle(x-40+offset, y+19, 80, 5, gold)
		if m.Party.ID == 0 && !m.AtHome() && m.Request == "" {
			if m.RetryAvailable && action("loading.retry", x-120, y+66, 240, 44, altarText("Retry", "Повторить"), true, true) {
				m.Retry = true
			}
			m.backButton(x, y)
		}
		return
	}
	switch {
	case m.Party.ID != 0:
		heading(Text("CHOOSE YOUR HERO"), x, y-246)
		m.copySeed(x, y+heroCopyTop)
		for i, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
			bx := x - 340 + int32(i)*232
			taken := slices.Contains(m.Party.Taken, id)
			key := "hero." + string(id)
			lift := motion.lift(key)
			top := y + heroTop - lift
			hot := !taken && over(bx, top, 216, heroHeight+lift)
			buttonStyle(key, hot, false)
			rl.DrawRectangleGradientV(bx, top, 216, heroHeight+lift, uiSlate, ink)
			heroEmblem(bx+108, top+42, id)
			centerText(Text(config.Classes[id].Name), bx+108, top+80, 24, bone)
			centerText([]string{Text("Melee  /  Shields"), Text("Ranged  /  Traps"), Text("Healing  /  Support")}[i], bx+108, top+110, 16, mist)
			damage := fmt.Sprintf("%.0f", config.Classes[id].AttackDamage)
			if id == protocol.Guardian {
				c := config.SwordChain
				damage = fmt.Sprintf("%.0f / %.0f / %.0f", c[0].Damage, c[1].Damage, c[2].Damage)
			}
			caption([]string{altarText("Sword", "Удар мечом"), altarText("Arrow", "Выстрел"), altarText("Light bolt", "Сгусток света")}[i]+"  ·  "+damage, bx+108, top+136, 206, 17, gold)
			for j, skill := range [][]protocol.SkillID{{protocol.Cleave, protocol.Aegis, protocol.Shout, protocol.Avatar}, {protocol.PowerShot, protocol.Snare, protocol.Rain, protocol.Hunters}, {protocol.Heal, protocol.HolyFire, protocol.Wave, protocol.Sanctuary}}[i] {
				centerText(Text(config.Classes[id].Abilities[skill].Name), bx+108, top+163+int32(j)*19, 16, bone)
			}
			label := Text("SELECT")
			if taken {
				rl.DrawRectangle(bx, top, 216, heroHeight, rl.Fade(ink, .56))
				label = Text("Taken")
			}
			action("class."+string(id), bx, top+246, 216, 40+lift, label, hot, !taken)
			if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				m.Selected = id
				return
			}
		}
		if action("class.back", x-100, y+heroBackTop, 200, 40, Text("Back"), false, true) || uiKeyPressed(rl.KeyEscape) {
			if m.screen == trainingScreen {
				m.screen = homeScreen
			}
			m.Request = protocol.MessageLeave
		}
	case m.screen == lobbyListScreen:
		heading(altarText("Find lobby", "Найти лобби"), x, y-218)
		m.browser(x, y)
	case m.screen == createScreen:
		heading(Text("Create lobby"), x, y-218)
		m.createLobby(x, y)
	case m.screen == trainingScreen:
		heading(Text("Training"), x, y-182)
		reason := m.trainingReason()
		if m.tryTraining() {
			centerText(Text("Joining the party"), x, y, 20, bone)
			return
		}
		if reason == "" {
			reason = Text(m.LobbyError)
		}
		caption(reason, x, y-58, 680, 20, bone)
		if (m.Server.Mode != "" || m.LobbyError != "") && action("training.retry", x-152, y+16, 304, 46, altarText("Reconnect", "Переподключиться"), true, true) {
			m.Retry = true
		}
		m.backButton(x, y)
		return
	}
	if m.LobbyError != "" {
		caption(Text(m.LobbyError), x, y+211, 730, 17, gold)
	} else if m.Server.Mode != "" {
		centerText(Text("Connected"), x, y+211, 16, mist)
	}
}
func (m *Menu) tryTraining() bool {
	if m.trainingReason() != "" || m.LobbyError != "" || m.Request != "" {
		return false
	}
	m.requestRoom(1, protocol.TrainingSeed)
	return true
}
func (m *Menu) trainingReason() string {
	switch {
	case m.Server.Mode == "":
		return Text("Connecting to server")
	case m.Server.Mode != "maze":
		return altarText("Training requires a maze server", "Для полигона нужен сервер в режиме maze")
	case m.Server.Fixed && m.Server.Seed != protocol.TrainingSeed:
		return altarText("Server uses a different fixed seed", "На сервере закреплён другой сид")
	}
	return ""
}
func (m *Menu) requestRoom(limit int, seed int64) {
	m.Request = protocol.MessageCreate
	m.Target = protocol.LobbyInfo{Limit: limit, HasSeed: true, Seed: seed}
}
func (m *Menu) mainMenu(x, y int32) {
	size := min(int32(54), x/5)
	// A blade and a bronze diamond form the title crest.
	crest := rl.Vector2{X: float32(x), Y: float32(y - 217)}
	rl.DrawPolyLinesEx(crest, 4, 24, 0, 2, uiBronze)
	rl.DrawRectangle(x-2, y-240, 4, 39, gold)
	rl.DrawRectangle(x-12, y-226, 24, 3, gold)
	rl.DrawPoly(rl.Vector2{X: crest.X, Y: crest.Y + 14}, 4, 4, 0, gold)
	centerText("DUNGEONFORGE", x, y-186, size, bone)
	ornament(x, y-112, 145)
	labels := []string{Text("Create lobby"), altarText("Find lobby", "Найти лобби"), Text("Training"), Text("Settings"), altarText("Exit", "Выйти")}
	if uiKeyPressed(rl.KeyDown) {
		m.focus = (m.focus + 1) % len(labels)
	}
	if uiKeyPressed(rl.KeyUp) {
		m.focus = (m.focus + len(labels) - 1) % len(labels)
	}
	picked := -1
	for i, label := range labels {
		top := y - 80 + int32(i)*54
		if clicked := action(fmt.Sprint("home.", i), x-148, top, 296, 46, label, i == m.focus, true); picked < 0 && (clicked || i == m.focus && uiKeyPressed(rl.KeyEnter)) {
			picked = i
		}
	}
	switch picked {
	case 0, 1, 2:
		m.Server = protocol.LobbySettings{}
		m.screen = []menuScreen{createScreen, lobbyListScreen, trainingScreen}[picked]
		if picked == 0 && m.seed.value == "" {
			m.seed.random()
		}
	case 3:
		m.options = true
	case 4:
		m.Quit = true
	}
}

func (m *Menu) backButton(x, y int32) {
	if button("front.back", x-120, y+148, 240, 42, Text("Back"), false) || uiKeyPressed(rl.KeyEscape) {
		m.Home()
	}
}
func (m *Menu) controls(game bool, x, y, width int32) {
	heading(Text("SETTINGS"), x, y-237)
	rl.DrawRectangle(x-width/2, y-184, width, 404, ink)
	drawText(altarText("DISPLAY", "ЭКРАН"), x-222, y-163, 16, gold)
	drawText(altarText("INTERFACE", "ИНТЕРФЕЙС"), x-222, y-4, 16, gold)
	s := &m.Settings
	pair := func(id string, dy int32, title, a, b string, value bool) bool {
		drawText(title, x-222, y+dy+10, 18, white)
		if button(id+".yes", x-50, y+dy, 132, 38, a, value) {
			return true
		}
		if button(id+".no", x+88, y+dy, 132, 38, b, !value) {
			return false
		}
		return value
	}
	if pair("settings.graphics", -134, Text("Graphics"), "3D", Text("Voxel"), s.Renderer == "3d") {
		s.Renderer = "3d"
	} else {
		s.Renderer = "voxel"
	}
	s.Fullscreen = pair("settings.display", -91, Text("Display"), Text("Fullscreen"), Text("Windowed"), s.Fullscreen)
	s.Debug = pair("settings.debug", -48, Text("Performance"), Text("Show"), Text("Hide"), s.Debug)
	if uiFont.Texture.ID == 0 {
		drawText("Cyrillic font unavailable", x-222, y+27, 18, mist)
	} else if pair("settings.language", 20, Text("Language"), "Русский", "English", s.Language == "ru") {
		s.Language = "ru"
	} else {
		s.Language = "en"
	}
	drawText(fmt.Sprintf(Text("FPS limit   %d"), s.FPS), x-222, y+72, 18, white)
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && over(x-58, y+60, 286, 40) {
		m.drag = true
	}
	if !rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		m.drag = false
	}
	if m.drag {
		s.FPS = 30 + int(math.Round(210*min(1, max(0, (float64(rl.GetMouseX()-x+50))/270))))
	}
	length := int32(s.FPS-30) * 270 / 210
	rl.DrawRectangle(x-50, y+79, 270, 4, uiBronze)
	rl.DrawRectangle(x-50, y+79, length, 4, gold)
	rl.DrawPoly(rl.Vector2{X: float32(x - 50 + length), Y: float32(y + 81)}, 4, 10, 0, gold)
	s.ReducedMotion = pair("settings.motion", 101, altarText("Reduce motion", "Меньше движения"), altarText("On", "Вкл."), altarText("Off", "Выкл."), s.ReducedMotion)
	hint := Text("Changes are saved automatically")
	if game {
		hint = Text("Online game  /  The world keeps moving")
	}
	if m.Warning != "" {
		hint = Text(m.Warning)
	}
	caption(hint, x, y+145, width-16, 16, mist)
	if action("settings.back", x-132, y+168, 264, 42, Text("Back"), true, true) || !game && uiKeyPressed(rl.KeyEscape) {
		m.Back()
	}

}

// AssetError is deliberately a terminal screen rather than a loading spinner.
func (m *Menu) AssetError(detail string) {
	rl.BeginDrawing()
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	backdrop(max(w, 1), max(h, 2))
	caption(altarText("Character models could not be loaded", "Не удалось загрузить модели персонажей"), w/2, h/2-78, w-48, 26, bone)
	caption(detail, w/2, h/2-24, w-48, 20, gold)
	caption(altarText("Extract the entire archive and run PLAY-LOCAL.cmd.", "Распакуй архив целиком и запусти PLAY-LOCAL.cmd."), w/2, h/2+16, w-48, 20, bone)
	if action("assets.quit", w/2-110, h/2+82, 220, 40, altarText("Exit", "Выход"), true, true) || rl.IsKeyPressed(rl.KeyEscape) {
		m.Quit = true
	}
	finishFrame()
}
