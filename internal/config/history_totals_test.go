package config

import (
	"reflect"
	"testing"

	p "dungeonforge/internal/protocol"
)

// A long lifetime history contains large totals alongside small actual
// health changes, each recorded as float32. Reordering those additions at
// float32 precision used to change the displayed decimal digits every frame.
func TestHistoryTotalsStableAcrossLongMapReorders(t *testing.T) {
	classes := []p.ClassID{p.Guardian, p.Ranger, p.Cleric}
	var records []RunRecord
	for i := 0; i < 148; i++ {
		v := RunRecord{
			RunID: uint64(i + 1),
			Won:   i%4 != 0, Seconds: 500 + i, Rooms: 3 + i%17, Morgrave: i % 2, Lich: i % 3 / 2,
			Hero: p.HeroStats{
				Class:      classes[(i/2)%len(classes)],
				SkillStats: p.SkillStats{Casts: i + 1, Kills: i % 7, Damage: float32(i%11+1) / 32, Healing: float32(i%5+1) / 64, Blocked: float32(i%13+1) / 128},
				Taken:      float32(i%9+1) / 32, BossDamage: float32(i%7+1) / 64,
				Deaths: i % 2, Relics: i % 4, Mimics: i % 3,
			},
		}
		if i < 6 { // large accumulated runs in every class bucket
			v.Hero.Damage += 1000000
			v.Hero.Taken += 500000
			v.Hero.Healing += 250000
			v.Hero.Blocked += 125000
			v.Hero.BossDamage += 1000000
		}
		records = append(records, v)
	}
	// Exact reference for these finite binary fractions, computed from the
	// source slice in a fixed order (not from the production history map).
	reference := func(class p.ClassID) Career {
		var want Career
		var sums [5]float64
		for _, r := range records {
			if class != "" && r.Hero.Class != class {
				continue
			}
			want.Runs++
			if r.Won {
				want.Wins++
				if want.Best == 0 || r.Seconds < want.Best {
					want.Best = r.Seconds
				}
			}
			want.Seconds += r.Seconds
			want.Rooms += r.Rooms
			want.Morgrave += r.Morgrave
			want.Lich += r.Lich
			want.Hero.Kills += r.Hero.Kills
			want.Hero.Deaths += r.Hero.Deaths
			want.Hero.Relics += r.Hero.Relics
			want.Hero.Mimics += r.Hero.Mimics
			for i, n := range [5]float32{r.Hero.Damage, r.Hero.Taken, r.Hero.Healing, r.Hero.Blocked, r.Hero.BossDamage} {
				sums[i] += float64(n)
			}
		}
		want.Hero.Damage, want.Hero.Taken, want.Hero.Healing, want.Hero.Blocked, want.Hero.BossDamage = float32(sums[0]), float32(sums[1]), float32(sums[2]), float32(sums[3]), float32(sums[4])
		return want
	}
	// Forward, reversed and scrambled insertion orders plus repeated Go map
	// iterations exercise adverse float rounding without sorting production.
	for _, order := range []func(int) int{func(i int) int { return i }, func(i int) int { return len(records) - 1 - i }, func(i int) int { return (i*53 + 17) % len(records) }} {
		h := History{}
		for i := range records {
			r := records[order(i)]
			h[r.RunID] = r
		}
		// The index permutation must cover every source row without inventing
		// a different filter population.
		if len(h) != len(records) {
			t.Fatalf("bad test permutation: %d/%d", len(h), len(records))
		}
		for _, class := range append([]p.ClassID{""}, classes...) {
			want := reference(class)
			for i := 0; i < 100; i++ {
				got := h.Summary(class)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("class %q iteration %d: got %+v want %+v", class, i, got, want)
				}
			}
		}
	}
}
