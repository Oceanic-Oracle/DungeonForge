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
