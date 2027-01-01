package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestSendActionAlreadyClosed(t *testing.T) {
	c := &Client{Run: protocol.Welcome{RunID: 1}, outgoing: make(chan protocol.Message, 64), done: make(chan struct{})}
	close(c.done)
	for i := 1; i <= 32; i++ {
		if err := c.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: uint32(i)}); err == nil {
			t.Fatal("action queued on a closed connection")
		}
	}
	if len(c.outgoing) != 0 {
		t.Fatal("closed connection retained actions")
	}
}

// Use real QUIC handshake and command delivery. A deliberately tiny server
// queue and a paused simulation clock model a transient full queue without
// racing hundreds of messages against a live tick or touching world state.
func actionDeliveryFixture(t *testing.T) (*Server, context.Context, *Client, *serverClient, func(*Client, func(*party))) {
	t.Helper()
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(false)
	s.commands = make(chan command, 1)
	_, ctx, connect, pause := partyTestClock(t, s, false)
	host := connect(protocol.Ranger)
	initial := waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		return len(s.Players) == 1 && s.WaitingHost == host.PlayerID()
	})
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.Tick > initial.Tick })
	s.mu.RLock()
	serverPeer := s.clients[host.PlayerID()]
	s.mu.RUnlock()
	if serverPeer == nil {
		t.Fatal("missing connected server peer")
	}
	return s, ctx, host, serverPeer, pause
}

func fillInputQueueAndSendStart(t *testing.T, s *Server, host *Client, serverPeer *serverClient) {
	t.Helper()
	if len(s.commands) != 0 {
		t.Fatal("unexpected queued commands before fixture")
	}
	s.commands <- command{kind: commandInput, id: host.PlayerID(), input: protocol.Input{Sequence: 1}}
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	// Confirm that the reliable frame has reached the server's ordinary
	// admission path while the queue is still full. Leave the clock
	// paused for two ticks' duration so that path has time to enqueue.
	deadline := time.Now().Add(time.Second)
	for {
		serverPeer.actionMu.Lock()
		accepted := len(serverPeer.actions) > 0
		serverPeer.actionMu.Unlock()
		if accepted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reliable frame never arrived")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(2 * time.Second / protocol.TickRate)
	if len(s.commands) != 1 {
		t.Fatal("queue stopped being full before the clock resumed")
	}
}

func TestReliableActionSurvivesFullInputQueue(t *testing.T) {
	s, _, host, serverPeer, pause := actionDeliveryFixture(t)
	pause(host, func(_ *party) {
		fillInputQueueAndSendStart(t, s, host, serverPeer)
	})
	started := waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 })
	if len(started.Players) != 1 {
		t.Fatal("wrong lobby after reliable Start", started.Players)
	}
}

func TestBlockedReliableActionCancelsOnDisconnect(t *testing.T) {
	s, ctx, host, serverPeer, pause := actionDeliveryFixture(t)
	pause(host, func(_ *party) {
		fillInputQueueAndSendStart(t, s, host, serverPeer)
		host.Close()
		select {
		case <-serverPeer.done:
		case <-time.After(time.Second):
			t.Fatal("server reader stayed blocked after transport closed")
		}
		// Still paused; the only queued item must be the fixture input.
		if len(s.commands) != 1 {
			t.Fatal("queue changed while disconnected")
		}
	})
	browser, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		reply, err := browser.Request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(reply.Lobbies) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("disconnected waiting host retained a lobby")
		}
		time.Sleep(25 * time.Millisecond)
	}
}
