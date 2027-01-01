package main

import p "dungeonforge/internal/protocol"

// Only presentation state, indexed by the confirmed run which produced the
// write result. A pending save can finish after leaving or joining another
// campaign; it must never label that other campaign's victory. At most the
// six class/difficulty completion keys can produce results in one profile.
type completionPresentation map[uint64]string

func (n completionPresentation) current(run p.Welcome, snapshot p.Snapshot) string {
	if run.RunID == 0 || run.RunID != snapshot.RunID || !snapshot.Victory || snapshot.Defeat || snapshot.Training.Epoch != 0 {
		return ""
	}
	return n[run.RunID]
}
