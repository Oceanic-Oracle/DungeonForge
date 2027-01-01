package render

import (
	"dungeonforge/internal/network"
	"dungeonforge/internal/protocol"
	"fmt"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func (m *Menu) invalidateManualDiscovery() {
	m.manualDiscoveryIssue = ""
	m.manualSearchRevision++
}

func (m *Menu) ManualSearchRevision() uint64 { return m.manualSearchRevision }

func (m *Menu) manualInputMatches(address string) bool {
	if address == "" || address != m.ManualEndpoint {
		return false
	}
	current, err := network.NormalizeAddress(m.manual.value)
	return err == nil && current == address
}

// A background result may arrive after editing, repeating the same search,
// or leaving/reopening the browser. Only the exact current search can set
// the diagnostic beside the address field, independently of other rooms.
func (m *Menu) ApplyManualDiscoveryStatus(generation, revision uint64, address string, unavailable bool) {
	if generation != m.FrontGeneration() || revision != m.manualSearchRevision || !m.BrowserOpen() || !m.manualInputMatches(address) {
		return
	}
	m.manualDiscoveryIssue = ""
	if unavailable {
		m.manualDiscoveryIssue = "Entered server unavailable"
	}
}

func (m *Menu) manualInputEdited(previous string) {
	if m.manual.value != previous {
		m.invalidateManualDiscovery()
	}
}

func (m *Menu) manualDiscoveryCaption() string {
	if m.manualDiscoveryIssue != "" && m.manualInputMatches(m.ManualEndpoint) {
		return m.manualDiscoveryIssue
	}
	return ""
}

func (m *Menu) SetManualAddress(text string) {
	m.invalidateManualDiscovery()
	m.manual.value = strings.TrimSpace(text)
	if m.manual.value == "" {
		m.ManualEndpoint = ""
		return
	}
	if endpoint, err := network.NormalizeAddress(m.manual.value); err == nil {
		m.ManualEndpoint = endpoint
	}
}
func (m *Menu) searchManual() {
	m.invalidateManualDiscovery()
	text := strings.TrimSpace(m.manual.value)
	if text == "" {
		m.ManualEndpoint = ""
		m.manualIssue = ""
		m.DiscoveryRefresh = true
		m.page = 0
		return
	}
	endpoint, err := network.NormalizeAddress(text)
	if err != nil {
		m.manualIssue = "Invalid server address"
		return
	}
	m.manualIssue = ""
	m.ManualEndpoint = endpoint
	m.manual.value = endpoint
	m.manual.focus, m.manual.all = false, false
	m.DiscoveryRefresh = true
	m.page = 0
}
func (m *Menu) canJoinRoom(room protocol.LobbyInfo) bool {
	return room.ID != 0 && room.Count < room.Limit && (!(room.Training || room.Seed == protocol.TrainingSeed) || m.TrainingUnlocked()) && (room.Endpoint != "" || m.Server.Mode != "")
}
func (m *Menu) requestEnter(room protocol.LobbyInfo) {
	if !m.canJoinRoom(room) {
		return
	}
	m.Request = protocol.MessageEnter
	// Preserve the observed endpoint/identity as well as lobby id. The
	// latter is only unique on its own host.
	m.Target = room
}
func (m *Menu) browser(x, y int32) {
	const rows = 4
	// This is an actual address query, not a row invented for the user.
	drawText(Text("Direct address"), x-300, y-154, 17, mist)
	previous := m.manual.value
	m.manual.field(x-160, y-165, false, m.manual.value)
	m.manualInputEdited(previous)
	if m.manual.value == "" && !m.manual.focus {
		drawText(Text("Enter IP or host:port"), x-150, y-153, 16, mist)
	}
	if action("lobbies.search", x+148, y-165, 152, 42, Text("Search address"), false, true) || m.manual.focus && uiKeyPressed(rl.KeyEnter) {
		m.searchManual()
	}
	if m.manualIssue != "" {
		caption(Text(m.manualIssue), x, y-119, 600, 16, gold)
	} else if issue := m.manualDiscoveryCaption(); issue != "" {
		caption(Text(issue), x, y-119, 600, 16, gold)
	} else if m.DiscoveryBusy {
		caption(Text("Finding network lobbies"), x, y-119, 600, 16, mist)
	} else {
		caption(Text("LAN / Radmin"), x, y-119, 600, 16, mist)
	}
	last := max(0, (len(m.Lobbies)-1)/rows)
	m.page = max(0, min(m.page, last))
	drawText(altarText("LOBBY / SERVER", "ЛОББИ / СЕРВЕР"), x-296, y-93, 16, gold)
	centerText(altarText("PLAYERS", "ИГРОКИ"), x+103, y-93, 15, gold)
	if last > 0 {
		if button("lobbies.prev", x+166, y-102, 32, 28, "<", false) {
			m.page = max(0, m.page-1)
		}
		centerText(fmt.Sprintf("%d / %d", m.page+1, last+1), x+233, y-93, 15, mist)
		if button("lobbies.next", x+272, y-102, 32, 28, ">", false) {
			m.page = min(last, m.page+1)
		}
	} else if button("lobbies.refresh", x+172, y-102, 132, 28, Text("Refresh"), false) {
		m.DiscoveryRefresh = true
	}
	if len(m.Lobbies) == 0 {
		message := Text("No lobbies found")
		if m.DiscoveryBusy {
			message = Text("Finding network lobbies")
		}
		centerText(message, x, y-23, 20, bone)
		if m.DiscoveryError != "" {
			caption(Text(m.DiscoveryError), x, y+8, 610, 15, gold)
		}
		if action("lobbies.create", x-160, y+43, 320, 44, Text("Create co-op lobby"), false, true) {
			m.selectFront(createScreen)
		}
	}
	for i, room := range m.Lobbies[m.page*rows : min(len(m.Lobbies), (m.page+1)*rows)] {
		top := y - 70 + int32(i)*49
		rl.DrawRectangle(x-312, top, 624, 44, uiSlate)
		title := fmt.Sprintf("#%d   %s", room.ID, room.Host)
		if room.Started {
			title = fmt.Sprintf("#%d   %s", room.ID, Text("Resume run"))
		}
		if room.Training {
			title = fmt.Sprintf("#%d   %s", room.ID, Text("Training"))
		}
		caption(title, x-119, top+3, 374, 17, bone)
		// Different servers can expose the same numeric party id.
		caption(room.Endpoint, x-119, top+24, 374, 14, mist)
		centerText(fmt.Sprintf("%d / %d", room.Count, room.Limit), x+104, top+13, 18, mist)
		key := fmt.Sprintf("join.%s.%s.%d", room.ServerID, room.Endpoint, room.ID)
		switch {
		case room.Count >= room.Limit:
			centerText(Text("Full"), x+235, top+13, 16, mist)
		case (room.Training || room.Seed == protocol.TrainingSeed) && !m.TrainingUnlocked():
			centerText(Text("Training is locked"), x+235, top+13, 15, mist)
		case m.canJoinRoom(room):
			if button(key, x+164, top+3, 140, 38, Text("Join"), false) {
				m.requestEnter(room)
			}
		}
	}
	m.backButton(x, y)
}

func (m *Menu) WaitingPanel(s protocol.Snapshot, local protocol.EntityID, start func()) {
	uiWindow("waiting", func() { StartPanel(s, local, start); m.WaitingSeed() })
}

func StartPanel(s protocol.Snapshot, local protocol.EntityID, start func()) {
	x, y := int32(rl.GetScreenWidth()/2), int32(rl.GetScreenHeight())-114
	// In the menu client, this path is never used for solo/training.
	// Keep any legacy/fixture rendering incapable of asking for START
	// even if a single-player waiting snapshot is shown explicitly.
	if s.LobbyLimit == 1 {
		panel(x-168, y, 336, 56, uiBronze)
		centerText(Text("Starting the dungeon"), x, y+17, 21, gold)
		return
	}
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
