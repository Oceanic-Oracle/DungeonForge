package network

import (
	"context"
	"slices"
	"testing"
	"time"

	"dungeonforge/internal/protocol"
)

func TestPartyLifecycle(t *testing.T) {
	testPartyLifecycle(t, NewServer("127.0.0.1:0", 42), "start", "start_out")
}

func TestRenamedLobby(t *testing.T) {
	server := NewServer("127.0.0.1:0", 42)
	l := &server.layout
	start := l.Rooms[0]
	gate := l.Doors["start_out"]
	delete(l.Doors, gate.ID)
	gate.ID = "portcullis"
	l.Doors[gate.ID] = gate
	start.ID = "shelter"
	start.DoorIDs = []string{gate.ID}
	l.Transitions[0].From = start.ID
	l.Transitions[0].Exit = gate.ID
	for _, r := range l.Rooms {
		slices.Reverse(r.DoorIDs)
	}
	slices.Reverse(l.Rooms)
	testPartyLifecycle(t, server, start.ID, gate.ID)
}

func testPartyLifecycle(t *testing.T, server *Server, startID protocol.RoomID, gateID string) {
	t.Helper()
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	go server.Serve(ctx)
	dial := func() *Lobby {
		l, err := Dial(ctx, server.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		return l
	}
	request := func(l *Lobby, k protocol.MessageKind, name string, info protocol.LobbyInfo) protocol.Message {
		t.Helper()
		r, err := l.Request(ctx, k, name, info, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	join := func(l *Lobby, name string, class protocol.ClassID) *Client {
		t.Helper()
		c, err := l.Join(ctx, name, class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	a, b, c, d := dial(), dial(), dial(), dial()
	for _, limit := range []int{0, 4} {
		if _, err := a.Request(ctx, protocol.MessageCreate, "Host", protocol.LobbyInfo{Limit: limit}, ""); err == nil {
			t.Fatal("invalid limit accepted")
		}
	}
	room := request(a, protocol.MessageCreate, "Host", protocol.LobbyInfo{Limit: 2}).Lobby
	list := request(b, protocol.MessageList, "", protocol.LobbyInfo{}).Lobbies
	if len(list) != 1 || list[0].ID != room.ID || list[0].Count != 1 || list[0].Host != "Host" {
		t.Fatal(list)
	}
	request(b, protocol.MessageEnter, "Guest", room)
	if _, err := c.Request(ctx, protocol.MessageEnter, "Extra", room, ""); err == nil {
		t.Fatal("reservation ignored")
	}
	host := join(a, "Host", protocol.Guardian)
	if _, err := b.Join(ctx, "Guest", protocol.Guardian); err == nil {
		t.Fatal("duplicate class")
	}
	guest := join(b, "Guest", protocol.Ranger)
	second := request(c, protocol.MessageCreate, "Host", protocol.LobbyInfo{Limit: 1}).Lobby
	other := join(c, "Host", protocol.Guardian)
	gate := func(s protocol.Snapshot, closed bool) bool {
		for _, door := range s.Doors {
			if door.ID == gateID {
				return door.Closed == closed
			}
		}
		return false
	}
	first := waitSnapshot(t, guest, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && gate(s, true) })
	if first.WaitingHost != host.PlayerID() || first.Players[0].RoomID != startID {
		t.Fatal("wrong spawn or host")
	}
	start := protocol.Action{Kind: protocol.ActionStart, Sequence: 1}
	if err := guest.SendAction(start); err != nil {
		t.Fatal(err)
	}
	later := waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.Tick > first.Tick+6 })
	if !gate(later, true) {
		t.Fatal("guest opened gate")
	}
	host.Close()
	waitSnapshot(t, guest, func(s protocol.Snapshot) bool { return s.WaitingHost == guest.PlayerID() && gate(s, true) })
	start.Sequence++
	if err := guest.SendAction(start); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, guest, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 && gate(s, false) })
	list = request(d, protocol.MessageList, "", protocol.LobbyInfo{}).Lobbies
	if len(list) != 1 || list[0].ID != second.ID {
		t.Fatal(list)
	}
	if _, err := d.Request(ctx, protocol.MessageEnter, "Extra", room, ""); err == nil {
		t.Fatal("late join")
	}
	waitSnapshot(t, other, func(s protocol.Snapshot) bool {
		return len(s.Players) == 1 && s.WaitingHost == other.PlayerID() && gate(s, true)
	})
}

func TestStartGateCollision(t *testing.T) {
	server := NewServer("", 42)
	reply := server.lobbyRequest(1, protocol.Message{Kind: protocol.MessageCreate, Hello: &protocol.Hello{Protocol: protocol.Version, Name: "Host"}, Lobby: protocol.LobbyInfo{Limit: 3}})
	p := server.rooms[reply.Lobby.ID]
	if p == nil {
		t.Fatal(reply.Error)
	}
	d := p.world.Dungeon
	if pos := d.Move(d.Start, protocol.Vec2{Y: 10}, .4); pos.Y >= 6 || pos.Y < 5 {
		t.Fatal(pos)
	}
	server.leave(1)
	if len(server.rooms) != 0 || len(server.membership) != 0 {
		t.Fatal("empty lobby retained")
	}
}
