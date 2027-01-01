package protocol

import (
	"bytes"
	"encoding/gob"
	"testing"
)

func TestAwakeningChargeCompatibility(t *testing.T) {
	type legacy struct {
		Current Passive
		Used    [3]RoomID
		Offer   AwakeningChoice
		Options [3]Passive
	}
	transfer := func(from, to any) {
		t.Helper()
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(from); err != nil {
			t.Fatal(err)
		}
		if err := gob.NewDecoder(&b).Decode(to); err != nil {
			t.Fatal(err)
		}
	}
	want := Awakening{Current: Passive{ID: "rhythm", Level: 2}, Charges: 2, ChargeLimit: 3}
	var old legacy
	transfer(want, &old)
	var got Awakening
	transfer(old, &got)
	if got.Current != want.Current || got.ChargeLimit != 0 || got.Charges != 0 {
		t.Fatal(got)
	}
	transfer(want, &got)
	if got != want {
		t.Fatal(got)
	}
}

func TestIncomingHitCompatibility(t *testing.T) {
	type oldHit struct {
		Sword        *SwordContact
		Low          bool
		ID, TargetID EntityID
		Position     Vec2
		Damage       float32
		Tick         uint64
		Heavy        bool
	}
	want := HitEffect{ID: 12, TargetID: 2, Tick: 501, Damage: 32, Heavy: true, Absorbed: 3, Incoming: Vec2{Y: 1}}
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(want); err != nil {
		t.Fatal(err)
	}
	var old oldHit
	if err := gob.NewDecoder(&b).Decode(&old); err != nil {
		t.Fatal(err)
	}
	if err := gob.NewEncoder(&b).Encode(old); err != nil {
		t.Fatal(err)
	}
	var got HitEffect
	if err := gob.NewDecoder(&b).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want.Incoming, want.Absorbed = Vec2{}, 0
	if got != want {
		t.Fatal(got)
	}
}

func TestMessageRoundTrip(t *testing.T) {
	want := Message{Kind: MessageAction, Action: &Action{Sequence: 42, Kind: ActionAbility, Slot: SlotQ}}
	var b bytes.Buffer
	if err := WriteMessage(&b, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMessage(&b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action == nil || got.Action.Sequence != 42 || got.Action.Slot != SlotQ {
		t.Fatalf("got %+v", got)
	}
}

func TestDatagramRoundTrip(t *testing.T) {
	want := Datagram{Input: &Input{Sequence: 9, Move: Vec2{X: 1}, Aim: Vec2{Y: -1}}}
	data, err := EncodeDatagram(want)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > MaxDatagramSize {
		t.Fatalf("input packet is %d bytes", len(data))
	}
	got, err := DecodeDatagram(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Input == nil || *got.Input != *want.Input {
		t.Fatalf("got %+v", got)
	}
	if _, err = DecodeDatagram([]byte("bad")); err == nil {
		t.Fatal("accepted malformed datagram")
	}
}

func TestFrameRejectsInvalidLength(t *testing.T) {
	if _, err := ReadMessage(bytes.NewReader([]byte{0xff, 0xff, 0xff, 0xff})); err == nil {
		t.Fatal("accepted oversized frame")
	}
}

func TestReliableFrameWriterRejectsOversizeBeforeWriting(t *testing.T) {
	var b bytes.Buffer
	message := Message{Kind: MessageMap, Map: make([]byte, MaxFrameSize+1)}
	if err := WriteMessage(&b, message); err == nil || b.Len() != 0 {
		t.Fatal("oversized reliable frame written", b.Len(), err)
	}
}
