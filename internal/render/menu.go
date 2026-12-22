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
	p := rl.GetMousePosition()
	return p.X >= float32(x) && p.X < float32(x+w) && p.Y >= float32(y) && p.Y < float32(y+h)
}
func button(x, y, w, h int32, label string, active bool) bool {
	hot := over(x, y, w, h)
	edge, fg := uiBronze, white
	if hot || active {
		edge, fg = gold, gold
	}
	panel(x, y, w, h, edge)
	if hot || active {
		rl.DrawRectangle(x+1, y+1, w-2, h-2, color.RGBA{215, 168, 88, 36})
		rl.DrawRectangle(x, y, 3, h, gold)
	}
	centerText(label, x+w/2, y+h/2-9, 18, fg)
	return hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)
}

// The title screen uses only primitives so it can appear before loading models.
func backdrop(w, h int32) {
	rl.ClearBackground(ink)
	rl.DrawRectangleGradientV(0, 0, w, h, color.RGBA{7, 14, 30, 255}, color.RGBA{66, 120, 136, 255})
	t := rl.GetTime()
	for i := int32(1); i <= 140; i++ {
		x, y := (i*i*113+53*i)%w, (i*137)%(h*2/3)
		rl.DrawCircle(x, y, 1, color.RGBA{220, 230, 212, uint8(115 + 90*math.Sin(t+float64(i)))})
	}
	mx, my := w*5/6, h/4
	for i := int32(4); i > 0; i-- {
		rl.DrawCircle(mx, my, float32(h)/12+float32(i*12), color.RGBA{153, 219, 229, 12})
	}
	rl.DrawCircle(mx, my, float32(h)/12, color.RGBA{175, 207, 207, 255})
	for layer, c := range []color.RGBA{{33, 64, 80, 255}, {20, 39, 55, 255}, {10, 22, 35, 255}} {
		for x := int32(0); x < w; x += 3 {
			u := float64(x)/float64(h) + float64(layer)*7
			y := int32(float64(h) * (.55 + .14*float64(layer) + .09*math.Sin(u*8) + .035*math.Sin(u*29) + .009*math.Sin(u*110)))
			rl.DrawRectangle(x, y, 3, h-y, c)
		}
	}
	for _, side := range []int32{1, -1} {
		for i := int32(0); i < 5; i++ {
			x := w/2 + side*(w*40/100+i*44-88)
			y := h * (33 + (i*7)%23) / 100
			rl.DrawRectangle(x-21, y, 42, h-y, ink)
			for j := int32(-2); j <= 2; j++ {
				rl.DrawRectangle(x+j*10-4, y-10, 8, 12, ink)
			}
			for j := int32(0); j < 3; j++ {
				rl.DrawRectangle(x-2, y+19+j*35, 4, 11, uiBronze)
			}
		}
	}
}

type menuScreen uint8

const (
	homeScreen menuScreen = iota
	lobbyListScreen
	createScreen
)

type Menu struct {
	screen         menuScreen
	Lobbies        []protocol.LobbyInfo
	Party          protocol.LobbyInfo
	Request        protocol.MessageKind
	Target         protocol.LobbyInfo
	LobbyError     string
	Leave          bool
	page, limit    int
	Server         protocol.LobbySettings
	seed           seedEditor
	TrainingOpen   bool
	trainingPage   int
	trainingPassive protocol.Passive
	trainingClass protocol.ClassID
	Settings       config.ClientSettings
	Selected       protocol.ClassID
	Resume, Quit   bool
	Warning        string
	options, drag  bool
	skillSelection slotSelection
	historyPage    int
	showRelics     bool
	reserveKind    protocol.Relic
	relicPage      int
	selectedRelic  protocol.Relic
	previewRelic   protocol.Relic
	relicRevision  uint32
}

func (m *Menu) InSettings() bool { return m.options }
func (m *Menu) AtHome() bool     { return m.screen == homeScreen && m.Party.ID == 0 }
func (m *Menu) NeedsServer() bool {
	return m.screen == createScreen || m.screen == lobbyListScreen || m.Request != "" || m.Party.ID != 0
}
func (m *Menu) Home() {
	m.screen = homeScreen
	m.LobbyError = ""
	m.Request = ""
	m.page = 0
}

func (m *Menu) Front(loading string) {
	rl.BeginDrawing()
	m.drawFront(loading)
	finishFrame()
}

const (
	heroTop          = -112
	heroHeight       = 196
	heroCopyTop      = 99
	heroBackTop      = 148
	seedButtonHeight = 34
)

func (m *Menu) drawFront(loading string) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	backdrop(max(w, 1), max(h, 2))
	x, y := w/2, h/2
	centerText("DUNGEONFORGE", x, y-244, 48, gold)
	rl.DrawRectangle(x-205, y-180, 410, 1, uiBronze)
	rl.DrawPoly(rl.Vector2{X: float32(x), Y: float32(y - 180)}, 4, 7, 0, gold)
	if m.options {
		m.controls(false, x, y, 520)
	} else if loading != "" {
		centerText(loading, x, y-32, 20, white)
		rl.DrawRectangle(x-180, y+26, 360, 3, uiBronze)
		rl.DrawRectangle(x-180+int32(140*(1+math.Sin(rl.GetTime()*3))), y+25, 80, 5, gold)
		if m.Party.ID == 0 && !m.AtHome() && m.Request == "" {
			m.backButton(x, y)
		}
	} else if m.Party.ID == 0 {
		switch m.screen {
		case lobbyListScreen:
			m.browser(x, y)
		case createScreen:
			m.createLobby(x, y)
		default:
			m.mainMenu(x, y)
		}
	} else {
		m.copySeed(x, y+heroCopyTop)
		centerText(Text("CHOOSE YOUR HERO"), x, y-148, 20, mist)
		for i, id := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
			bx := x - 340 + int32(i)*232
			c := classColor(id)
			taken := slices.Contains(m.Party.Taken, id)
			hot := !taken && over(bx, y+heroTop, 216, heroHeight)
			if hot {
				c = gold
			}
			panel(bx, y+heroTop, 216, heroHeight, c)
			rl.DrawCircle(bx+108, y-62, 36, ink)
			spellIcon(bx+108, y-62, id, 0, classColor(id))
			centerText(Text(config.Classes[id].Name), bx+108, y-16, 24, white)
			centerText([]string{Text("Melee  /  Shields"), Text("Ranged  /  Traps"), Text("Healing  /  Support")}[i], bx+108, y+18, 16, mist)
			if taken {
				rl.DrawRectangle(bx+1, y+heroTop+1, 214, heroHeight-2, color.RGBA{8, 12, 22, 154})
				centerText(Text("Taken"), bx+108, y+52, 16, mist)
			} else {
				centerText(Text("SELECT"), bx+108, y+52, 16, c)
			}
			if hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				m.Selected = id
			}
		}
		if button(x-100, y+heroBackTop, 200, 40, Text("Back"), false) || rl.IsKeyPressed(rl.KeyEscape) {
			m.Request = protocol.MessageLeave
		}
	}
	if loading == "" && !m.options {
		if m.LobbyError != "" {
			centerText(Text(m.LobbyError), x, y+210, 17, gold)
		} else if m.NeedsServer() {
			centerText(Text("Connected"), x, y+210, 16, mist)
		}
	}
}
func (m *Menu) mainMenu(x, y int32) {
	if button(x-165, y-116, 330, 56, Text("Lobby list"), false) {
		m.screen = lobbyListScreen
	}
	if button(x-165, y-46, 330, 56, Text("Create lobby"), false) {
		m.Server = protocol.LobbySettings{}
		m.seed.random()
		m.screen = createScreen
	}
	if button(x-165, y+24, 330, 56, Text("Settings"), false) {
		m.options = true
	}
	if button(x-165, y+94, 330, 56, Text("Exit"), false) {
		m.Quit = true
	}
}

func (m *Menu) backButton(x, y int32) {
	if button(x-120, y+148, 240, 42, Text("Back"), false) || rl.IsKeyPressed(rl.KeyEscape) {
		m.Home()
	}
}
func (m *Menu) Overlay(p protocol.PlayerState, send func(protocol.Action)) {
	rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), color.RGBA{3, 7, 15, 175})
	cx, cy := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight()/2)
	width := min(960, 2*cx-24)
	settingsWidth := min(520, width-308)
	left := cx - width/2
	if a := p.Awakening; a != nil && a.Current.ID != "" {
		panel(left, cy-258, width, 48, gold)
		rewardLine(altarText("Passive", "Пассивка")+"   /   "+passiveTitle(a.Current), cx, cy-255, width-16, 18, gold)
		rewardLine(passiveDescription(a.Current), cx, cy-233, width-16, 16, white)
	}
	m.copySeed(cx, cy+213)
	m.controls(true, left+settingsWidth/2, cy-32, settingsWidth)
	m.drawSkillPanel(p, left+settingsWidth+12, cy-204, width-settingsWidth-12, send)
}
func (m *Menu) controls(game bool, x, y, width int32) {
	panel(x-width/2, y-172, width, 408, uiBronze)
	centerText(Text("SETTINGS"), x, y-146, 28, gold)
	s := &m.Settings
	pair := func(dy int32, title, a, b string, value bool) bool {
		drawText(title, x-222, y+dy+10, 18, white)
		if button(x-50, y+dy, 132, 38, a, value) {
			return true
		}
		if button(x+88, y+dy, 132, 38, b, !value) {
			return false
		}
		return value
	}
	if pair(-112, Text("Graphics"), "3D", Text("Voxel"), s.Renderer == "3d") {
		s.Renderer = "3d"
	} else {
		s.Renderer = "voxel"
	}
	s.Fullscreen = pair(-69, Text("Display"), Text("Fullscreen"), Text("Windowed"), s.Fullscreen)
	s.Debug = pair(-26, Text("Performance"), Text("Show"), Text("Hide"), s.Debug)
	if uiFont.Texture.ID == 0 {
		drawText("Cyrillic font unavailable", x-222, y+27, 18, mist)
	} else if pair(17, Text("Language"), "Русский", "English", s.Language == "ru") {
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
	hint := Text("Changes are saved automatically")
	if game {
		hint = Text("Online game  /  The world keeps moving")
	}
	if m.Warning != "" {
		hint = Text(m.Warning)
	}
	centerText(hint, x, y+117, 16, mist)
	label := Text("Back")
	if game {
		label = Text("Resume")
	}
	if button(x-220, y+158, 212, 48, label, true) || (!game && rl.IsKeyPressed(rl.KeyEscape)) {
		m.options = false
		m.Resume = game
	}
	if game {
		m.Leave = button(x+8, y+158, 212, 48, Text("Leave lobby"), false)
	} else {
		m.Quit = button(x+8, y+158, 212, 48, Text("Exit game"), false)
	}
}
