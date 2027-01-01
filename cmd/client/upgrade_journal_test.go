package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestClientJournalRawSnapshotAndExitRetry(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile")
	// Cause the initial disk write to fail without destroying good records.
	if err := os.WriteFile(profile, []byte("blocked directory"), 0600); err != nil {
		t.Fatal(err)
	}
	j := upgradeJournalWriter{profile: profile, known: config.UpgradeJournal{}}
	run := p.Welcome{Mode: "maze", RunID: 700, PlayerID: 1, Class: p.Ranger, Seed: 15}
	u := p.Upgrade{Ability: p.PowerShot, Rarity: "Epic"}
	s := p.Snapshot{RunID: run.RunID, Tick: 50, Players: []p.PlayerState{{ID: 1, Class: p.Ranger, Offer: p.Offer{Token: 9, Choices: [3]p.Reward{{Upgrade: u}}}}}}
	j.observe(run, s)
	if len(j.pending) != 0 {
		t.Fatal("offer/preview became pending")
	}
	s.Players[0].Offer = p.Offer{}
	s.Players[0].RewardHistory = []p.Reward{{Upgrade: u}}
	s.Players[0].Upgrades = p.Upgrades{u: true}
	// Simulate snapshot bytes from the real client transport, not an action.
	packets, err := p.EncodeSnapshotPackets(s)
	if err != nil {
		t.Fatal(err)
	}
	var as p.SnapshotAssembler
	var raw *p.Snapshot
	for _, packet := range packets {
		d, err := p.DecodeDatagram(packet)
		if err != nil {
			t.Fatal(err)
		}
		if d.Snapshot != nil {
			raw = d.Snapshot
		} else if d.Fragment != nil {
			v, done, err := as.Push(*d.Fragment)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				raw = v
			}
		}
	}
	if raw == nil {
		t.Fatal("no wire snapshot")
	}
	j.observe(run, *raw)
	j.observe(run, *raw)
	now := time.Now()
	if len(j.pending) != 1 {
		t.Fatal(j.pending)
	}
	if attempted, err := j.flush(now, false); !attempted || err == nil || len(j.known) != 0 || len(j.pending) != 1 {
		t.Fatal(attempted, err, j)
	}
	if attempted, _ := j.flush(now.Add(time.Second), false); attempted {
		t.Fatal("retry spam")
	}
	if err = os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	// Another confirmation already delivered in the bounded receive queue
	// is drained before graceful leave/quit even if the frame has not run.
	second := p.Upgrade{Ability: p.BasicAttack, Rarity: "Legendary"}
	raw.Players[0].RewardHistory = append(raw.Players[0].RewardHistory, p.Reward{Upgrade: second})
	raw.Players[0].Upgrades[second] = true
	queue := make(chan p.Snapshot, 4)
	queue <- *raw
	j.drain(run, queue)
	if len(j.pending) != 2 {
		t.Fatal(j.pending)
	}
	if attempted, err := j.flush(now.Add(time.Second), true); !attempted || err != nil || len(j.pending) != 0 || len(j.known) != 2 {
		t.Fatal(attempted, err, j)
	}
	loaded, err := config.LoadUpgradeJournal(profile)
	if err != nil || len(loaded) != 2 {
		t.Fatal(loaded, err)
	}
	if s.Victory || s.Defeat {
		t.Fatal("fixture did not represent abandoned live campaign")
	}
}

func TestClientSkillJournalRetryIndependent(t *testing.T) {
	profile := t.TempDir()
	blocked := filepath.Join(profile, "skill-journal")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	j := upgradeJournalWriter{profile: profile, known: config.UpgradeJournal{}, skillKnown: config.SkillJournal{}}
	run := p.Welcome{Mode: "maze", RunID: 800, Class: p.Ranger, PlayerID: 1, Seed: 15}
	u := p.Upgrade{Ability: p.Rain, Rarity: "Epic"}
	s := p.Snapshot{RunID: run.RunID, Players: []p.PlayerState{{ID: 1, Class: p.Ranger, Offer: p.Offer{Token: 20, Choices: [3]p.Reward{{Skill: p.Rain}, {Upgrade: u}}}}}}
	j.observe(run, s)
	if len(j.pending) != 0 || len(j.skillPending) != 0 {
		t.Fatal("preview persisted")
	}
	s.Players[0].Offer = p.Offer{}
	s.Players[0].RewardHistory = []p.Reward{{Skill: p.Rain}, {Upgrade: u}}
	s.Players[0].Upgrades = p.Upgrades{u: true}
	queue := make(chan p.Snapshot, 4)
	queue <- s
	queue <- s
	j.drain(run, queue)
	now := time.Now()
	if len(j.pending) != 1 || len(j.skillPending) != 1 {
		t.Fatal("collections mixed", j)
	}
	if attempted, err := j.flush(now, false); !attempted || err != nil || len(j.known) != 1 {
		t.Fatal("skill failure blocked modifiers", j, err)
	}
	if attempted, err := j.flushSkills(now, false); !attempted || err == nil || len(j.skillPending) != 1 || len(j.skillKnown) != 0 {
		t.Fatal("skill retry not retained", j, err)
	}
	if attempted, _ := j.flushSkills(now.Add(time.Second), false); attempted {
		t.Fatal("skill retry spam")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if attempted, err := j.flushSkills(now.Add(time.Second), true); !attempted || err != nil || len(j.skillPending) != 0 || len(j.skillKnown) != 1 {
		t.Fatal("graceful skill flush failed", j, err)
	}
	mods, err := config.LoadUpgradeJournal(profile)
	if err != nil || len(mods) != 1 {
		t.Fatal(mods, err)
	}
	skills, err := config.LoadSkillJournal(profile)
	if err != nil || len(skills) != 1 {
		t.Fatal(skills, err)
	}
}
