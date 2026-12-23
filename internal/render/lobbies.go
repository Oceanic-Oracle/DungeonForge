package render

import (
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (m *Menu) browser(x, y int32) {
	const rows = 5
	last := max(0, (len(m.Lobbies)-1)/rows)
	m.page = min(m.page, last)
	drawText(altarText("LOBBY", "ЛОББИ"), x-252, y-130, 16, gold)
	centerText(altarText("PLAYERS", "ИГРОКИ"), x+78, y-130, 16, gold)
	if last > 0 {
		if button("lobbies.prev", x+136, y-139, 36, 32, "<", false) {
			m.page = max(0, m.page-1)
		}
		centerText(fmt.Sprintf("%d / %d", m.page+1, last+1), x+202, y-130, 15, mist)
		if button("lobbies.next", x+232, y-139, 36, 32, ">", false) {
			m.page = min(last, m.page+1)
		}
	}
	if len(m.Lobbies) == 0 {
		if m.Server.Mode == "" {
			centerText(Text("Connecting to server"), x, y, 19, mist)
		} else {
			centerText(Text("No open lobbies"), x, y-24, 21, bone)
			if action("lobbies.create", x-132, y+20, 264, 44, Text("Create lobby"), true, true) {
				m.screen = createScreen
				if m.seed.value == "" {
					m.seed.random()
				}
			}
		}
	}
	for i, room := range m.Lobbies[m.page*rows : min(len(m.Lobbies), (m.page+1)*rows)] {
		top := y - 96 + int32(i)*46
		rl.DrawRectangle(x-268, top, 536, 40, uiSlate)
		label := fmt.Sprintf("#%d   %s", room.ID, room.Host)
		if room.Started {
			label = fmt.Sprintf("#%d   %s", room.ID, Text("Resume run"))
		}
		if room.Training {
			label = fmt.Sprintf("#%d   %s", room.ID, Text("Training"))
		}
		caption(label, x-116, top+10, 284, 18, bone)
		centerText(fmt.Sprintf("%d / %d", room.Count, room.Limit), x+78, top+10, 18, mist)
		if room.Count >= room.Limit {
			centerText(Text("Full"), x+193, top+10, 17, mist)
		} else if button(fmt.Sprint("join.", room.ID), x+118, top, 150, 40, Text("Join"), false) {
			m.Request = protocol.MessageEnter
			m.Target = protocol.LobbyInfo{ID: room.ID}
		}
	}
	m.backButton(x, y)
}

func (m *Menu) WaitingPanel(s protocol.Snapshot, local protocol.EntityID, start func()) {
	uiWindow("waiting", func() { StartPanel(s, local, start); m.WaitingSeed() })
}

func StartPanel(s protocol.Snapshot, local protocol.EntityID, start func()) {
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight())-114
	rl.DrawRectangle(x-268, y-128, 536, 214, ink)
	names := ""
	for _, member := range s.Players {
		if names != "" {
			names += "   ·   "
		}
		names += member.Name
	}
	caption(names, x, y-85, 508, 17, bone)
	caption(fmt.Sprintf(Text("Players  %d / %d"), len(s.Players), s.LobbyLimit), x, y-115, 480, 19, gold)
	if local == s.WaitingHost {
		if action("waiting.start", x-167, y, 334, 56, Text("START"), true, true) {
			start()
		}
	} else {
		centerText(Text("Waiting for the host"), x, y+17, 22, gold)
	}

}
