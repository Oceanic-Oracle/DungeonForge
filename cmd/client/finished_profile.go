package main

import (
	"errors"
	"sort"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// A server-confirmed result can arrive just before a disconnect. Keep it on
// the desktop thread independently of the connection until it is durable.
// This queue contains only actual accepted raw snapshots, never UI previews.
type finishedHistoryWriter struct {
	profile string
	known   config.History
	pending config.History
	retryAt time.Time
}

func (w *finishedHistoryWriter) observe(run p.Welcome, s p.Snapshot) {
	r, ok := config.RunRecordFromSnapshot(run, s)
	if ok {
		w.accept(r)
	}
}

// The observer has already validated identity and terminal stats.
func (w *finishedHistoryWriter) accept(r config.RunRecord) {
	if _, ok := w.known[r.RunID]; ok {
		return
	}
	if _, ok := w.pending[r.RunID]; ok {
		return
	}
	if w.pending == nil {
		w.pending = config.History{}
	}
	w.pending[r.RunID] = r
}

func (w *finishedHistoryWriter) flush(now time.Time, force bool) (bool, error) {
	return flushJournalPending(w.pending, &w.retryAt, now, force, func(r config.RunRecord) error { return w.known.Save(w.profile, r) })
}

type finishedCompletionWriter struct {
	profile string
	pending map[p.ClassID]config.Completion
	retryAt time.Time
}

type completionWriteResult struct {
	completion config.Completion
	durable    bool
	err        error
}

// CompletionFromEvent/Snapshot performed the authoritative identity checks; this method defensively accepts only normal keys.
func (w *finishedCompletionWriter) observe(known config.Progression, c config.Completion) {
	if c.RunID == 0 || known.Completed(c.Class) {
		return
	}
	if _, err := p.ParseClass(string(c.Class)); err != nil {
		return
	}
	key := c.Class
	if _, ok := w.pending[key]; ok {
		return
	}
	if w.pending == nil {
		w.pending = map[p.ClassID]config.Completion{}
	}
	w.pending[key] = c
}

func (w *finishedCompletionWriter) flush(known *config.Progression, now time.Time, force bool) []completionWriteResult {
	if len(w.pending) == 0 || !force && now.Before(w.retryAt) {
		return nil
	}
	// Retry independent class/profile markers in stable order so notices and
	// the moment all three markers unlock training are deterministic.
	keys := make([]p.ClassID, 0, len(w.pending))
	for key := range w.pending {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	results := make([]completionWriteResult, 0, len(keys))
	for _, key := range keys {
		c := w.pending[key]
		if known.Completed(c.Class) {
			delete(w.pending, key)
			continue
		}
		next, err := config.RecordCompletion(w.profile, c)
		// A distinct corrupt marker must not erase the good ones returned by
		// RecordCompletion, nor cause a successfully repaired marker to retry.
		known.Guardian = known.Guardian || next.Guardian
		known.Ranger = known.Ranger || next.Ranger
		known.Cleric = known.Cleric || next.Cleric
		durable := next.Completed(c.Class)
		if durable {
			delete(w.pending, key)
		} else if err == nil {
			err = errors.New("completion was not saved")
		}
		results = append(results, completionWriteResult{c, durable, err})
	}
	if len(w.pending) > 0 {
		w.retryAt = now.Add(10 * time.Second)
	} else {
		w.retryAt = time.Time{}
	}
	return results
}
