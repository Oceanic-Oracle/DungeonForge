package protocol

import "testing"

func snapshotFragmentsForTest(t *testing.T, run, tick uint64) []SnapshotFragment {
	t.Helper()
	s := Snapshot{RunID: run, Tick: tick}
	for id := 1; id <= 100; id++ {
		s.Enemies = append(s.Enemies, EnemyState{ID: EntityID(id), HP: 50, MaxHP: 60, Position: Vec2{X: float32(id)}})
	}
	packets, err := EncodeSnapshotPackets(s)
	if err != nil || len(packets) < 2 {
		t.Fatalf("fragment fixture: packets=%d err=%v", len(packets), err)
	}
	fragments := make([]SnapshotFragment, 0, len(packets))
	for _, packet := range packets {
		d, err := DecodeDatagram(packet)
		if err != nil || d.Fragment == nil {
			t.Fatalf("fragment decode: %v", err)
		}
		fragments = append(fragments, *d.Fragment)
	}
	return fragments
}

func TestSnapshotFragmentsIgnoreDelayedOlderTick(t *testing.T) {
	old := snapshotFragmentsForTest(t, 7, 100)
	newer := snapshotFragmentsForTest(t, 7, 102)
	var a SnapshotAssembler
	for _, f := range []SnapshotFragment{old[0], newer[0], old[1]} {
		_, complete, err := a.Push(f)
		if err != nil || complete {
			t.Fatalf("unexpected assembly: %v, %v", complete, err)
		}
	}
	var got *Snapshot
	for _, f := range newer[1:] {
		s, complete, err := a.Push(f)
		if err != nil {
			t.Fatal(err)
		}
		if complete {
			got = s
		}
	}
	if got == nil || got.Tick != 102 || len(got.Enemies) != 100 {
		t.Fatal("late fragment displaced a newer in-flight frame")
	}
	for _, f := range old {
		_, complete, err := a.Push(f)
		if err != nil || complete {
			t.Fatal("late old frame completed after the newer frame", err)
		}
	}
}
