package protocol

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func FuzzReliableFrameBoundary(f *testing.F) {
	var b bytes.Buffer
	if err := WriteMessage(&b, Message{Kind: MessageAction, Action: &Action{Sequence: 1, Kind: ActionAttack}}); err != nil {
		f.Fatal(err)
	}
	frame := bytes.Clone(b.Bytes())
	f.Add(frame)
	f.Add(append(bytes.Clone(frame), frame...))
	f.Add([]byte{0xff, 0xff, 0xff, 0xff})
	f.Add([]byte{0, 0, 0, 0})
	f.Add(frame[:len(frame)-1])
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 32<<10 {
			t.Skip()
		}
		r := bytes.NewReader(data)
		got, err := ReadMessage(r)
		if err != nil {
			return
		}
		if len(data) < 4 {
			t.Fatal("success without length")
		}
		declared := uint64(binary.BigEndian.Uint32(data[:4]))
		if declared == 0 || declared > MaxFrameSize || uint64(len(data)-r.Len()) != 4+declared {
			t.Fatal("successful decoder escaped frame boundary", declared, len(data)-r.Len())
		}
		// A decoded frame must be usable by the regular writer again.
		var dst bytes.Buffer
		if err := WriteMessage(&dst, got); err == nil {
			if _, err = ReadMessage(&dst); err != nil || dst.Len() != 0 {
				t.Fatal("writer generated unreadable exact frame", err)
			}
		}
	})
}

func FuzzDatagramDecodeRecovery(f *testing.F) {
	input := Datagram{RunID: 9, Input: &Input{Sequence: 7, Move: Vec2{X: 1}, Aim: Vec2{Y: 1}}}
	valid, err := EncodeDatagram(input)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid)
	f.Add(valid[:len(valid)-1])
	f.Add(append(bytes.Clone(valid), 1))
	f.Add([]byte("bad zlib"))
	snap, err := EncodeDatagram(Datagram{Snapshot: &Snapshot{RunID: 9, Tick: 22, Players: []PlayerState{{ID: 1, Class: Ranger}}}})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(snap)
	fragments, err := EncodeSnapshotPackets(Snapshot{RunID: 9, Tick: 33, Players: []PlayerState{{ID: 1, Class: Ranger}}})
	if err != nil {
		f.Fatal(err)
	}
	for _, packet := range fragments {
		f.Add(packet)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 128<<10 {
			t.Skip()
		}
		d, err := DecodeDatagram(raw)
		if err == nil && d.Fragment != nil {
			v := d.Fragment
			if v.Count == 0 || v.Count > 64 || v.Index >= v.Count || len(v.Data) == 0 || len(v.Data) > snapshotChunkSize {
				t.Fatal("invalid decoded header", v.Index, v.Count, len(v.Data))
			}
		}
		// A malformed frame must never taint the next independently decoded
		// packet via pooled reader state.
		got, err := DecodeDatagram(valid)
		if err != nil || got.Input == nil || *got.Input != *input.Input || got.RunID != input.RunID {
			t.Fatal("poisoned pooled decoder", err)
		}
	})
}

func FuzzSnapshotFragmentRecovery(f *testing.F) {
	f.Add(uint16(0), uint16(2), []byte{})
	f.Add(uint16(1), uint16(2), []byte{1, 2})
	f.Add(uint16(65535), uint16(65535), []byte{3})
	snap := Snapshot{RunID: 2, Tick: 9}
	for id := 1; id <= 100; id++ {
		snap.Enemies = append(snap.Enemies, EnemyState{ID: EntityID(id), HP: 1, Position: Vec2{X: float32(id)}})
	}
	packets, err := EncodeSnapshotPackets(snap)
	if err != nil || len(packets) < 2 {
		f.Fatal(len(packets), err)
	}
	parts := make([]SnapshotFragment, 0, len(packets))
	for _, raw := range packets {
		d, err := DecodeDatagram(raw)
		if err != nil || d.Fragment == nil {
			f.Fatal(err)
		}
		parts = append(parts, *d.Fragment)
	}
	f.Fuzz(func(t *testing.T, index, count uint16, data []byte) {
		if len(data) > 4<<10 {
			t.Skip()
		}
		var a SnapshotAssembler
		fragment := SnapshotFragment{RunID: 1, Tick: 8, Index: index, Count: count, Data: data}
		// Repeated malformed payloads can no longer consume empty slots.
		for range 2 {
			_, _, _ = a.Push(fragment)
		}
		var got *Snapshot
		for i := len(parts) - 1; i >= 0; i-- {
			s, done, err := a.Push(parts[i])
			if err != nil {
				t.Fatal(err)
			}
			if done {
				got = s
			}
		}
		if got == nil || got.RunID != snap.RunID || got.Tick != snap.Tick || len(got.Enemies) != len(snap.Enemies) {
			t.Fatal("new valid run failed after previous malformed fragment")
		}
	})
}
