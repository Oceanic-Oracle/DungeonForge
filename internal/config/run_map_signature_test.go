package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestRunMapSignatureFromAcceptedWelcome(t *testing.T) {
	run := p.Welcome{Mode: "maze", RunID: 300, Seed: math.MinInt64, Class: p.Ranger, PlayerID: 2, Generator: 19, Schema: 2, MapHash: sha256.Sum256([]byte("public geometry fixture")), Attempt: 3, Fallback: true}
	s := p.Snapshot{RunID: run.RunID, Defeat: true, Stats: &p.RunStats{Rooms: 6, Seconds: 210, Heroes: []p.HeroStats{{ID: 1, Class: p.Guardian}, {ID: 2, Class: p.Ranger}}}}
	record, ok := RunRecordFromSnapshot(run, s)
	want := &RunMapSignature{Generator: 19, Schema: 2, PublicSHA256: hex.EncodeToString(run.MapHash[:]), Attempt: 3, Fallback: true}
	if !ok || record.Seed != math.MinInt64 || !reflect.DeepEqual(record.Layout, want) || !record.Layout.Known() {
		t.Fatal(record, ok)
	}
	// Never use a default/current generator to "repair" unknown metadata.
	for _, bad := range []p.Welcome{
		{Mode: run.Mode, RunID: run.RunID, Seed: run.Seed, Class: run.Class, PlayerID: run.PlayerID},
		func() p.Welcome { r := run; r.MapHash = [32]byte{}; return r }(),
		func() p.Welcome { r := run; r.Generator = 0; return r }(),
		func() p.Welcome { r := run; r.Schema = 0; return r }(),
		func() p.Welcome { r := run; r.Attempt = -1; return r }(),
	} {
		v, ok := RunRecordFromSnapshot(bad, s)
		if !ok || v.Layout != nil {
			t.Fatal("unknown projected as known", v, ok)
		}
	}
	s.RunID++
	if _, ok = RunRecordFromSnapshot(run, s); ok {
		t.Fatal("stale run signature accepted")
	}
}

func TestRunMapSignatureLegacyMigration(t *testing.T) {
	profile := t.TempDir()
	old := RunRecord{RunID: 11, Finished: 123, Seed: math.MaxInt64, Won: true, Hero: p.HeroStats{Class: p.Guardian, Skills: map[p.SkillID]p.SkillStats{p.Cleave: {Casts: 7}}}, Seconds: 100, Rooms: 8, Morgrave: 1, Lich: 1}
	j := History{}
	if err := j.Save(profile, old); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "runs", "000000000000000b.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte(`"layout"`)) {
		t.Fatal("legacy record stored empty layout", string(before))
	}
	layout := &RunMapSignature{Generator: 19, Schema: 2, PublicSHA256: hex.EncodeToString(bytes.Repeat([]byte{7}, 32)), Attempt: 0}
	next := old
	next.RunID = 12
	next.Seed = math.MinInt64
	next.Layout = layout
	if err = j.Save(profile, next); err != nil {
		t.Fatal(err)
	}
	h, err := LoadHistory(profile)
	if err != nil || len(h) != 2 || !reflect.DeepEqual(h[11], old) || !reflect.DeepEqual(h[12], next) {
		t.Fatal(h, err)
	}
	// Do not rewrite an old record even if it is replayed with metadata.
	oldWithLayout := old
	oldWithLayout.Layout = layout
	if err = h.Save(profile, oldWithLayout); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("legacy rewritten", err)
	}
	if h[11].Layout.Known() || !h[12].Layout.Known() {
		t.Fatal("legacy known / new unknown")
	}
	// Damaged optional metadata does not destroy valid lifetime totals.
	for i, raw := range []string{`"unknown"`, `{"generator":19,"schema":2,"public_sha256":"bad"}`, `{"generator":0,"schema":2,"public_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, `{"generator":19,"schema":2,"public_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`} {
		var obj map[string]json.RawMessage
		if err = json.Unmarshal(before, &obj); err != nil {
			t.Fatal(err)
		}
		id := uint64(30 + i)
		obj["RunID"], _ = json.Marshal(id)
		obj["layout"] = json.RawMessage(raw)
		data, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		var got RunRecord
		if err = json.Unmarshal(data, &got); err != nil || got.RunID != id || got.Hero.Class != old.Hero.Class || got.Seed != old.Seed || got.Layout != nil {
			t.Fatal("invalid optional data lost base", got, err)
		}
	}
}
