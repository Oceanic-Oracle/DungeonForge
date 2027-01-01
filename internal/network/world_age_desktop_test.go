package network

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Opt-in desktop-only fixture: two real clients create/start a genuine public
// co-op maze and finish their opening draft. A test control stops the server
// simulation clock for a measured interval while keeping QUIC open. No
// generated/forged snapshots, game rule changes or production pause API.
func TestWorldAgeDesktopFixture(t *testing.T) {
	path := os.Getenv("DUNGEONFORGE_WORLD_AGE_FIXTURE")
	if path == "" {
		t.Skip("manual world-age desktop fixture")
	}
	const name = "AgeProbe"
	server := NewServer("127.0.0.1:0", 15)
	server.UseMaze(false)
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	go server.acceptLoop(ctx)
	pause := make(chan chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second / p.TickRate)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case resume := <-pause:
				select {
				case <-resume:
				case <-ctx.Done():
					return
				}
			case <-ticker.C:
				server.processCommands(ctx)
				for _, room := range server.rooms {
					room.world.Step(config.FixedDelta)
					server.broadcastEvents(room)
					if room.world.Tick%p.SnapshotEvery == 0 {
						server.broadcastSnapshot(room)
					}
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	l, err := Dial(ctx, server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Request(ctx, p.MessageCreate, "ClockHost", p.LobbyInfo{Limit: 2}, ""); err != nil {
		t.Fatal(err)
	}
	host, err := l.Join(ctx, "ClockHost", p.Guardian)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	meta, err := json.Marshal(struct {
		Address, Name string
		RunID         uint64
	}{server.Addr(), name, host.Run.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, meta, 0600); err != nil {
		t.Fatal(err)
	}
	wait := func(pred func(p.Snapshot) bool) p.Snapshot {
		for {
			select {
			case s := <-host.Snapshots():
				if pred(s) {
					return s
				}
			case err := <-host.Errors():
				t.Fatal(err)
			case <-ctx.Done():
				t.Fatal("desktop fixture timeout")
			}
		}
	}
	wait(func(s p.Snapshot) bool {
		for _, h := range s.Players {
			if h.Name == name && h.Class == p.Ranger {
				return true
			}
		}
		return false
	})
	if err = host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	s := wait(func(s p.Snapshot) bool { return s.WaitingHost == 0 })
	for _, h := range s.Players {
		if h.ID == host.PlayerID() {
			if err = host.SendAction(p.Action{Kind: p.ActionUpgrade, Sequence: 2, OfferToken: h.Offer.Token, Choice: 1, Slot: p.SlotQ}); err != nil {
				t.Fatal(err)
			}
		}
	}
	wait(func(s p.Snapshot) bool {
		if len(s.Players) != 2 {
			return false
		}
		for _, h := range s.Players {
			if h.Skills[p.SlotQ] == "" || h.Offer.Token != 0 {
				return false
			}
		}
		return true
	})
	if err = os.WriteFile(path+".ready", []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	waitFile := func(suffix string) {
		for {
			if _, err := os.Stat(path + suffix); err == nil {
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
				t.Fatal("control timed out", suffix)
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
	waitFile(".pause")
	resume := make(chan struct{})
	select {
	case pause <- resume:
	case <-ctx.Done():
		t.Fatal("clock unavailable")
	}
	pausedAt := time.Now()
	if err = os.WriteFile(path+".paused", []byte("clock paused"), 0600); err != nil {
		t.Fatal(err)
	}
	waitFile(".resume")
	close(resume)
	t.Logf("actual server tick loop paused for %s; QUIC remained open", time.Since(pausedAt).Round(time.Millisecond))
	if err = os.WriteFile(path+".resumed", []byte("clock resumed"), 0600); err != nil {
		t.Fatal(err)
	}
	waitFile(".done")
}
