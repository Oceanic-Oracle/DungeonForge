package main

import (
	"context"
	"net"
	"testing"
	"time"

	"dungeonforge/internal/network"
	"dungeonforge/internal/protocol"
)

func TestInProcessHostOccupiedPortAndShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// A previous dedicated server or any unrelated UDP listener may own
	// the preferred port. Never connect into it or spawn a second process.
	blocked, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	h, err := startLocalHostOn(ctx, blocked.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	_, blockedPort, _ := net.SplitHostPort(blocked.LocalAddr().String())
	_, gamePort, _ := net.SplitHostPort(h.Address)
	if blockedPort == gamePort || gamePort == "0" {
		t.Fatal("did not bind an independent OS-assigned host port", h.Address)
	}
	a, err := network.Dial(ctx, h.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	reply, err := a.Request(ctx, protocol.MessageCreate, "Local host", protocol.LobbyInfo{Limit: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := network.Dial(ctx, h.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	list, err := b.Request(ctx, protocol.MessageList, "Second peer", protocol.LobbyInfo{}, "")
	if err != nil || len(list.Lobbies) != 1 || list.Lobbies[0].ID != reply.Lobby.ID || list.Lobbies[0].Endpoint != h.Address {
		t.Fatal("embedded host did not actually serve a second QUIC peer", list, err)
	}
	// The embedded host uses the production discovery slots, not a local
	// test registry. A browser without an explicit primary must see it.
	discovery, err := network.StartDiscovery(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer discovery.Close()
	deadline := time.Now().Add(4 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		rooms, _ := discovery.Lobbies(ctx, "")
		for _, room := range rooms {
			if room.ID == reply.Lobby.ID && room.ServerID == reply.Lobby.ServerID && room.Endpoint == h.Address {
				found = true
				break
			}
		}
		if found {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !found {
		t.Fatal("embedded host did not advertise through real default UDP discovery")
	}
	h.Close()
	rooms, _ := discovery.Lobbies(ctx, "")
	for _, room := range rooms {
		if room.ServerID == reply.Lobby.ServerID {
			t.Fatal("closed embedded host remains discoverable")
		}
	}
	select {
	case <-h.done:
	default:
		t.Fatal("simulation still running after close")
	}
	// Closing the GUI process's lifecycle releases the actual bind, not
	// merely the menu's connection. The preferred unrelated listener stays.
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort("0.0.0.0", gamePort))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := net.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal("embedded game port not released", err)
	}
	fresh.Close()
}

// Exercise the actual embedded-host entry point with three active QUIC
// players, not only waiting lobby browsers. Concurrent shutdown must release
// the game listener and every established client while snapshot senders run.
func TestInProcessHostShutdownWithActiveParty(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	h, err := startLocalHostOn(ctx, "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	classes := []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric}
	clients := make([]*network.Client, 0, len(classes))
	var room protocol.LobbyInfo
	for i, class := range classes {
		lobby, err := network.Dial(ctx, h.Address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(lobby.Close)
		kind, target := protocol.MessageEnter, room
		if i == 0 {
			kind, target = protocol.MessageCreate, protocol.LobbyInfo{Limit: 3, HasSeed: true, Seed: 15}
		}
		reply, err := lobby.Request(ctx, kind, string(class), target, "")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			room = reply.Lobby
		}
		c, err := lobby.Join(ctx, string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		clients = append(clients, c)
	}
	if err := clients[0].SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for _, c := range clients {
	waiting:
		for {
			select {
			case s := <-c.Snapshots():
				if len(s.Players) == 3 && s.WaitingHost == 0 {
					break waiting
				}
			case err := <-c.Errors():
				t.Fatalf("could not start actual party before shutdown: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}

	closed := make(chan struct{}, 2)
	for range 2 {
		go func() { h.Close(); closed <- struct{}{} }()
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for range 2 {
		select {
		case <-closed:
		case <-timer.C:
			t.Fatal("embedded host shutdown blocked while snapshot workers active")
		}
	}
	select {
	case <-h.done:
	default:
		t.Fatal("host shutdown did not finish")
	}
	for _, c := range clients {
		select {
		case <-c.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("active game transport still live after host shutdown")
		}
		select {
		case err := <-c.Errors():
			t.Logf("peer %d got host shutdown: %T %v", c.PlayerID(), err, err)
			if !network.IsHostShutdown(err) {
				t.Errorf("peer %d did not receive explicit host shutdown: %v", c.PlayerID(), err)
			}
		case <-time.After(time.Second):
			t.Errorf("peer %d closed without error notification", c.PlayerID())
		}
	}
	_, port, err := net.SplitHostPort(h.Address)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort("0.0.0.0", port))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := net.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal("active-party shutdown left the UDP game port occupied", err)
	}
	_ = fresh.Close()
}
