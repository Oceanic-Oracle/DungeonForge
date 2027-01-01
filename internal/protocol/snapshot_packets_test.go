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
	old := snapshotFragmentsForTest(t, 1, 1)
	next := snapshotFragmentsForTest(t, 2, 1)
	if _, done, err := a.Push(old[0]); err != nil || done {
		t.Fatal("old partial", err)
	}
	var got *Snapshot
	// Receive the new run out of order. Its first fragment must discard the
	// prior run's part rather than filling an incomplete frame with it.
	for i := len(next) - 1; i >= 0; i-- {
		s, complete, err := a.Push(next[i])
		if err != nil || complete != (i == 0) {
			t.Fatal("mixed runs", i, err)
		}
		if complete {
			got = s
		}
	}
	if got == nil || got.RunID != 2 || got.Tick != 1 {
		t.Fatal(got)
	}
}

func TestFragmentValidationAndReplacement(t *testing.T) {
	assembler := SnapshotAssembler{}
	if _, _, err := assembler.Push(SnapshotFragment{Tick: 1, Count: 0}); err == nil {
		t.Fatal("accepted zero count")
	}
	old := snapshotFragmentsForTest(t, 0, 1)
	_, complete, err := assembler.Push(old[0])
	if err != nil || complete {
		t.Fatal("unexpected completion", err)
	}
	next := snapshotFragmentsForTest(t, 0, 2)
	var got *Snapshot
	for _, f := range next {
		s, complete, err := assembler.Push(f)
		if err != nil {
			t.Fatal(err)
		}
		if complete {
			got = s
		}
	}
	if got == nil || got.Tick != 2 {
		t.Fatal("new tick did not replace partial snapshot")
	}
}
