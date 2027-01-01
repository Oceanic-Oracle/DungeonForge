package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestServeCancellationClosesActiveAndReusesEndpoint(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	address := s.Addr()
	defer s.Close()
	serveCtx, stop := context.WithCancel(context.Background())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- s.Serve(serveCtx) }()
	// This is independent of Serve's context: client closure must come
	// from the actual QUIC shutdown, not from cancelling its dial context.
	clientCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	c, err := Connect(clientCtx, address, "Local", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 })
	s.mu.RLock()
	serverPeer := s.clients[c.PlayerID()]
	s.mu.RUnlock()
	if serverPeer == nil {
		t.Fatal("active peer not registered")
	}
	stop() // no direct Close until after Serve has finished
	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve context shutdown did not finish")
	}
	select {
	case <-serverPeer.snapshotDone:
	default:
		t.Fatal("Serve shutdown retained snapshot sender")
	}
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Serve shutdown did not notify active peer")
	}
	select {
	case err := <-c.Errors():
		if !IsHostShutdown(err) {
			t.Fatal("Serve cancellation did not send explicit host shutdown", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Serve cancellation did not report close reason")
	}
	// The dedicated server's literal endpoint is available to a fresh
	// server instance immediately, even while the old client object exists.
	fresh := NewServer(address, 43)
	defer fresh.Close()
	if err := fresh.Listen(); err != nil {
		t.Fatal("old listener still owns endpoint", err)
	}
	s.Close()
}

func TestCloseRacingServeStartupReturns(t *testing.T) {
	// Call Serve without a separate Listen; whichever starts first, the
	// closed instance cannot reopen its transport or start a zombie ticker.
	for i := 0; i < 10; i++ {
		s := NewServer("127.0.0.1:0", 42)
		ended := make(chan error, 1)
		go func() { ended <- s.Serve(context.Background()) }()
		s.Close()
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
			t.Fatal("Serve kept running after startup/Close race")
		}
		// Closed Server instances are intentionally one-way. NewServer
		// owns the next lifecycle and an independently bound listener.
		if err := s.Listen(); err == nil {
			t.Fatal("closed server reopened its listener")
		}
	}
}
