package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	p "dungeonforge/internal/protocol"
)

func acceptedBuildFixture() (p.Welcome, p.Snapshot) {
	run := p.Welcome{Mode: "maze", Seed: 133, RunID: 555, PlayerID: 2, Class: p.Ranger}
	hero := p.PlayerState{ID: 2, Class: p.Ranger, Level: 6, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.PowerShot, p.SlotE: p.RoyalFalcon},
		RewardHistory: []p.Reward{{Skill: p.Rain}, {Upgrade: p.Upgrade{Ability: p.PowerShot, Rarity: "Legendary"}}, {Stat: "resource"}, {Skill: p.RoyalFalcon}, {Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Epic"}}},
		Upgrades:      p.Upgrades{{Ability: p.Dash, Rarity: "Epic"}: true, {Ability: p.PowerShot, Rarity: "Legendary"}: true, {Ability: p.Rain, Rarity: "Rare"}: false},
		Offer:         p.Offer{Token: 44, Choices: [3]p.Reward{{Skill: p.FletchingWind}, {Skill: p.Hunters}}},
	}
	foreign := p.PlayerState{ID: 1, Class: p.Guardian, Level: 2, RewardHistory: []p.Reward{{Skill: p.LastBastion}}}
	snapshot := p.Snapshot{RunID: 555, Victory: true, Players: []p.PlayerState{foreign, hero}, Stats: &p.RunStats{Seconds: 901, Rooms: 23, Heroes: []p.HeroStats{{ID: 1, Class: p.Guardian}, {ID: 2, Class: p.Ranger, Skills: map[p.SkillID]p.SkillStats{p.Rain: {Casts: 7}, p.RoyalFalcon: {Casts: 3}}}}}}
	return run, snapshot
}

func TestRunBuildRecordsOnlyActualFinalLocalReceipt(t *testing.T) {
	run, s := acceptedBuildFixture()
	r, ok := RunRecordFromSnapshot(run, s)
	if !ok || !r.Build.Known() {
		t.Fatal(r.Build, ok)
	}
	b := r.Build
	powers := Classes[p.Ranger].Abilities[p.PowerShot].Rarity
	want := &RunBuild{Version: 1, Level: 6, Slots: [3]RunBuildSkill{{p.PowerShot, powers}, {p.RoyalFalcon, "Legendary"}, {}},
		FountainCards:  []RunBuildCard{{Kind: "skill", Skill: p.Rain, Rarity: "Epic"}, {Kind: "modifier", Skill: p.PowerShot, Rarity: "Legendary"}, {Kind: "stat", Stat: "resource"}, {Kind: "skill", Skill: p.RoyalFalcon, Rarity: "Legendary"}, {Kind: "modifier", Skill: p.Dash, Rarity: "Epic"}},
		FinalModifiers: []p.Upgrade{{Ability: p.Dash, Rarity: "Epic"}, {Ability: p.PowerShot, Rarity: "Legendary"}}}
	if !reflect.DeepEqual(b, want) {
		t.Fatalf("actual %+v want %+v", b, want)
	}
	// The acquired Rain was subsequently removed from the slot; it remains
	// a receipt. A currently equipped starter is not added as a fountain card,
	// and the unaccepted offered FletchingWind is not recorded at all.
	s.Players[1].RewardHistory[0].Skill = p.Hunters
	s.Players[1].Skills[p.SlotQ] = p.Snare
	s.Players[1].Upgrades[p.Upgrade{Ability: p.Dash, Rarity: "Epic"}] = false
	if !reflect.DeepEqual(b, want) {
		t.Fatal("mutable snapshot aliases receipt", b)
	}
	profile := t.TempDir()
	h := History{}
	if err := h.Save(profile, r); err != nil {
		t.Fatal(err)
	}
	got, err := LoadHistory(profile)
	if err != nil || !reflect.DeepEqual(got[r.RunID], r) {
		t.Fatal(got, err)
	}
}

func TestRunBuildDoesNotGuessMissingOrInvalidReceipt(t *testing.T) {
	for name, modify := range map[string]func(*p.Snapshot){
		"no local hero":      func(s *p.Snapshot) { s.Players = s.Players[:1] },
		"incomplete history": func(s *p.Snapshot) { s.Players[1].RewardHistory = s.Players[1].RewardHistory[:1] },
		"unknown skill":      func(s *p.Snapshot) { s.Players[1].RewardHistory[0].Skill = p.LastBastion },
		"mixed card":         func(s *p.Snapshot) { s.Players[1].RewardHistory[0].Stat = "health" },
		"wrong class":        func(s *p.Snapshot) { s.Players[1].Class = p.Cleric },
		"preview":            func(s *p.Snapshot) { s.WaitingHost = 1 },
		"invalid slot":       func(s *p.Snapshot) { s.Players[1].Skills[p.AbilitySlot("X")] = p.Snare },
	} {
		t.Run(name, func(t *testing.T) {
			run, s := acceptedBuildFixture()
			modify(&s)
			r, ok := RunRecordFromSnapshot(run, s)
			if !ok || r.Build != nil || r.Hero.ID != 2 {
				t.Fatal(r, ok)
			}
		})
	}
	run, s := acceptedBuildFixture()
	s.Defeat = true
	s.Victory = false
	if r, ok := RunRecordFromSnapshot(run, s); !ok || r.Won || !r.Build.Known() {
		t.Fatal(r, ok)
	}
}

func TestRunBuildLegacyAndMalformedOptionalDataKeepCareer(t *testing.T) {
	run, s := acceptedBuildFixture()
	r, _ := RunRecordFromSnapshot(run, s)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	cases := []string{`null`, `{"version":99,"level":1,"slots":[{},{},{}]}`, `{"version":1,"level":1}`, `{"version":1,"level":1,"slots":[{},{}]}`, `{"version":1,"level":1,"slots":[{},{},{},{}]}`, `{"version":1,"level":2,"slots":[{},{},{}]}`, `{"version":1,"level":1,"slots":[{"skill":"../../bad","rarity":"Epic"},{},{}]}`}
	for _, bad := range cases {
		var object map[string]json.RawMessage
		if err = json.Unmarshal(raw, &object); err != nil {
			t.Fatal(err)
		}
		object["build"] = json.RawMessage(bad)
		mutated, err := json.Marshal(object)
		if err != nil {
			t.Fatal(err)
		}
		var got RunRecord
		if err = json.Unmarshal(mutated, &got); err != nil || got.Build != nil || got.Hero.ID != r.Hero.ID || got.Seconds != r.Seconds {
			t.Fatal(bad, got, err)
		}
	}
	legacy := r
	legacy.Build = nil
	profile := t.TempDir()
	h := History{}
	if err = h.Save(profile, legacy); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "runs", historyRecordName(r.RunID))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte(`"build"`)) {
		t.Fatal("legacy rewritten with invented build")
	}
	// An independently loaded old map is immutable too: newer metadata does
	// not rewrite history that predates reliable build recording.
	if err = (History{}).Save(profile, r); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("old entry rewritten", err)
	}
	retired := &RunBuild{Version: 1, Level: 1, Slots: [3]RunBuildSkill{{Skill: "retired_skill", Rarity: "Epic"}}}
	if !retired.Known() {
		t.Fatal("future catalog change would erase receipt")
	}
}
