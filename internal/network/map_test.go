package network

import (
	"context"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestMapHandshake(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	s.loadTimeout = time.Second
	s.layout.Rooms[0].Bounds.Max.X++
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	go s.Serve(ctx)
	dial := func() *Lobby {
		l, e := Dial(ctx, s.Addr())
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(l.Close)
		return l
	}
	host, e := Connect(ctx, s.Addr(), "host", protocol.Guardian)
	if e != nil {
		t.Fatal(e)
	}
	defer host.Close()
	if host.Map.Rooms[0].Bounds.Max.X != 9 {
		t.Fatal("local map")
	}
	bad := dial()
	protocol.WriteMessage(bad.stream, protocol.Message{Kind: protocol.MessageList, Hello: &protocol.Hello{Protocol: protocol.Version - 1}})
	if r, e := protocol.ReadMessage(bad.stream); e != nil || r.Kind != protocol.MessageError {
		t.Fatal(r, e)
	}
	enter := func() *Lobby {
		l := dial()
		for {
			_, e := l.Request(ctx, protocol.MessageEnter, "guest", protocol.LobbyInfo{ID: 1}, "")
			if e == nil {
				return l
			}
			if ctx.Err() != nil || e.Error() != "name is already in use" {
				t.Fatal(e)
			}
		}
	}
	hello := func(l *Lobby) *protocol.Welcome {
		r, e := l.Request(ctx, protocol.MessageHello, "guest", protocol.LobbyInfo{}, protocol.Ranger)
		if e != nil {
			t.Fatal(e)
		}
		f, e := protocol.ReadMessage(l.stream)
		if e != nil || f.Kind != protocol.MessageMap {
			t.Fatal(e)
		}
		return r.Welcome
	}
	l := enter()
	m := hello(l)
	host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1})
	snap := waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.Tick > 10 })
	if snap.WaitingHost == 0 || len(snap.Players) != 1 {
		t.Fatal("started early")
	}
	wrong := protocol.Message{Kind: protocol.MessageReady, RunID: m.RunID}
	protocol.WriteMessage(l.stream, wrong)
	if f, e := protocol.ReadMessage(l.stream); e != nil || f.Kind != protocol.MessageMap {
		t.Fatal("retry", e)
	}
	protocol.WriteMessage(l.stream, wrong)
	select {
	case <-l.Done():
	case <-ctx.Done():
		t.Fatal("bad hash retained")
	}
	l = enter()
	hello(l)
	l.Close()
	l = enter()
	hello(l)
	other := dial()
	if _, e := other.Request(ctx, protocol.MessageCreate, "other", protocol.LobbyInfo{Limit: 1}, ""); e != nil {
		t.Fatal(e)
	}
	c, e := other.Join(ctx, "other", protocol.Cleric)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if c.Run.RunID == m.RunID {
		t.Fatal("shared run")
	}
	select {
	case <-l.Done():
	case <-ctx.Done():
		t.Fatal("timeout")
	}
	l = enter()
	load, stop := context.WithCancel(ctx)
	_, e = l.JoinWithInstaller(load, "guest", protocol.Ranger, func(context.Context, protocol.Welcome, *dungeon.Dungeon) error { stop(); return context.Canceled })
	if e == nil {
		t.Fatal("cancel")
	}
	guest, e := enter().Join(ctx, "guest", protocol.Ranger)
	if e != nil {
		t.Fatal(e)
	}
	defer guest.Close()
	if guest.Run.MapHash != host.Run.MapHash {
		t.Fatal("wrong map")
	}
}
