package main

import (
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Model an already delivered raw snapshot with the real packet codec and
// assembler. Nothing here changes the simulated world or assumes a reward
// from a local UI action.
func wireConfirmedSnapshot(t *testing.T, s p.Snapshot) p.Snapshot {
	t.Helper()
	packets, err := p.EncodeSnapshotPackets(s)
	if err != nil {
		t.Fatal(err)
	}
	var assembler p.SnapshotAssembler
	for _, packet := range packets {
		d, err := p.DecodeDatagram(packet)
		if err != nil {
			t.Fatal(err)
		}
		if d.Snapshot != nil {
			return *d.Snapshot
		}
		if d.Fragment != nil {
			decoded, done, err := assembler.Push(*d.Fragment)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				return *decoded
			}
		}
	}
	t.Fatal("no decoded snapshot")
	return p.Snapshot{}
}

func TestConfirmedRunObserverDrainsTerminalAndBothJournals(t *testing.T) {
	profile := t.TempDir()
	history := config.History{}
	journal := upgradeJournalWriter{profile: profile, known: config.UpgradeJournal{}, skillKnown: config.SkillJournal{}}
	run := p.Welcome{Mode: "maze", Seed: 15, RunID: 701, PlayerID: 1, Class: p.Ranger}
	now := time.Now()
	// The previous statistics attempt was deferred. A real buffered
	// terminal record receives one forced attempt, never repeated forced
	// writes for duplicate snapshots in this same drain.
	retryAt := now.Add(10 * time.Second)
	var attempts, forced int
	observer := confirmedRunObserver{
		journal: &journal,
		saveHistory: func(r config.RunRecord, now time.Time, force bool) {
			if force {
				forced++
			}
			if !force && now.Before(retryAt) {
				return
			}
			attempts++
			if err := history.Save(profile, r); err != nil {
				t.Fatal(err)
			}
		},
		recordCompletion: func(c config.Completion) {
			if c.RunID != run.RunID || c.Class != run.Class {
				t.Fatal("foreign completion", c)
			}
			if v, err := config.RecordCompletion(profile, c); err != nil || !v.Completed(run.Class) {
				t.Fatal(v, err)
			}
		},
	}
	u := p.Upgrade{Ability: p.PowerShot, Rarity: "Epic"}
	preview := p.Snapshot{RunID: run.RunID, Tick: 70, Players: []p.PlayerState{{ID: 1, Class: p.Ranger, Offer: p.Offer{Token: 9, Choices: [3]p.Reward{{Upgrade: u}, {Skill: p.Rain}}}}}}
	observer.observeSnapshot(run, wireConfirmedSnapshot(t, preview), now, false)
	if attempts != 0 || len(journal.pending) != 0 || len(journal.skillPending) != 0 {
		t.Fatal("preview persisted as confirmation")
	}
	terminal := p.Snapshot{
		RunID: run.RunID, Tick: 100, Victory: true, CompletedClass: run.Class,
		Stats:   &p.RunStats{Seconds: 333, Rooms: 7, Heroes: []p.HeroStats{{ID: 1, Class: p.Ranger, SkillStats: p.SkillStats{Damage: 42}}}},
		Players: []p.PlayerState{{ID: 1, Class: p.Ranger, Upgrades: p.Upgrades{u: true}, RewardHistory: []p.Reward{{Skill: p.Rain}, {Upgrade: u}}}},
	}
	foreign := terminal
	foreign.RunID++
	decoded := wireConfirmedSnapshot(t, terminal)
	snapshots := make(chan p.Snapshot, 4)
	snapshots <- wireConfirmedSnapshot(t, foreign)
	snapshots <- wireConfirmedSnapshot(t, preview)
	snapshots <- decoded
	snapshots <- decoded // repeated terminal confirmation is idempotent
	completed := p.Event{RunID: run.RunID, Tick: 100, Kind: p.EventClassCompleted, PlayerID: 1, TargetID: 1, CompletedClass: p.Ranger}
	wrongRun, wrongRecipient := completed, completed
	wrongRun.RunID++
	wrongRecipient.TargetID++
	events := make(chan p.Event, 3)
	events <- wrongRun
	events <- wrongRecipient
	events <- completed
	observer.drain(run, snapshots, events, now)
	if len(snapshots) != 0 || len(events) != 0 || attempts != 1 || forced != 1 {
		t.Fatalf("bounded drain did not save exactly one terminal record: queue=%d/%d attempts=%d forced=%d", len(snapshots), len(events), attempts, forced)
	}
	if len(journal.pending) != 1 || len(journal.skillPending) != 1 {
		t.Fatal("confirmed upgrade/skill not retained separately", journal)
	}
	if attempted, err := journal.flush(now, true); !attempted || err != nil {
		t.Fatal(attempted, err)
	}
	if attempted, err := journal.flushSkills(now, true); !attempted || err != nil {
		t.Fatal(attempted, err)
	}
	loaded, err := config.LoadHistory(profile)
	if err != nil || len(loaded) != 1 {
		t.Fatal("real history", loaded, err)
	}
	if r := loaded[run.RunID]; !r.Won || r.Seed != run.Seed || r.Seconds != 333 || r.Rooms != 7 || r.Hero.Damage != 42 || r.Hero.Class != run.Class || r.Finished == 0 {
		t.Fatal("wrong actual final stats", r)
	}
	if v, err := config.LoadProgression(profile); err != nil || v.Count() != 1 || !v.Ranger {
		t.Fatal("personal completion", v, err)
	}
	mods, err := config.LoadUpgradeJournal(profile)
	if err != nil || len(mods) != 1 {
		t.Fatal("upgrade journal", mods, err)
	}
	for _, e := range mods {
		if e.RunID != run.RunID || e.Key.Ability != u.Ability || e.Key.Rarity != u.Rarity {
			t.Fatal("unexpected upgrade journal", e)
		}
	}
	skills, err := config.LoadSkillJournal(profile)
	if err != nil || len(skills) != 1 {
		t.Fatal("skill journal", skills, err)
	}
	for _, e := range skills {
		if e.RunID != run.RunID || e.Key.Skill != p.Rain {
			t.Fatal("unexpected skill journal", e)
		}
	}
	close(snapshots)
	close(events)
	observer.drain(run, snapshots, events, now)
	if attempts != 1 {
		t.Fatal("closed/empty receive channels created another record")
	}
}

func TestConfirmedRunObserverPersonalEventWithoutStats(t *testing.T) {
	profile := t.TempDir()
	run := p.Welcome{Mode: "maze", Seed: 16, RunID: 777, PlayerID: 2, Class: p.Cleric}
	journal := upgradeJournalWriter{profile: profile, known: config.UpgradeJournal{}, skillKnown: config.SkillJournal{}}
	var confirmations int
	observer := confirmedRunObserver{
		journal:     &journal,
		saveHistory: func(config.RunRecord, time.Time, bool) { t.Fatal("fabricated stats from event") },
		recordCompletion: func(c config.Completion) {
			confirmations++
			if v, err := config.RecordCompletion(profile, c); err != nil || !v.Cleric {
				t.Fatal(v, err)
			}
		},
	}
	events := make(chan p.Event, 2)
	e := p.Event{RunID: run.RunID, Tick: 400, Kind: p.EventClassCompleted, PlayerID: run.PlayerID, TargetID: run.PlayerID, CompletedClass: run.Class}
	wrong := e
	wrong.PlayerID++
	events <- wrong
	events <- e
	observer.drain(run, nil, events, time.Now())
	if confirmations != 1 || len(journal.pending) != 0 || len(journal.skillPending) != 0 {
		t.Fatal("event-only confirmation fabricated other state", confirmations, journal)
	}
	if h, err := config.LoadHistory(profile); err != nil || len(h) != 0 {
		t.Fatal("no actual final snapshot", h, err)
	}
}
