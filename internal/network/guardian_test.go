package network

import (
	"context"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

func TestGuardianDashCommand(t *testing.T) {
	server := NewServer("127.0.0.1:0", 77)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()
	defer server.Close()
	connectCtx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	client, err := Connect(connectCtx, server.Addr(), "GuardianDash", protocol.Guardian)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	initial := waitSnapshot(t, client, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	var startX float32
	for _, p := range initial.Players {
		startX = p.Position.X
	}
	if err = client.SendInput(protocol.Input{Sequence: 1, Move: protocol.Vec2{X: 1}, Aim: protocol.Vec2{X: 1}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if err = client.SendAction(protocol.Action{Sequence: 1, Kind: protocol.ActionDash}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, client, func(s protocol.Snapshot) bool {
		for _, p := range s.Players {
			if p.ID == client.PlayerID() && p.Position.X > startX+2 {
				spent := p.Resources.MaxMana - p.Resources.Mana
				return spent >= 0 && spent <= config.DashManaCost
			}
		}
		return false
	})
}
