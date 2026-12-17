package protocol

import (
	"bytes"
	"testing"
)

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
