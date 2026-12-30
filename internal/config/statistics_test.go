package config

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestRunHistory(t *testing.T) {
	dir := t.TempDir()
	h, err := LoadHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	run := p.Welcome{Mode: "maze", RunID: 300, Seed: 15, Class: p.Ranger, PlayerID: 2}
	s := p.Snapshot{RunID: 300, Victory: true, Stats: &p.RunStats{Rooms: 31, Morgrave: 1, Lich: 1, Seconds: 1851, Heroes: []p.HeroStats{{ID: 1, Class: p.Guardian}, {ID: 2, Class: p.Ranger, SkillStats: p.SkillStats{Damage: 312, Kills: 5}}}}}
	v, ok := RunRecordFromSnapshot(run, s)
	if !ok {
		t.Fatal("valid victory")
	}
	for range 3 {
		if err = h.Save(dir, v); err != nil {
			t.Fatal(err)
		}
	}
	run.RunID++
	s.RunID++
	if _, ok = RunRecordFromSnapshot(p.Welcome{Mode: "training", Seed: p.TrainingSeed, PlayerID: 2, Class: p.Ranger, RunID: 301}, s); ok {
		t.Fatal("training counted")
	}
	s.Victory = false
	s.Defeat = true
	v, ok = RunRecordFromSnapshot(run, s)
	if !ok || v.Won {
		t.Fatal("defeat")
	}
	if err = h.Save(dir, v); err != nil {
		t.Fatal(err)
	}
	s.RunID++
	if _, ok = RunRecordFromSnapshot(run, s); ok {
		t.Fatal("stale run")
	}
	h, err = LoadHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := h.Summary(p.Ranger)
	if c.Runs != 2 || c.Wins != 1 || c.Seconds != 3702 || c.Best != 1851 || c.Hero.Damage != 624 || h.Summary(p.Guardian).Runs != 0 {
		t.Fatal(c)
	}
}
