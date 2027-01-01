package main

import (
	"errors"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// The journal lives on the client thread. It sees only authoritative raw
// snapshots, before interpolation or UI previews. Failed writes are retained
// independently of the connection and retried even after leaving a run.
type upgradeJournalWriter struct {
	profile      string
	known        config.UpgradeJournal
	pending      config.UpgradeJournal
	retryAt      time.Time
	skillKnown   config.SkillJournal
	skillPending config.SkillJournal
	skillRetryAt time.Time
}

func (j *upgradeJournalWriter) observe(run p.Welcome, s p.Snapshot) {
	for _, e := range config.JournalEntriesFromSnapshot(run, s) {
		if _, ok := j.known[e.Key]; ok {
			continue
		}
		if _, ok := j.pending[e.Key]; ok {
			continue
		}
		if j.pending == nil {
			j.pending = config.UpgradeJournal{}
		}
		j.pending[e.Key] = e
	}
	for _, e := range config.SkillJournalEntriesFromSnapshot(run, s) {
		if _, ok := j.skillKnown[e.Key]; ok {
			continue
		}
		if _, ok := j.skillPending[e.Key]; ok {
			continue
		}
		if j.skillPending == nil {
			j.skillPending = config.SkillJournal{}
		}
		j.skillPending[e.Key] = e
	}
}

// The bounded channel is already authenticated by network.Client. Drain the
// snapshots already delivered at graceful leave/quit rather than discarding
// a just-confirmed reward before the next render frame. Never wait for an
// unconfirmed action or infer a reward if no confirmation reached this client.
func (j *upgradeJournalWriter) drain(run p.Welcome, snapshots <-chan p.Snapshot) {
	for remaining := len(snapshots); remaining > 0; remaining-- {
		select {
		case s, ok := <-snapshots:
			if !ok {
				return
			}
			j.observe(run, s)
		default:
			return
		}
	}
}

func (j *upgradeJournalWriter) flush(now time.Time, force bool) (bool, error) {
	return flushJournalPending(j.pending, &j.retryAt, now, force, func(e config.UpgradeJournalEntry) error { return j.known.Save(j.profile, e) })
}

func (j *upgradeJournalWriter) flushSkills(now time.Time, force bool) (bool, error) {
	return flushJournalPending(j.skillPending, &j.skillRetryAt, now, force, func(e config.SkillJournalEntry) error { return j.skillKnown.Save(j.profile, e) })
}

// Keep retry state for the two namespaces separate: an unwritable skill
// collection must not delay a newly confirmed modifier, or vice versa.
func flushJournalPending[K comparable, E any](pending map[K]E, retryAt *time.Time, now time.Time, force bool, save func(E) error) (bool, error) {
	if len(pending) == 0 || !force && now.Before(*retryAt) {
		return false, nil
	}
	var problem error
	for k, e := range pending {
		if err := save(e); err != nil {
			problem = errors.Join(problem, err)
			continue
		}
		delete(pending, k)
	}
	if problem != nil {
		*retryAt = now.Add(10 * time.Second)
	} else {
		*retryAt = time.Time{}
	}
	return true, problem
}
