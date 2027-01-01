package protocol

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestReliableFrameRequiresExactDeclaredGobPayload(t *testing.T) {
	var b bytes.Buffer
	m := Message{Kind: MessageAction, Action: &Action{Sequence: 42, Kind: ActionAbility, Slot: SlotQ}}
	if err := WriteMessage(&b, m); err != nil {
		t.Fatal(err)
	}
	valid := bytes.Clone(b.Bytes())
	for _, extra := range []int{1, 8, 512} {
		truncated := bytes.Clone(valid)
		binary.BigEndian.PutUint32(truncated[:4], binary.BigEndian.Uint32(truncated[:4])+uint32(extra))
		if got, err := ReadMessage(bytes.NewReader(truncated)); err == nil {
			t.Errorf("accepted frame claiming %d absent bytes: %+v", extra, got.Kind)
		}
		padded := append(bytes.Clone(truncated), bytes.Repeat([]byte{0x41}, extra)...)
		if got, err := ReadMessage(bytes.NewReader(padded)); err == nil {
			t.Errorf("accepted frame with %d trailing bytes: %+v", extra, got.Kind)
		}
	}
	// Correct frames remain independent on the persistent reliable stream.
	two := bytes.NewReader(append(bytes.Clone(valid), valid...))
	for range 2 {
		got, err := ReadMessage(two)
		if err != nil || got.Action == nil || got.Action.Sequence != 42 {
			t.Fatal(got, err)
		}
	}
	if two.Len() != 0 {
		t.Fatal("valid frames not consumed exactly", two.Len())
	}
}

func TestDatagramRequiresCompleteZlibChecksumAndNoTrailingStream(t *testing.T) {
	want := Datagram{RunID: 7, Input: &Input{Sequence: 5, Move: Vec2{X: 1}, Aim: Vec2{Y: 1}}}
	valid, err := EncodeDatagram(want)
	if err != nil {
		t.Fatal(err)
	}
	malformed := [][]byte{}
	for n := 1; n <= 4; n++ {
		malformed = append(malformed, bytes.Clone(valid[:len(valid)-n]))
	}
	badChecksum := bytes.Clone(valid)
	badChecksum[len(badChecksum)-1] ^= 1
	malformed = append(malformed, badChecksum, append(bytes.Clone(valid), 0x41), append(bytes.Clone(valid), valid...))
	for i, raw := range malformed {
		if got, err := DecodeDatagram(raw); err == nil {
			t.Errorf("accepted truncated/corrupt/trailing zlib %d: %+v", i, got.Input)
		}
		got, err := DecodeDatagram(valid)
		if err != nil || got.Input == nil || *got.Input != *want.Input || got.RunID != want.RunID {
			t.Fatal("decoder failed after malformed input", i, got, err)
		}
	}
}

func TestSnapshotEmptyFragmentDoesNotPoisonValidAssembly(t *testing.T) {
	fs := snapshotFragmentsForTest(t, 23, 42)
	var a SnapshotAssembler
	empty := fs[0]
	empty.Data = nil
	for range 2 {
		if _, done, err := a.Push(empty); err == nil || done {
			t.Error("accepted empty fragment", err)
		}
	}
	var got *Snapshot
	for _, f := range fs {
		s, done, err := a.Push(f)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			got = s
		}
	}
	if got == nil || got.RunID != 23 || got.Tick != 42 {
		t.Fatal("valid snapshot lost after repeated empty fragment")
	}
}

func TestSnapshotFragmentWireRejectsInvalidHeaderAndSize(t *testing.T) {
	p, err := EncodeSnapshotPackets(Snapshot{RunID: 1, Tick: 2, Players: []PlayerState{{Name: "fixture"}}})
	if err != nil || len(p) < 2 {
		t.Fatal(len(p), err)
	}
	raw := p[0]
	for i, invalid := range [][]byte{raw[:24], append(bytes.Clone(raw), 0x41)} {
		if _, err := DecodeDatagram(invalid); err == nil {
			t.Errorf("accepted invalid wire size %d", i)
		}
	}
	for _, header := range [][2]uint16{{0, 0}, {2, 2}, {0, 65}} {
		invalid := bytes.Clone(raw)
		binary.BigEndian.PutUint16(invalid[12:14], header[0])
		binary.BigEndian.PutUint16(invalid[14:16], header[1])
		if _, err := DecodeDatagram(invalid); err == nil {
			t.Error("accepted bad header", header)
		}
	}
	var a SnapshotAssembler
	f := SnapshotFragment{Count: 1, Data: make([]byte, snapshotChunkSize+1)}
	if _, _, err := a.Push(f); err == nil {
		t.Fatal("accepted oversized direct fragment")
	}
}
