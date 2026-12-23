package protocol

import (
	"bytes"
	"encoding/gob"
	"testing"
)

func TestConditionCompatibility(t *testing.T) {
	type previous struct {
		ID                                                       EntityID
		SlowUntil, RootedUntil, StunnedUntil, ControlImmuneUntil float32
	}
	h := PlayerState{ID: 7, SlowUntil: 3, Conditions: &Conditions{Slow: {Source: 88, Start: 15, End: 90}, Infection: {Source: 9, Start: 1, End: 1351}}}
	roundtrip := func(in, out any) {
		t.Helper()
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(in); err != nil {
			t.Fatal(err)
		}
		if err := gob.NewDecoder(&b).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	var old previous
	roundtrip(h, &old)
	var legacy, updated PlayerState
	roundtrip(old, &legacy)
	roundtrip(h, &updated)
	if legacy.ID != h.ID || legacy.SlowUntil != 3 || legacy.Conditions != nil || updated.Conditions == nil || *updated.Conditions != *h.Conditions {
		t.Fatal(legacy, updated)
	}
}

func TestZombieCompatibility(t *testing.T) {
	type legacy struct {
		ID   EntityID
		Kind EnemyKind
	}
	z := EnemyState{ID: 99, Kind: Zombie, FormerID: 3, FormerClass: Ranger, FormerName: "Mira"}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(z); err != nil {
		t.Fatal(err)
	}
	var old legacy
	if err := gob.NewDecoder(&buf).Decode(&old); err != nil || old.ID != z.ID || old.Kind != Zombie {
		t.Fatal(err, old)
	}
	if err := gob.NewEncoder(&buf).Encode(old); err != nil {
		t.Fatal(err)
	}
	var decoded EnemyState
	if err := gob.NewDecoder(&buf).Decode(&decoded); err != nil || decoded.ID != z.ID || decoded.FormerID != 0 {
		t.Fatal(err, decoded)
	}
}
