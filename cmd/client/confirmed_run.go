package main

import (
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// The client thread handles the same authoritative confirmations before
// rendering and when leaving. A buffered terminal snapshot is not just a
// journal update: it can also prove statistics and personal completion.
type confirmedRunObserver struct {
	journal          *upgradeJournalWriter
	saveHistory      func(config.RunRecord, time.Time, bool)
	recordCompletion func(config.Completion)
}

func (o confirmedRunObserver) observeSnapshot(run p.Welcome, s p.Snapshot, now time.Time, forceHistory bool) bool {
	o.journal.observe(run, s)
	record, terminal := config.RunRecordFromSnapshot(run, s)
	if terminal {
		o.saveHistory(record, now, forceHistory)
	}
	if c, ok := config.CompletionFromSnapshot(run, s); ok {
		o.recordCompletion(c)
	}
	return terminal
}

func (o confirmedRunObserver) observeEvent(run p.Welcome, e p.Event) {
	if c, ok := config.CompletionFromEvent(run, e); ok {
		o.recordCompletion(c)
	}
}

// Consume only the bounded number of raw snapshots/events already delivered
// to the client. Never wait for new packets or infer results from a preview,
// an outgoing action, or a disconnect. Allow one immediate attempt to save a
// confirmed terminal record even if its previous retry was deferred.
func (o confirmedRunObserver) drain(run p.Welcome, snapshots <-chan p.Snapshot, events <-chan p.Event, now time.Time) {
	snapshotCount, eventCount := len(snapshots), len(events)
	forceHistory := true
drainSnapshots:
	for remaining := snapshotCount; remaining > 0; remaining-- {
		select {
		case s, ok := <-snapshots:
			if !ok {
				break drainSnapshots
			}
			if o.observeSnapshot(run, s, now, forceHistory) {
				forceHistory = false
			}
		default:
			break drainSnapshots
		}
	}
drainEvents:
	for remaining := eventCount; remaining > 0; remaining-- {
		select {
		case e, ok := <-events:
			if !ok {
				break drainEvents
			}
			o.observeEvent(run, e)
		default:
			break drainEvents
		}
	}
}
