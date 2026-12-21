package render

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"math"
	"testing"
	"time"
)

func TestThunderClock(t *testing.T) {
	for _, fps := range []int{30, 60} {
		interp := view.NewInterpolator()
		now := time.Unix(1, 0)
		var prev float64
		for tick := uint64(120); tick <= 194; tick += 2 {
			interp.Add(protocol.Snapshot{Tick: tick}, now)
			if tick > 120 {
				for j := 0; j < fps/15; j++ {
					s := interp.Sample(1, now.Add(time.Duration(j)*time.Second/time.Duration(fps)))
					current := swarmTime(s)
					if prev > 0 && math.Abs(current-prev-30./float64(fps)) > .00001 {
						t.Fatal(fps, prev, current)
					}
					prev = current
				}
			}
			now = now.Add(time.Second / 15)
		}
	}
}
func TestThunderPreview(t *testing.T) {
	interp := view.NewInterpolator()
	now := time.Unix(1, 0)
	a := protocol.TraitArea{Source: 9, Kind: protocol.ThunderMark, Start: 120, Until: 156}
	interp.Add(protocol.Snapshot{Tick: 136, TraitAreas: []protocol.TraitArea{a}}, now)
	a.Locked = true
	a.Position.X = .3
	a.Strikes = []protocol.StormStrike{{Warn: 156, Hit: 177}}
	now = now.Add(time.Second / 15)
	interp.Add(protocol.Snapshot{Tick: 138, TraitAreas: []protocol.TraitArea{a}}, now)
	if d := interp.Sample(1, now.Add(time.Second/30)).TraitAreas[0].Position.X; math.Abs(float64(d-.15)) > .001 {
		t.Fatal(d)
	}
	if interp.Latest().TraitAreas[0].Position != a.Position {
		t.Fatal("mutated snapshot")
	}
	interp.Add(protocol.Snapshot{Tick: 140, TraitAreas: []protocol.TraitArea{a}}, now.Add(time.Second/15))
	locked := interp.Sample(1, now.Add(time.Second/15)).TraitAreas[0]
	if locked.Position != a.Position || locked.Strikes[0] != a.Strikes[0] {
		t.Fatal(locked)
	}
	if thunderFlash(0) <= thunderFlash(4) || thunderFlash(4) <= thunderFlash(3) || thunderFlash(8) != 0 {
		t.Fatal("flash timing")
	}
}

func TestThunderSounds(t *testing.T) {
	for stage := range 4 {
		samples := thunderSamples(stage)
		if len(samples)%blockSize != 0 {
			t.Fatal("partial audio block")
		}
		var early, late float64
		for i, s := range samples {
			if math.Abs(float64(s)) > 1 || math.IsNaN(float64(s)) {
				t.Fatal(stage, i, s)
			}
			if i < sampleRate/5 {
				early += float64(s * s)
			}
			if i >= sampleRate*4/5 && i < sampleRate {
				late += float64(s * s)
			}
		}
		if early == 0 || stage == 0 && late <= early || stage != 0 && late >= early {
			t.Fatal(stage, early, late)
		}
	}
}

func TestStormPacketLoss(t *testing.T) {
	now := time.Unix(1, 0)
	interp := view.NewInterpolator()
	a := protocol.TraitArea{CastID: 88, Kind: protocol.ThunderMark, Locked: true, Start: 120, Until: 156, Active: true}
	for j := uint64(0); j < 3; j++ {
		a.Strikes = append(a.Strikes, protocol.StormStrike{Position: protocol.Vec2{X: float32(j + 1)}, Warn: 156 + j, Hit: 177 + j})
	}
	last := map[uint64]float32{}
	for tick := uint64(170); tick < 192; tick++ {
		if tick%2 == 0 && tick != 178 {
			interp.Add(protocol.Snapshot{Tick: tick, TraitAreas: []protocol.TraitArea{a}}, now)
		}
		frame := interp.Sample(1, now)
		stormFlashes(frame, func(pos protocol.Vec2, f, size float32, seed uint64) {
			if pos != a.Strikes[seed-88-177].Position {
				t.Fatal(pos)
			}
			if prev, ok := last[seed]; ok && f > prev {
				t.Fatal("replayed flash", seed, prev, f)
			}
			last[seed] = f
		})
		now = now.Add(time.Second / 30)
	}
	if len(last) != 3 {
		t.Fatal(last)
	}
}
