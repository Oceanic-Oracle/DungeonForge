package render

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	p "dungeonforge/internal/protocol"
)

func TestRoomMix(t *testing.T) {
	bank := readRoomSamples()
	for _, k := range []meleeSound{swingSound, metalSound, boneSound, thirdSound} {
		for _, data := range bank[k] {
			if len(data) < 4 {
				t.Fatal("missing environmental sample", k)
			}
		}
	}
	var left, right [blockSize]float32
	var file *os.File
	if path := os.Getenv("DUNGEONFORGE_AMBIENCE_PCM"); path != "" {
		var err error
		file, err = os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
	}
	m := newRoomMix(bank, 42)
	var peak, total, width float64
	const blocks = sampleRate * 40 / blockSize
	for range blocks {
		m.block(left[:], right[:], 1)
		var stereo [2 * blockSize]float32
		for j, l := range left {
			r := right[j]
			stereo[2*j], stereo[2*j+1] = l, r
			peak = max(peak, math.Abs(float64(l)), math.Abs(float64(r)))
			total += float64(l*l + r*r)
			width += float64((r - l) * (r - l))
		}
		if file != nil {
			if err := binary.Write(file, binary.LittleEndian, stereo); err != nil {
				t.Fatal(err)
			}
		}
	}
	rms := math.Sqrt(total / (blocks * 2 * blockSize))
	t.Logf("peak %.4f rms %.5f stereo difference %.3f", peak, rms, width/total)
	if math.IsNaN(peak) || peak >= .85 || rms < .004 || rms > .10 || width < total*.01 {
		t.Fatal("unexpected ambience level or stereo image")
	}
}

func TestRoomAudioDucking(t *testing.T) {
	m := newRoomMix(readRoomSamples(), 1)
	var l, r [blockSize]float32
	m.block(l[:], r[:], roomVolume(p.Snapshot{}))
	if m.gain <= 0 || m.gain >= .1 {
		t.Fatal("abrupt start", m.gain)
	}
	for range 60 {
		m.block(l[:], r[:], 1)
	}
	if m.gain < .95 {
		t.Fatal("quiet room never faded in", m.gain)
	}
	fight := p.Snapshot{Rooms: []p.RoomState{{State: "active"}}}
	for range 12 {
		m.block(l[:], r[:], roomVolume(fight))
	}
	if m.gain < .1 || m.gain > .5 {
		t.Fatal("combat mix", m.gain)
	}
	for range 24 {
		m.block(l[:], r[:], roomVolume(p.Snapshot{Victory: true}))
	}
	if m.gain > .001 || roomVolume(p.Snapshot{Defeat: true}) != 0 {
		t.Fatal("end of run", m.gain)
	}
}
