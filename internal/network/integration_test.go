package network

import (
	"context"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func waitSnapshot(t *testing.T, client *Client, predicate func(protocol.Snapshot) bool) protocol.Snapshot {
	t.Helper()
	timer := time.NewTimer(6 * time.Second)
	defer timer.Stop()
	for {
		select {
		case snapshot := <-client.Snapshots():
			if predicate(snapshot) {
				return snapshot
			}
		case err := <-client.Errors():
			t.Fatalf("client error: %v", err)
		case <-timer.C:
			t.Fatal("timed out waiting for snapshot")
		}
	}
}

func TestThreeClientsExchangeStateAndReconnect(t *testing.T) {
	server := NewServer("127.0.0.1:0", 42)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()
	defer server.Close()
	connect := func(name string, class protocol.ClassID) *Client {
		connectCtx, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		client, err := Connect(connectCtx, server.Addr(), name, class)
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	lobby, err := Dial(ctx, server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer lobby.Close()
	first := connect("Guardian", protocol.Guardian)
	defer first.Close()
	waitSnapshot(t, first, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	second, err := lobby.Join(ctx, "Ranger", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	third := connect("Cleric", protocol.Cleric)
	for _, client := range []*Client{first, second, third} {
		waitSnapshot(t, client, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	}
	initial := waitSnapshot(t, first, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	var startX float32
	for _, p := range initial.Players {
		if p.ID == first.PlayerID() {
			startX = p.Position.X
		}
	}
	for i := 1; i <= 20; i++ {
		if err := first.SendInput(protocol.Input{Sequence: uint32(i), Move: protocol.Vec2{X: 1}, Aim: protocol.Vec2{Y: 1}}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(35 * time.Millisecond)
	}
	waitSnapshot(t, first, func(s protocol.Snapshot) bool {
		for _, p := range s.Players {
			if p.ID == first.PlayerID() && p.Position.X > startX+.5 {
				return true
			}
		}
		return false
	})
	if err := second.SendAction(protocol.Action{Sequence: 1, Kind: protocol.ActionAbility, Slot: protocol.SlotQ}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, second, func(s protocol.Snapshot) bool {
		for _, p := range s.Players {
			if p.ID == second.PlayerID() {
				cost := config.Classes[protocol.Ranger].Abilities[protocol.SlotQ].Mana
				spent := p.Resources.MaxMana - p.Resources.Mana
				return spent >= 0 && spent <= cost
			}
		}
		return false
	})
	third.Close()
	waitSnapshot(t, first, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	reconnected := connect("Cleric", protocol.Cleric)
	defer reconnected.Close()
	waitSnapshot(t, first, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
}
