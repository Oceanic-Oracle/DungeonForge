package network

import (
	"dungeonforge/internal/protocol"
	"sync"
	"testing"
)

func snapshotQueueForTest(run uint64) *Client {
	return &Client{Run: protocol.Welcome{RunID: run}, snapshots: make(chan protocol.Snapshot, 4)}
}

func TestSnapshotQueueDropsStaleAndDuplicate(t *testing.T) {
	c := snapshotQueueForTest(7)
	type point struct{ epoch, tick uint64 }
	offer := func(epoch, tick uint64) {
		c.offerSnapshot(protocol.Snapshot{RunID: 7, Tick: tick, Training: protocol.TrainingState{Epoch: epoch}})
	}
	offer(1, 8)
	offer(1, 10)
	offer(1, 8)  // late datagram
	offer(1, 10) // duplicate fallback stream frame
	c.offerSnapshot(protocol.Snapshot{RunID: 999, Tick: 999})
	offer(2, 10) // retain the new training epoch even if the clock has not advanced
	offer(1, 11) // do not revive the old session
	offer(2, 12)
	for i, want := range []point{{1, 8}, {1, 10}, {2, 10}, {2, 12}} {
		select {
		case s := <-c.Snapshots():
			if got := (point{s.Training.Epoch, s.Tick}); got != want {
				t.Fatalf("ordered frame %d: got %+v, want %+v", i, got, want)
			}
		default:
			t.Fatal("lost fresh frame")
		}
	}
	if len(c.snapshots) != 0 {
		t.Fatal("delivered a stale frame")
	}
}

func TestSnapshotQueueConcurrentWriters(t *testing.T) {
	c := snapshotQueueForTest(8)
	var wg sync.WaitGroup
	for offset := uint64(0); offset < 2; offset++ {
		wg.Add(1)
		go func(offset uint64) {
			defer wg.Done()
			for i := uint64(1) + offset; i <= 128; i += 2 {
				c.offerSnapshot(protocol.Snapshot{RunID: 8, Tick: i})
			}
		}(offset)
	}
	wg.Wait()
	var latest uint64
	for len(c.snapshots) > 0 {
		s := <-c.Snapshots()
		if s.Tick <= latest {
			t.Fatalf("reversed delivery: %d after %d", s.Tick, latest)
		}
		latest = s.Tick
	}
	if latest != 128 {
		t.Fatalf("latest frame evicted by stale updates: %d", latest)
	}
}
