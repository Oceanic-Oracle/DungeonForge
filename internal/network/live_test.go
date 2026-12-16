package network

import (
	"context"
	"os"
	"testing"
	"time"

	"dungeonforge/internal/protocol"
)

// Opt-in smoke test for the deployed binary. Does not reserve a place.
func TestLiveLobbyList(t *testing.T) {
	addr := os.Getenv("DUNGEONFORGE_TEST_SERVER")
	if addr == "" {
		t.Skip("no live server configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := Dial(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	msg, err := l.Request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
	if err != nil || msg.Kind != protocol.MessageLobbies {
		t.Fatalf("list: %v %v", msg.Kind, err)
	}
	t.Logf("open lobbies: %d", len(msg.Lobbies))
}
