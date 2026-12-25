package render

import (
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math/rand/v2"
	"strconv"
	"strings"
)

type seedEditor struct {
	value      string
	focus, all bool
}

func (e *seedEditor) random() {
	for {
		v := strconv.Itoa(10000000 + rand.IntN(990000000))
		if v != e.value {
			*e = seedEditor{value: v}
			return
		}
	}
}

func (e *seedEditor) insert(s string) {
	if e.all {
		e.value = ""
	}
	e.all = false
	e.value += strings.TrimSpace(s)
}
func (e *seedEditor) erase() {
	if e.all {
		e.insert("")
		return
	}
	r := []rune(e.value)
	if len(r) > 0 {
		e.value = string(r[:len(r)-1])
	}
}
func parseSeed(s string) (int64, string) {
	if s == "" {
		return 0, "Enter a seed"
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		if err.(*strconv.NumError).Err == strconv.ErrRange {
			return 0, "Outside int64 range"
		}
		return 0, "Expected a signed integer"
	}
	if n == 0 {
		return 0, "Zero is not allowed"
	}
	return n, ""
}
func (e *seedEditor) field(x, y int32, fixed bool, value string) {
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		e.focus = !fixed && over(x, y, 300, 42)
		e.all = e.focus
	}
	ctrl := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	if fixed {
		e.focus = false
		e.all = false
	}
	if e.focus && !fixed {
		if ctrl && rl.IsKeyPressed(rl.KeyA) {
			e.all = true
		}
		if ctrl && rl.IsKeyPressed(rl.KeyC) {
			rl.SetClipboardText(e.value)
		}
		if ctrl && rl.IsKeyPressed(rl.KeyV) {
			e.insert(rl.GetClipboardText())
		}
		for _, k := range []int32{rl.KeyBackspace, rl.KeyDelete} {
			if rl.IsKeyPressed(k) || rl.IsKeyPressedRepeat(k) {
				e.erase()
			}
		}
		for c := rl.GetCharPressed(); c != 0; c = rl.GetCharPressed() {
			if !ctrl && c >= 32 {
				if e.all {
					e.insert("")
				}
				e.value += string(rune(c))
			}
		}
		value = e.value
	}
	edge := uiBronze
	if e.focus {
		edge = gold
	}
	panel(x, y, 300, 42, edge)
	if e.all {
		rl.DrawRectangle(x+4, y+4, 292, 34, uiBronze)
	}
	rl.BeginScissorMode(x+6, y, 288, 42)
	left := x + min(10, 284-textWidth(value, 20))
	drawText(value, left, y+11, 20, white)
	if e.focus && !e.all {
		rl.DrawRectangle(left+textWidth(value, 20)+2, y+9, 2, 24, gold)
	}
	rl.EndScissorMode()
}
func (m *Menu) effectiveSeedText() string {
	if m.Server.Fixed {
		return strconv.FormatInt(m.Server.Seed, 10)
	}
	return m.seed.value
}

func (m *Menu) createLobby(x, y int32) {
	solo := m.screen == soloScreen
	if !solo {
		if m.limit < 2 || m.limit > 3 {
			m.limit = 3
		}
		drawText(Text("Player limit"), x-246, y-104, 19, mist)
		for i := 2; i <= 3; i++ {
			if button("limit."+strconv.Itoa(i), x-24+int32(i-2)*144, y-115, 132, 40, strconv.Itoa(i), m.limit == i) {
				m.limit = i
			}
		}
	} else {
		centerText(Text("Choose a hero and start immediately"), x, y-102, 18, mist)
	}
	if m.Server.Mode != "" {
		drawText(Text("Seed"), x-246, y-41, 19, mist)
		if m.Server.Fixed && m.Server.Mode == "maze" && m.Server.Seed == protocol.TrainingSeed {
			m.seed.field(x-184, y-52, true, "—")
		} else {
			m.seed.field(x-184, y-52, m.Server.Fixed, m.effectiveSeedText())
		}
		if m.Server.Fixed {
			label := "Server seed"
			if m.Server.Mode == "standard" || m.Server.Mode == "graph" {
				label = "Fixed map"
			}
			centerText(Text(label), x+199, y-39, 14, mist)
		} else if button("seed.random", x+124, y-52, 132, 42, Text("Random"), false) {
			m.seed.random()
		}
		// Read after editing, paste or Random: never submit the previous frame.
		n, err := parseSeed(m.effectiveSeedText())
		if err == "" {
			err = m.roomRequestError(n)
		}
		if m.Server.Fixed && m.Server.Mode == "maze" && m.Server.Seed == protocol.TrainingSeed {
			err = "This seed is reserved for Training"
		}
		if err != "" {
			centerText(Text(err), x, y+4, 18, gold)
		}
		label := Text("Create lobby")
		if solo {
			label = Text("Play solo")
		}
		if action("seed.create", x-132, y+39, 264, 52, label, true, err == "") {
			m.requestRoom(m.limit, n)
		}
	} else if m.LobbyError == "" {
		centerText(Text("Connecting to server"), x, y, 18, mist)
	}
	m.backButton(x, y-30)
}

func (m *Menu) CanCopySeed() bool { return m.Party.HasSeed && !m.Party.Training }
func (m *Menu) copySeed(x, y int32) {
	if !m.CanCopySeed() {
		return
	}
	v := strconv.FormatInt(m.Party.Seed, 10)
	if button("seed.copy", x-215, y, 430, seedButtonHeight, Text("Seed")+"  "+v+"    "+Text("Copy"), false) {
		rl.SetClipboardText(v)
	}
}
func (m *Menu) WaitingSeed() {
	m.copySeed(int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight())-162)
}
