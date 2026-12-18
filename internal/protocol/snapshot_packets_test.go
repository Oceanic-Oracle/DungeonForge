package protocol

import "testing"

func TestSnapshotFragmentsRoundTripOutOfOrder(t *testing.T) {
	snapshot := Snapshot{Tick: 99}
	for id := 1; id <= 100; id++ {
		snapshot.Enemies = append(snapshot.Enemies, EnemyState{ID: EntityID(id), Position: Vec2{X: float32(id)}, Aim: Vec2{Y: 2}, State: "shoot", HP: 50, MaxHP: 60})
	}
	packets, err := EncodeSnapshotPackets(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) < 2 {
		t.Fatal("test snapshot was not fragmented")
	}
	assembler := SnapshotAssembler{}
	for index := len(packets) - 1; index >= 0; index-- {
		datagram, decodeErr := DecodeDatagram(packets[index])
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		got, complete, pushErr := assembler.Push(*datagram.Fragment)
		if pushErr != nil {
			t.Fatal(pushErr)
		}
		if complete {
			if got.Tick != 99 || len(got.Enemies) != 100 {
				t.Fatalf("bad snapshot: %+v", got)
			}
			return
		}
	}
	t.Fatal("snapshot was not assembled")
}

func TestSameTickDifferentRuns(t *testing.T) {
	var a SnapshotAssembler
	encoded, err := EncodeDatagram(Datagram{Snapshot: &Snapshot{RunID: 2, Tick: 1}})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []uint64{1, 2, 2} {
		index := uint16(i % 2)
		parts := [][]byte{encoded[:10], encoded[10:]}
		s, done, err := a.Push(SnapshotFragment{RunID: id, Tick: 1, Index: index, Count: 2, Data: parts[index]})
		if err != nil || done != (i == 2) || done && s.RunID != 2 {
			t.Fatal("mixed runs", i, err)
		}
	}
}

func TestFragmentValidationAndReplacement(t *testing.T) {
	assembler := SnapshotAssembler{}
	if _, _, err := assembler.Push(SnapshotFragment{Tick: 1, Count: 0}); err == nil {
		t.Fatal("accepted zero count")
	}
	_, complete, err := assembler.Push(SnapshotFragment{Tick: 1, Index: 0, Count: 2, Data: []byte{1}})
	if err != nil || complete {
		t.Fatal("unexpected completion")
	}
	encoded, err := EncodeDatagram(Datagram{Snapshot: &Snapshot{Tick: 2}})
	if err != nil {
		t.Fatal(err)
	}
	got, complete, err := assembler.Push(SnapshotFragment{Tick: 2, Index: 0, Count: 1, Data: encoded})
	if err != nil || !complete || got.Tick != 2 {
		t.Fatal("new tick did not replace partial snapshot")
	}
}
