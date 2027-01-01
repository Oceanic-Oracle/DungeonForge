package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"slices"
	"time"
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
	soloScreen
	statisticsScreen
)

type Menu struct {
	screen                     menuScreen
	focus                      int
	inventory, direct, confirm bool
	Retry, RetryAvailable      bool
	InventoryBlocked           bool
	upgrades                   bool
	Lobbies                    []protocol.LobbyInfo
	DiscoveryBusy              bool
	DiscoveryError             string
	DiscoveryRefresh           bool
	ManualEndpoint             string
	manual                     seedEditor
	manualIssue                string
	manualDiscoveryIssue       string
	manualSearchRevision       uint64
	frontGeneration            uint64
	Progression                config.Progression
	History                    config.History
	HistoryReadProblem         bool
	HistorySaveProblem         bool
	CompletionSaveProblem      bool
	UpgradeJournal             config.UpgradeJournal
	SkillJournal               config.SkillJournal
	SkillJournalReadProblem    bool
	SkillJournalSaveProblem    bool
	journalSkills              bool
	JournalReadProblem         bool
	JournalSaveProblem         bool
	journalOpen                bool
	journalRarity              string
	journalPage                int
	statsClass                 protocol.ClassID
	runPage                    int
	historySelected            uint64
	historyBuild               historyBuildView
	historyCopied              uint64
	historyCopyUntil           time.Time
	historyOpen                bool
	bindings                   bindingPanel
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
	trainingSkillPage          int
	trainingSkillDetail        protocol.SkillID
	trainingReset              bool
	trainingPassive            protocol.Passive
	trainingClass              protocol.ClassID
	Settings                   config.ClientSettings
	ForcedShadows3D            *bool // a launch override, never written to the profile
	Selected                   protocol.ClassID
	Resume, Quit               bool
	Warning                    string
	options                    bool
	drag                       displaySlider
	soundOptions               bool
	soundDrag                  int
	audio                      *gameAudio
	muted                      bool
	skillSelection             slotSelection
	historyPage                int
	showRelics                 bool
	showLedger                 bool
	relicDrag                  protocol.Relic
	focusRelic                 protocol.Relic
	relicSlot                  int // one-based, zero while choosing
	relicPending, RunEnded     bool
	relicError                 string
	relicPage                  int
	selectedRelic              protocol.Relic
	previewRelic               protocol.Relic
	dismantlingRelic           bool // previewRelic indicates which item is being confirmed
	relicRevision              uint32
}

func (m *Menu) InSettings() bool { return m.options }
func (m *Menu) AtHome() bool     { return m.screen == homeScreen && m.Party.ID == 0 }
func (m *Menu) BrowserOpen() bool {
	return m.screen == lobbyListScreen && m.Party.ID == 0 && m.Request == ""
}
func (m *Menu) FrontGeneration() uint64 { return m.frontGeneration }
func (m *Menu) TrainingUnlocked() bool  { return m.Progression.TrainingUnlocked(m.Settings.Admin) }
func (m *Menu) NeedsServer() bool {
	if m.Request != "" || m.Party.ID != 0 {
		return true
	}
	// The multi-endpoint browser scans independently. An unreachable
	// local host must never prevent finding or entering a Radmin lobby.
	return m.screen == soloScreen || m.screen == createScreen || m.screen == trainingScreen && m.TrainingUnlocked()
}
func (m *Menu) Home() {
	m.historyBuild = historyBuildView{}
	m.ResetOverlay()
	m.frontGeneration++
	m.screen = homeScreen
	m.LobbyError = ""
	m.Request = ""
	m.Target = protocol.LobbyInfo{}
	m.Party = protocol.LobbyInfo{}
	m.Selected = ""
	m.Server = protocol.LobbySettings{}
	m.page = 0
	m.Retry = false
	m.seed.focus, m.seed.all = false, false
	m.manual.focus, m.manual.all = false, false
}

// A confirmed leave has no party. Training returns to the main menu;
// solo/co-op can adjust the same seed, and browsing refreshes its list.
func (m *Menu) LeftParty() {
	if m.screen == trainingScreen {
		m.Home()
		return
	}
	m.frontGeneration++
	m.Party = protocol.LobbyInfo{}
	m.Target = protocol.LobbyInfo{}
	m.Request = ""
	m.Selected = ""
	m.LobbyError = ""
	if m.screen == lobbyListScreen {
		m.Server = protocol.LobbySettings{}
		m.DiscoveryRefresh = true
	}
}

func (m *Menu) selectFront(screen menuScreen) {
	m.historyBuild = historyBuildView{}
	m.frontGeneration++
	m.screen = screen
	m.Server = protocol.LobbySettings{}
	m.LobbyError = ""
	m.Request = ""
	m.Target = protocol.LobbyInfo{}
	m.page = 0
	m.seed.focus, m.seed.all = false, false
	if (screen == soloScreen || screen == createScreen) && m.seed.value == "" {
		m.seed.random()
	}
	if screen == lobbyListScreen {
		m.invalidateManualDiscovery()
		m.DiscoveryRefresh = true
		m.DiscoveryBusy = true
		m.DiscoveryError = ""
		m.Lobbies = nil
	}
}

// A front menu never belongs to the world overlay stack. Discard its
// cached closing texture exactly when the first actual game frame appears.
func (m *Menu) EnterGameplay() { motion.reset() }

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
	if loading == "" && m.Request == protocol.MessageCreate && m.Party.ID == 0 {
		switch m.screen {
		case trainingScreen:
			loading = Text("Preparing training")
		case soloScreen:
			loading = Text("Preparing solo game")
		case createScreen:
			loading = Text("Creating lobby")
		}
	}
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
		var messages []string
		if m.LobbyError != "" {
			messages = append(messages, Text(m.LobbyError))
		}
		if m.HistorySaveProblem || m.CompletionSaveProblem {
			messages = append(messages, altarText("Profile save failed; retrying", "Ошибка записи профиля; повторяем"))
		}
		if len(messages) != 0 {
			width := min(w/2-48, int32(420))
			center := w * 3 / 4
			height := int32(42 + (len(messages)-1)*22)
			top := h - 66 - height
			panel(center-width/2, top, width, height, uiBronze)
			for i, message := range messages {
				caption(message, center, top+12+int32(i)*22, width-20, 18, gold)
			}
		}
		const size = 20
		drawText(config.GameVersion, w-24-textWidth(config.GameVersion, size), h-20-size, size, mist)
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
		if m.Party.ID == 0 && !m.AtHome() {
			if m.RetryAvailable && action("loading.retry", x-120, y+66, 240, 44, altarText("Retry", "Повторить"), true, true) {
				m.Retry = true
			}
			m.backButton(x, y)
		}
		return
	}
	switch {
	case m.Party.ID != 0:
		title := Text("CHOOSE YOUR HERO")
		if m.Party.Training {
			title = Text("TRAINING / CHOOSE HERO")
		} else if m.Party.Limit == 1 {
			title = Text("SOLO / CHOOSE HERO")
		}
		heading(title, x, y-246)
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
			class := config.Classes[id]
			if !m.Party.Training && m.Party.Limit == 1 {
				class = config.SoloClass(id)
			}
			damage := fmt.Sprintf("%.0f", class.AttackDamage)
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
			m.Request = protocol.MessageLeave
		}
	case m.screen == statisticsScreen:
		m.statistics(x, y)
		return
	case m.screen == lobbyListScreen:
		heading(altarText("Find lobby", "Найти лобби"), x, y-218)
		m.browser(x, y)
	case m.screen == createScreen:
		heading(Text("Create co-op lobby"), x, y-218)
		m.createLobby(x, y)
	case m.screen == soloScreen:
		heading(Text("Solo game"), x, y-218)
		m.createLobby(x, y)
	case m.screen == trainingScreen:
		heading(Text("Training"), x, y-182)
		reason := m.trainingReason()
		if m.tryTraining() {
			centerText(Text("Joining the party"), x, y, 20, bone)
			return
		}
		if m.LobbyError != "" {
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
	return m.Request == protocol.MessageCreate
}
func (m *Menu) trainingReason() string {
	switch {
	case !m.TrainingUnlocked():
		return fmt.Sprintf(Text("Finish the maze with every class (%d/3)"), m.Progression.Count())
	case m.Server.Mode == "":
		return Text("Connecting to server")
	case m.Server.Mode != "maze":
		return altarText("Training requires a maze server", "Для полигона нужен сервер в режиме maze")
	case m.Server.Fixed && m.Server.Seed != protocol.TrainingSeed:
		return altarText("Server uses a different fixed seed", "На сервере закреплён другой сид")
	}
	return ""
}
func (m *Menu) roomRequestError(seed int64) string {
	if seed == protocol.TrainingSeed {
		if m.screen != trainingScreen {
			return "This seed is reserved for Training"
		}
		if !m.TrainingUnlocked() {
			return "Training is locked"
		}
	}
	if m.screen == trainingScreen && seed != protocol.TrainingSeed {
		return "This seed is reserved for Training"
	}
	return ""
}
func (m *Menu) requestRoom(limit int, seed int64) {
	if err := m.roomRequestError(seed); err != "" {
		m.Request = ""
		m.LobbyError = err
		return
	}
	m.Request = protocol.MessageCreate
	if m.screen == soloScreen || m.screen == trainingScreen {
		limit = 1
	}
	if m.screen == createScreen {
		limit = max(2, min(3, limit))
	}
	m.Target = protocol.LobbyInfo{Limit: limit, HasSeed: true, Seed: seed, Training: m.screen == trainingScreen}
}

type homeItem struct {
	label   string
	screen  menuScreen
	enabled bool
}

func (m *Menu) homeItems() []homeItem {
	training := Text("Training")
	if !m.TrainingUnlocked() {
		training = fmt.Sprintf(Text("Training (%d/3)"), m.Progression.Count())
	}
	return []homeItem{
		{Text("Solo game"), soloScreen, true},
		{Text("Create co-op lobby"), createScreen, true},
		{altarText("Find lobby", "Найти лобби"), lobbyListScreen, true},
		{training, trainingScreen, m.TrainingUnlocked()},
		{altarText("Statistics", "Статистика"), statisticsScreen, true},
		{Text("Settings"), homeScreen, true},
		{altarText("Exit", "Выйти"), homeScreen, true},
	}
}
func (m *Menu) pickHome(i int) {
	items := m.homeItems()
	if i < 0 || i >= len(items) || !items[i].enabled {
		return
	}
	switch i {
	case 0, 1, 2, 3, 4:
		m.selectFront(items[i].screen)
	case 5:
		m.options = true
	case 6:
		m.Quit = true
	}
}
func (m *Menu) mainMenu(x, y int32) {
	size := min(int32(54), x/5)
	crest := rl.Vector2{X: float32(x), Y: float32(y - 217)}
	rl.DrawPolyLinesEx(crest, 4, 24, 0, 2, uiBronze)
	rl.DrawRectangle(x-2, y-240, 4, 39, gold)
	rl.DrawRectangle(x-12, y-226, 24, 3, gold)
	rl.DrawPoly(rl.Vector2{X: crest.X, Y: crest.Y + 14}, 4, 4, 0, gold)
	centerText("DUNGEONFORGE", x, y-186, size, bone)
	ornament(x, y-112, 145)
	items := m.homeItems()
	m.focus = max(0, min(len(items)-1, m.focus))
	step := func(dir int) {
		for range len(items) {
			m.focus = (m.focus + dir + len(items)) % len(items)
			if items[m.focus].enabled {
				return
			}
		}
	}
	if uiKeyPressed(rl.KeyDown) {
		step(1)
		if m.audio != nil {
			m.audio.ui(hoverCue, motion.now)
		}
	}
	if uiKeyPressed(rl.KeyUp) {
		step(-1)
		if m.audio != nil {
			m.audio.ui(hoverCue, motion.now)
		}
	}
	picked := -1
	for i, item := range items {
		top := y - 88 + int32(i)*min(int32(50), (y+28)/6)
		if clicked := action(fmt.Sprint("home.", i), x-148, top, 296, 44, item.label, i == m.focus, item.enabled); picked < 0 && (clicked || item.enabled && i == m.focus && uiKeyPressed(rl.KeyEnter)) {
			picked = i
		}
	}
	if picked >= 0 && uiKeyPressed(rl.KeyEnter) && m.audio != nil {
		m.audio.ui(clickCue, motion.now)
	}
	m.pickHome(picked)
}

func (m *Menu) backButton(x, y int32) {
	if button("front.back", x-120, y+148, 240, 42, Text("Back"), false) || uiKeyPressed(rl.KeyEscape) {
		m.Home()
	}
}

const saturationY = -54

func (m *Menu) controls(game bool, x, y, width int32) {
	if m.soundOptions {
		m.soundControls(game, x, y, width)
		return
	}
	if m.bindings.open {
		m.drawBindings(game)
		return
	}
	heading(Text("SETTINGS"), x, y-250)
	panel(x-width/2, y-195, width, 420, uiBronze)
	m.displayModes(x, y-152)
	drawText(altarText("INTERFACE", "ИНТЕРФЕЙС"), x-226, y+1, 16, gold)
	s := &m.Settings
	pair := func(id string, dy int32, title, a, b string, value bool) bool {
		drawText(title, x-222, y+dy+8, 18, white)
		if button(id+".yes", x-50, y+dy, 135, 34, a, value) {
			return true
		}
		if button(id+".no", x+91, y+dy, 135, 34, b, !value) {
			return false
		}
		return value
	}
	m.worldGraphicsControls(x, y-110)
	m.displaySlider(saturationSlider, x, y+saturationY)
	m.displaySlider(fpsSlider, x, y-20)
	if uiFont.Texture.ID == 0 {
		drawText("Cyrillic font unavailable", x-222, y+30, 18, mist)
	} else if pair("settings.language", 22, Text("Language"), "Русский", "English", s.Language == "ru") {
		s.Language = "ru"
	} else {
		s.Language = "en"
	}
	s.Debug = pair("settings.debug", 62, Text("Performance"), Text("Show"), Text("Hide"), s.Debug)
	s.ReducedMotion = pair("settings.motion", 102, altarText("Reduce motion", "Меньше движения"), altarText("On", "Вкл."), altarText("Off", "Выкл."), s.ReducedMotion)
	hint := Text("Changes are saved automatically")
	if game {
		hint = Text("Online game  /  The world keeps moving")
	}
	if m.Warning != "" {
		hint = Text(m.Warning)
	}
	caption(hint, x, y+145, width-16, 16, mist)
	if action("settings.bindings", x-226, y+168, 172, 42, Text("Key bindings"), false, true) {
		m.bindings.show()
	}
	if action("settings.sound", x-46, y+168, 128, 42, altarText("Audio", "Звук"), false, true) {
		m.soundOptions = true
	}
	if action("settings.back", x+90, y+168, 136, 42, Text("Back"), true, true) || !game && uiKeyPressed(rl.KeyEscape) {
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
