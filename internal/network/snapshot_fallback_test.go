package network

import (
	"bytes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"math/rand"
	"strings"
	"testing"
)

func TestOversizedSnapshotFallsBackToReliableStream(t *testing.T) {
	// This deliberately synthetic high-entropy frame probes the transport
	// size boundary, not the current encounter balance. Do not step the
	// world with this many temporary projectiles.
	s, _, connect, pause := mazeClock(t)
	host := connect(protocol.Ranger)
	initial := waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		return len(s.Players) == 1
	})
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.Tick > initial.Tick })
	const projectiles = 6000
	var largeTick uint64
	pause(host, func(room *party) {
		w := room.world
		w.Step(config.FixedDelta) // ensure the injected frame's tick is fresh
		original := w.Projectiles
		defer func() { w.Projectiles = original }()
		w.Projectiles = make(map[protocol.EntityID]*simulation.Projectile, projectiles)
		rng := rand.New(rand.NewSource(42))
		vec := func() protocol.Vec2 {
			return protocol.Vec2{X: 100*rng.Float32() - 50, Y: 100*rng.Float32() - 50}
		}
		for i := 1; i <= projectiles; i++ {
			id := protocol.EntityID(10000 + i)
			w.Projectiles[id] = &simulation.Projectile{
				ID: id, Kind: protocol.Arrow, OwnerID: host.PlayerID(),
				Position: vec(), Velocity: vec(), SpawnPosition: vec(),
				Height: rng.Float32(), Radius: rng.Float32(), Life: rng.Float32(),
			}
		}
		personal := personalSnapshot(room.snapshot(), host.PlayerID())
		if len(personal.Projectiles) != projectiles {
			t.Fatal("fixture does not reach wire snapshot", len(personal.Projectiles))
		}
		if packets, err := protocol.EncodeSnapshotPackets(personal); err == nil || !strings.Contains(err.Error(), "snapshot requires") {
			t.Fatalf("fixture must exceed datagram fragment limit, packets=%d err=%v", len(packets), err)
		}
		var frame bytes.Buffer
		if err := protocol.WriteMessage(&frame, protocol.Message{Kind: protocol.MessageSnapshot, Snapshot: &personal}); err != nil {
			t.Fatal("fixture must fit the normal reliable frame", err)
		}
		t.Logf("synthetic oversized frame: %d projectiles, %d reliable bytes", projectiles, frame.Len())
		largeTick = personal.Tick
		// Actual server broadcast -> QUIC reliable reader -> client queue.
		s.broadcastSnapshot(room)
		received := waitSnapshot(t, host, func(s protocol.Snapshot) bool {
			return s.Tick == largeTick && len(s.Projectiles) == projectiles
		})
		if received.RunID != host.Run.RunID {
			t.Fatal("large frame reached wrong run", received.RunID)
		}
	})
	// The usual next datagram frame should still advance this client.
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		return s.Tick > largeTick && len(s.Projectiles) == 0
	})
}

func TestFallbackSlotKeepsNewestAndReliableEvents(t *testing.T) {
	c := &serverClient{
		reliable:         make(chan protocol.Message, 2),
		snapshotFallback: make(chan *protocol.Snapshot, 1),
		done:             make(chan struct{}),
	}
	c.reliable <- protocol.Message{Kind: protocol.MessageEvent, Event: &protocol.Event{Tick: 1}}
	c.reliable <- protocol.Message{Kind: protocol.MessageEvent, Event: &protocol.Event{Tick: 2}}
	for tick := uint64(1); tick <= 128; tick++ {
		c.offerFallbackSnapshot(&protocol.Snapshot{RunID: 7, Tick: tick})
	}
	for tick := uint64(1); tick <= 2; tick++ {
		message, ok := c.nextReliable()
		if !ok || message.Kind != protocol.MessageEvent || message.Event.Tick != tick {
			t.Fatal("snapshot displaced a reliable event or reversed event order")
		}
	}
	message, ok := c.nextReliable()
	if !ok || message.Kind != protocol.MessageSnapshot || message.Snapshot.Tick != 128 || len(c.snapshotFallback) != 0 {
		t.Fatal("fallback mailbox did not retain exactly the latest frame")
	}
	c.offerFallbackSnapshot(&protocol.Snapshot{RunID: 7, Tick: 130})
	c.afterSentDatagram(&protocol.Snapshot{RunID: 7, Tick: 132})
	if len(c.snapshotFallback) != 0 {
		t.Fatal("old fallback retained after normal UDP frame")
	}
	c.offerFallbackSnapshot(&protocol.Snapshot{RunID: 7, Tick: 134})
	c.afterSentDatagram(&protocol.Snapshot{RunID: 7, Tick: 136, Victory: true})
	message, ok = c.nextReliable()
	if !ok || !message.Snapshot.Victory || message.Snapshot.Tick != 136 {
		t.Fatal("terminal frame lost while returning to datagram delivery")
	}
	close(c.done)
	if _, ok := c.nextReliable(); ok {
		t.Fatal("closed stream retained active writer")
	}
}

func TestOutboundSnapshotSlotKeepsNewest(t *testing.T) {
	c := &serverClient{snapshotOutbound: make(chan snapshotDelivery, 1), done: make(chan struct{})}
	for tick := uint64(1); tick <= 128; tick++ {
		c.offerSnapshotDelivery(snapshotDelivery{
			snapshot: &protocol.Snapshot{RunID: 7, Tick: tick, Victory: tick == 128},
			packets:  [][]byte{{byte(tick)}},
		})
	}
	frame := <-c.snapshotOutbound
	if frame.snapshot.Tick != 128 || !frame.snapshot.Victory || len(frame.packets) != 1 || frame.packets[0][0] != 128 {
		t.Fatal("snapshot mailbox retained stale state or lost terminal frame")
	}
	if len(c.snapshotOutbound) != 0 {
		t.Fatal("outbound queue retained more than latest frame")
	}
	close(c.done)
	c.offerSnapshotDelivery(frame)
	if len(c.snapshotOutbound) != 0 {
		t.Fatal("closed peer retained new outbound frames")
	}
}
