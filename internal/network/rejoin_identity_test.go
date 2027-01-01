package network

import (
	"context"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"sync"
	"testing"
	"time"
)

func identityServer(t *testing.T, address string, seed int64) (*Server, func()) {
	t.Helper()
	s := NewServer(address, seed)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Serve(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			s.Close()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("server did not stop")
			}
		})
	}
	t.Cleanup(stop)
	return s, stop
}

func identityLobby(t *testing.T, ctx context.Context, address, name string, class protocol.ClassID) (*Client, protocol.LobbyInfo) {
	t.Helper()
	l, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	r, err := l.Request(ctx, protocol.MessageCreate, name, protocol.LobbyInfo{Limit: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := l.Join(ctx, name, class)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, r.Lobby
}

func TestExpectedRunRejectsReusedLobbyID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	first, stop := identityServer(t, "127.0.0.1:0", 42)
	old, originalLobby := identityLobby(t, ctx, first.Addr(), "Returning", protocol.Ranger)
	address, run := first.Addr(), old.Run.RunID
	old.Close()
	stop()

	// Same literal endpoint, new server process-equivalent state: lobby
	// numbering begins again, but the randomly assigned run ID changes.
	second, _ := identityServer(t, address, 43)
	fresh, newLobby := identityLobby(t, ctx, second.Addr(), "New host", protocol.Guardian)
	if newLobby.ID != originalLobby.ID || fresh.Run.RunID == run {
		t.Fatalf("fixture did not reuse the lobby ID with another run: %v / %v", originalLobby.ID, newLobby.ID)
	}
	l, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// The message already has a RunID field. Old server code ignored it
	// during Enter, thereby admitting the wrong party before the map.
	_ = l.stream.SetDeadline(time.Now().Add(2 * time.Second))
	if err := protocol.WriteMessage(l.stream, protocol.Message{
		Kind: protocol.MessageEnter, RunID: run, Lobby: protocol.LobbyInfo{ID: newLobby.ID},
		Hello: &protocol.Hello{Protocol: protocol.Version, Name: "Returning"},
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := protocol.ReadMessage(l.stream)
	_ = l.stream.SetDeadline(time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Kind != protocol.MessageError {
		t.Fatalf("stale rejoin entered a different run and reserved slot: kind=%s count=%d", reply.Kind, reply.Lobby.Count)
	}
	// Exercise the real automatic re-entry API as well as the raw guard.
	if _, err := l.Reenter(ctx, "Returning", newLobby, run); err == nil {
		t.Fatal("stale automatic rejoin did not report an error")
	}
	// Rejection must not reserve a place or prevent a deliberate fresh join.
	rooms, err := l.Request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
	if err != nil || len(rooms.Lobbies) != 1 || rooms.Lobbies[0].Count != 1 {
		t.Fatal("stale rejoin changed roster", rooms, err)
	}
	if _, err := l.Request(ctx, protocol.MessageEnter, "Returning", newLobby, ""); err != nil {
		t.Fatal("manual new-lobby join rejected", err)
	}
	peer, err := l.Join(ctx, "Returning", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if peer.Run.RunID != fresh.Run.RunID {
		t.Fatal("deliberate new-lobby join reached another run")
	}
	if err := fresh.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, fresh, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 && len(s.Players) == 2 })
	peer.Close()
	waitSnapshot(t, fresh, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	back, err := Dial(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer back.Close()
	if _, err := back.Reenter(ctx, "Returning", newLobby, fresh.Run.RunID); err != nil {
		t.Fatal("genuine same-run rejoin rejected", err)
	}
	returned, err := back.Join(ctx, "Returning", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer returned.Close()
	if returned.Run.RunID != fresh.Run.RunID {
		t.Fatal("genuine rejoin installed a different run")
	}
	waitSnapshot(t, fresh, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
}

// Simulate an older server that accepted Enter without checking the expected
// RunID. The map handshake happens over real QUIC: reject its Welcome before
// the installer or Ready can attach a hero, and reclaim the temporary slot.
func TestReenterWelcomeRejectsWrongRunBeforeInstaller(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, _ := identityServer(t, "127.0.0.1:0", 42)
	host, info := identityLobby(t, ctx, s.Addr(), "Host", protocol.Guardian)
	l, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.Request(ctx, protocol.MessageEnter, "Returning", info, ""); err != nil {
		t.Fatal(err)
	}
	l.expectedRun = host.Run.RunID ^ 1
	if l.expectedRun == 0 {
		l.expectedRun = 2
	}
	installed := false
	if _, err := l.JoinWithInstaller(ctx, "Returning", protocol.Ranger, func(context.Context, protocol.Welcome, *dungeon.Dungeon) error {
		installed = true
		return nil
	}); err == nil || installed {
		t.Fatal("wrong run reached map installer or Ready", err, installed)
	}
	select {
	case <-l.Done():
	case <-time.After(time.Second):
		t.Fatal("wrong-run handshake left transport open")
	}
	browser, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		r, err := browser.Request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Lobbies) == 1 && r.Lobbies[0].Count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("wrong-run handshake retained temporary reservation", r.Lobbies)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestReenterOccupiedSlotRequiresSameRunMarker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, _ := identityServer(t, "127.0.0.1:0", 42)
	host, info := identityLobby(t, ctx, s.Addr(), "Host", protocol.Guardian)
	run := host.Run.RunID
	visitor, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer visitor.Close()
	// One existing name, but a second free slot: only a true same-run
	// re-entry may interpret this rejection as temporarily occupied.
	reply, err := visitor.Reenter(ctx, "Host", info, run)
	if !IsRejoinPending(err) || reply.RunID != run || err.Error() != "name is already in use" {
		t.Fatalf("same-run duplicate-name marker: %v run=%x", err, reply.RunID)
	}
	wrong := run ^ 1
	if wrong == 0 {
		wrong = 2
	}
	reply, err = visitor.Reenter(ctx, "Host", info, wrong)
	if err == nil || IsRejoinPending(err) || reply.RunID != 0 {
		t.Fatalf("wrong run must be a permanent refusal: %v run=%x", err, reply.RunID)
	}
	reply, err = visitor.Request(ctx, protocol.MessageEnter, "Host", info, "")
	if err == nil || IsRejoinPending(err) || reply.RunID != 0 {
		t.Fatalf("manual join must not be a retryable re-entry: %v run=%x", err, reply.RunID)
	}
	// Fill the second slot with a real, independent hero.
	other, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.Request(ctx, protocol.MessageEnter, "Other", info, ""); err != nil {
		t.Fatal(err)
	}
	second, err := other.Join(ctx, "Other", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	reply, err = visitor.Reenter(ctx, "Host", info, run)
	if !IsRejoinPending(err) || reply.RunID != run || err.Error() != "Lobby full" {
		t.Fatalf("same-run full-party marker: %v run=%x", err, reply.RunID)
	}
	rooms, err := visitor.Request(ctx, protocol.MessageList, "", protocol.LobbyInfo{}, "")
	if err != nil || len(rooms.Lobbies) != 1 || rooms.Lobbies[0].Count != 2 {
		t.Fatal("retryable refusals took extra reservations", rooms.Lobbies, err)
	}
}
