package protocol

import (
	"encoding/binary"
	"fmt"
)

const snapshotChunkSize = MaxDatagramSize - 24

var fragmentMagic = [4]byte{'D', 'F', 'R', '2'}

func EncodeSnapshotPackets(snapshot Snapshot) ([][]byte, error) {
	encoded, err := EncodeDatagram(Datagram{Snapshot: &snapshot})
	if err != nil {
		return nil, err
	}
	if len(encoded) <= MaxDatagramSize {
		return [][]byte{encoded}, nil
	}
	count := (len(encoded) + snapshotChunkSize - 1) / snapshotChunkSize
	if count > 64 {
		return nil, fmt.Errorf("snapshot requires %d fragments", count)
	}
	packets := make([][]byte, 0, count)
	for index := 0; index < count; index++ {
		end := (index + 1) * snapshotChunkSize
		if end > len(encoded) {
			end = len(encoded)
		}
		packet := make([]byte, 24+end-index*snapshotChunkSize)
		copy(packet[:4], fragmentMagic[:])
		binary.BigEndian.PutUint64(packet[4:12], snapshot.Tick)
		binary.BigEndian.PutUint16(packet[12:14], uint16(index))
		binary.BigEndian.PutUint16(packet[14:16], uint16(count))
		binary.BigEndian.PutUint64(packet[16:24], snapshot.RunID)
		copy(packet[24:], encoded[index*snapshotChunkSize:end])
		packets = append(packets, packet)
	}
	return packets, nil
}

func decodeSnapshotFragment(data []byte) (*SnapshotFragment, bool, error) {
	if len(data) < 4 || string(data[:4]) != string(fragmentMagic[:]) {
		return nil, false, nil
	}
	if len(data) <= 24 || len(data) > MaxDatagramSize {
		return nil, true, fmt.Errorf("invalid snapshot fragment size")
	}
	index, count := binary.BigEndian.Uint16(data[12:14]), binary.BigEndian.Uint16(data[14:16])
	if count == 0 || count > 64 || index >= count {
		return nil, true, fmt.Errorf("invalid snapshot fragment header")
	}
	fragment := &SnapshotFragment{RunID: binary.BigEndian.Uint64(data[16:24]), Tick: binary.BigEndian.Uint64(data[4:12]), Index: index, Count: count, Data: append([]byte(nil), data[24:]...)}
	return fragment, true, nil
}

type SnapshotAssembler struct {
	runID    uint64
	tick     uint64
	parts    [][]byte
	received int
}

func (a *SnapshotAssembler) Push(fragment SnapshotFragment) (*Snapshot, bool, error) {
	if fragment.Count == 0 || fragment.Count > 64 || fragment.Index >= fragment.Count || len(fragment.Data) == 0 || len(fragment.Data) > snapshotChunkSize {
		return nil, false, fmt.Errorf("invalid snapshot fragment")
	}
	// Datagram fragments can cross snapshot boundaries. Once a newer frame
	// of this run has started arriving, delayed older fragments must not
	// discard its progress or resurrect a frame that has already expired.
	// Keep one bounded latest assembly, including after a completion.
	if a.parts != nil && a.runID == fragment.RunID && fragment.Tick < a.tick {
		return nil, false, nil
	}
	if a.runID != fragment.RunID || a.tick != fragment.Tick || len(a.parts) != int(fragment.Count) {
		a.runID = fragment.RunID
		a.tick = fragment.Tick
		a.parts = make([][]byte, fragment.Count)
		a.received = 0
	}
	if a.parts[fragment.Index] != nil {
		return nil, false, nil
	}
	a.parts[fragment.Index] = append([]byte(nil), fragment.Data...)
	a.received++
	if a.received != len(a.parts) {
		return nil, false, nil
	}
	var encoded []byte
	for _, part := range a.parts {
		encoded = append(encoded, part...)
	}
	datagram, err := DecodeDatagram(encoded)
	if err != nil {
		return nil, false, err
	}
	if datagram.Snapshot == nil || datagram.Snapshot.RunID != a.runID || datagram.Snapshot.Tick != a.tick {
		return nil, false, fmt.Errorf("fragmented datagram has no snapshot")
	}
	return datagram.Snapshot, true, nil
}
