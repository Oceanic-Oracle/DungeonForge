package render

import (
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (m *Menu) createLobby(x, y int32) {
	if m.limit == 0 {
		m.limit = protocol.MaxParty
	}
	centerText(Text("Player limit"), x, y-100, 24, gold)
	for i := 1; i <= protocol.MaxParty; i++ {
		if button(x-132+int32(i-1)*92, y-44, 80, 56, fmt.Sprint(i), m.limit == i) {
			m.limit = i
		}
	}
	if button(x-132, y+48, 264, 54, Text("Create lobby"), true) {
		m.Request = protocol.MessageCreate
		m.Target = protocol.LobbyInfo{Limit: m.limit}
	}
	m.backButton(x, y)
}

func (m *Menu) browser(x, y int32) {
	const rows = 5
	last := max(0, (len(m.Lobbies)-1)/rows)
	m.page = min(m.page, last)
	drawText(Text("Lobby list"), x-264, y-130, 22, gold)
	if last > 0 {
		if button(x+136, y-139, 36, 32, "<", false) {
			m.page = max(0, m.page-1)
		}
		centerText(fmt.Sprintf("%d / %d", m.page+1, last+1), x+202, y-130, 15, mist)
		if button(x+232, y-139, 36, 32, ">", false) {
			m.page = min(last, m.page+1)
		}
	}
	if len(m.Lobbies) == 0 {
		centerText(Text("No open lobbies"), x, y+24, 19, mist)
	}
	for i, room := range m.Lobbies[m.page*rows : min(len(m.Lobbies), (m.page+1)*rows)] {
		top := y - 96 + int32(i)*46
		panel(x-268, top, 536, 40, uiBronze)
		label := fmt.Sprintf("#%d   %s", room.ID, room.Host)
		if room.Started {
			label = fmt.Sprintf("#%d   %s", room.ID, Text("Resume run"))
		}
		size := int32(18)
		for size > 12 && textWidth(label, size) > 285 {
			size--
		}
		drawText(label, x-252, top+10, size, white)
		centerText(fmt.Sprintf("%d / %d", room.Count, room.Limit), x+78, top+10, 18, mist)
		if room.Count >= room.Limit {
			centerText(Text("Full"), x+193, top+10, 17, mist)
		} else if button(x+118, top, 150, 40, Text("Join"), false) {
			m.Request = protocol.MessageEnter
			m.Target = protocol.LobbyInfo{ID: room.ID}
		}
	}
	m.backButton(x, y)
}

func StartPanel(s protocol.Snapshot, local protocol.EntityID, start func()) {
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight())-114
	if local == s.WaitingHost {
		if button(x-167, y, 334, 76, "", true) {
			start()
		}
		centerText(Text("START"), x, y+10, 32, gold)
		centerText(fmt.Sprintf(Text("Players  %d / %d"), len(s.Players), s.LobbyLimit), x, y+49, 16, white)
	} else {
		panel(x-167, y, 334, 76, uiBronze)
		centerText(Text("Waiting for the host"), x, y+24, 22, gold)
	}
}
