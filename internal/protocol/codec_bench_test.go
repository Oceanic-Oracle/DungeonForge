package protocol

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

func benchmarkPartySnapshot() Snapshot {
	s := Snapshot{RunID: 7, Tick: 1800}
	for i, class := range []ClassID{Guardian, Ranger, Cleric} {
		s.Players = append(s.Players, PlayerState{
			ID: EntityID(i + 1), Name: fmt.Sprintf("Player%d", i+1), Class: class,
			Position: Vec2{X: float32(i) * 1.24, Y: 15.75}, Aim: Vec2{Y: 1}, RoomID: "horde",
			Resources: Resources{HP: 110, MaxHP: 125, Mana: 80, MaxMana: 100},
			Skills:    map[AbilitySlot]SkillID{SlotQ: Dash}, Upgrades: Upgrades{{Ability: Dash, Rarity: "Common"}: true},
		})
	}
	for i := 1; i <= 7; i++ {
		s.Enemies = append(s.Enemies, EnemyState{ID: EntityID(100 + i), RoomID: "horde",
			Kind: SkeletonWarrior, Position: Vec2{X: float32(i) * 1.67, Y: 18.33}, Velocity: Vec2{X: .25, Y: -.70}, Aim: Vec2{Y: -1},
			HP: 55, MaxHP: 70, State: "move", TargetID: 1})
	}
	for i := 1; i <= 12; i++ {
		s.Projectiles = append(s.Projectiles, ProjectileState{
			ID: EntityID(300 + i), Kind: Arrow, OwnerID: 2, Position: Vec2{X: float32(i) * 1.21, Y: 18.38},
			Velocity: Vec2{Y: 22.8}, Radius: .14, Life: 1.5})
	}
	for i := 0; i < 70; i++ {
		s.Rooms = append(s.Rooms, RoomState{ID: RoomID(fmt.Sprintf("room-%d", i)), Name: "Hall", Visited: i < 25, State: "cleared"})
	}
	for i := 0; i < 140; i++ {
		s.Doors = append(s.Doors, DoorState{ID: fmt.Sprintf("door-%d", i), Position: Vec2{X: float32(i%20) * 4.12, Y: float32(i/20) * 6.51}, Width: 4, Closed: i%3 == 0})
	}
	return s
}

func BenchmarkWireDatagram(b *testing.B) {
	input := Datagram{RunID: 7, Input: &Input{Sequence: 10, Move: Vec2{X: 1}, Aim: Vec2{Y: 1}}}
	snapshot := benchmarkPartySnapshot()
	encInput, err := EncodeDatagram(input)
	if err != nil {
		b.Fatal(err)
	}
	encSnapshot, err := EncodeDatagram(Datagram{Snapshot: &snapshot})
	if err != nil {
		b.Fatal(err)
	}
	b.Run("encode-input", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := EncodeDatagram(input); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("decode-input", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := DecodeDatagram(encInput); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("encode-party-snapshot-packets", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := EncodeSnapshotPackets(snapshot); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("decode-party-snapshot", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := DecodeDatagram(encSnapshot); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestDatagramEncodingConcurrentIsolation(t *testing.T) {
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			var first, preserved []byte
			for i := 0; i < 24; i++ {
				want := Datagram{RunID: uint64(worker + 1), Input: &Input{Sequence: uint32(worker*100 + i + 1), Move: Vec2{X: float32(worker) / 8}, Aim: Vec2{Y: 1}}}
				data, err := EncodeDatagram(want)
				if err != nil {
					t.Errorf("worker %d encode: %v", worker, err)
					return
				}
				if i == 0 {
					first, preserved = data, append([]byte(nil), data...)
				}
				got, err := DecodeDatagram(data)
				if err != nil || got.RunID != want.RunID || got.Input == nil || *got.Input != *want.Input {
					t.Errorf("worker %d packet mixed: %+v %v", worker, got, err)
					return
				}
			}
			if !bytes.Equal(first, preserved) {
				t.Errorf("worker %d: subsequent encodes mutated earlier packet", worker)
			}
		}(worker)
	}
	wg.Wait()
}

// Repeatedly switch between small input and larger snapshot frames, then
// compare to a fresh independent zlib stream at the original compression
// level. No cross-packet dictionary or signature changes are permitted.
func TestPooledDatagramsMatchIndependentZlib(t *testing.T) {
	snapshot := benchmarkPartySnapshot()
	for i := 1; i <= 12; i++ {
		input := Datagram{RunID: 7, Input: &Input{Sequence: uint32(i), Move: Vec2{Y: 1}, Aim: Vec2{X: 1}}}
		snapshot.Tick++
		for _, datagram := range []Datagram{input, {Snapshot: &snapshot}} {
			packet, err := EncodeDatagram(datagram)
			if err != nil {
				t.Fatal(err)
			}
			zr, err := zlib.NewReader(bytes.NewReader(packet))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(zr)
			_ = zr.Close()
			if err != nil {
				t.Fatal(err)
			}
			// A fresh writer exactly reproduces the compressed wire bytes of
			// the same gob frame, despite reuse across different sizes.
			var expected bytes.Buffer
			zw, err := zlib.NewWriterLevel(&expected, zlib.BestSpeed)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := zw.Write(raw); err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(packet, expected.Bytes()) {
				t.Fatalf("compression stream differs on iteration %d", i)
			}
			got, err := DecodeDatagram(packet)
			if err != nil {
				t.Fatal(err)
			}
			if datagram.Input != nil {
				if got.Input == nil || *got.Input != *input.Input || got.RunID != input.RunID {
					t.Fatal("input round trip")
				}
			} else if got.Snapshot == nil || got.Snapshot.Tick != snapshot.Tick || got.Snapshot.RunID != snapshot.RunID || len(got.Snapshot.Rooms) != len(snapshot.Rooms) {
				t.Fatal("snapshot round trip")
			}
		}
	}
}

// Invalid compressed data, valid zlib containing invalid gob, truncated
// streams and over-limit decompressed payloads must not poison subsequent
// independent datagrams.
func TestDatagramReaderRecoversAfterMalformedAndLimit(t *testing.T) {
	input := Datagram{RunID: 8, Input: &Input{Sequence: 11, Move: Vec2{X: 1}, Aim: Vec2{Y: 1}}}
	valid, err := EncodeDatagram(input)
	if err != nil {
		t.Fatal(err)
	}
	var invalidGob bytes.Buffer
	zw := zlib.NewWriter(&invalidGob)
	if _, err := zw.Write([]byte("not a gob frame")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	// The wire limit concerns decompressed gob bytes, regardless of how
	// tiny the compressed payload is.
	tooLarge := Datagram{Snapshot: &Snapshot{RunID: 8, Tick: 1, Players: []PlayerState{{Name: strings.Repeat("x", MaxFrameSize+1024)}}}}
	overLimit, err := EncodeDatagram(tooLarge)
	if err != nil {
		t.Fatal(err)
	}
	for i, malformed := range [][]byte{[]byte("bad zlib"), valid[:len(valid)/2], invalidGob.Bytes(), overLimit} {
		if _, err := DecodeDatagram(malformed); err == nil {
			t.Fatalf("malformed or over-limit packet accepted: %d", i)
		}
		got, err := DecodeDatagram(valid)
		if err != nil || got.Input == nil || *got.Input != *input.Input || got.RunID != input.RunID {
			t.Fatalf("valid datagram failed after invalid %d: %+v %v", i, got, err)
		}
	}
	// Earlier decoded entities and packets cannot alias a reused reader's
	// compressed input or decompression scratch buffer.
	snapshot := benchmarkPartySnapshot()
	packet, err := EncodeDatagram(Datagram{Snapshot: &snapshot})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDatagram(packet)
	if err != nil || got.Snapshot == nil {
		t.Fatal("snapshot decode", err)
	}
	for i := range packet {
		packet[i] = 0
	}
	if _, err := DecodeDatagram(valid); err != nil {
		t.Fatal(err)
	}
	if got.Snapshot.RunID != snapshot.RunID || len(got.Snapshot.Doors) != len(snapshot.Doors) {
		t.Fatal("earlier decoded snapshot mutated by packet reuse")
	}
}
