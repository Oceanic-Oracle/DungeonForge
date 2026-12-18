package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestGeneratedFightReconnect(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	s.UseGenerated(true)
	if e := s.Listen(); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go s.Serve(ctx)
	connect := func(class protocol.ClassID) *Client {
		c, e := Connect(ctx, s.Addr(), string(class), class)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(c.Close)
		return c
	}
	host := connect(protocol.Guardian)
	a, b := connect(protocol.Ranger), connect(protocol.Cleric)
	for _, c := range []*Client{host, a, b} {
		if c.Run.Mode != "generated" || c.Run.Fallback || c.Run.RunID != host.Run.RunID || c.Run.MapHash != host.Run.MapHash || len(c.Map.Fountains) != 6 {
			t.Fatal(c.Run)
		}
	}
	other := connect(protocol.Guardian)
	if other.Run.Seed == host.Run.Seed {
		t.Fatal("shared seed")
	}
	host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1})
	var seq uint32
	waitSnapshot(t, b, func(s protocol.Snapshot) bool {
		seq++
		if e := b.SendInput(protocol.Input{Sequence: seq, Move: protocol.Vec2{Y: 1}}); e != nil {
			t.Fatal(e)
		}
		return len(s.Enemies) > 0
	})
	a.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	// Explicitly select the original lobby even if another is open.
	l, e := Dial(ctx, s.Addr())
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if _, e = l.Request(ctx, protocol.MessageEnter, string(protocol.Ranger), protocol.LobbyInfo{ID: 1}, ""); e != nil {
		t.Fatal(e)
	}
	back, e := l.Join(ctx, string(protocol.Ranger), protocol.Ranger)
	if e != nil {
		t.Fatal(e)
	}
	defer back.Close()
	snap := <-back.Snapshots()
	if back.Run.RunID != a.Run.RunID || back.Run.Seed != a.Run.Seed || back.Run.MapHash != a.Run.MapHash || len(snap.Enemies) == 0 || !snap.Rooms[1].Visited {
		t.Fatal("lost fight")
	}
	for _, gate := range snap.Doors {
		if gate.ID == back.Map.Transitions[0].Entry && !gate.Closed {
			t.Fatal("open combat gate")
		}
	}
}
