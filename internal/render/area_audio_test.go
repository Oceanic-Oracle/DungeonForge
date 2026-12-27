package render

import (
	"math"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func TestSoundRainWaves(t *testing.T) {
	for _, upgraded := range []bool{false, true} {
		w, err := simulation.NewWorldWithLayout(42, dungeon.TrainingLayout(42))
		if err != nil {
			t.Fatal(err)
		}
		if err := w.AddPlayer(1, "ranger", p.Ranger); err != nil {
			t.Fatal(err)
		}
		h := w.Players[1]
		h.Position = p.Vec2{}
		h.Skills[p.SlotQ] = p.Rain
		count := 8
		if upgraded {
			count = 10
			for _, rarity := range []string{"Epic", "Legendary"} {
				h.Upgrades[p.Upgrade{Ability: p.Rain, Rarity: rarity}] = true
			}
		}
		var events actionSounds
		events.join(w.Snapshot())
		w.Step(config.FixedDelta)
		target := p.Vec2{X: 2}
		if err := w.ApplyAction(1, p.Action{Sequence: 1, Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: target}); err != nil {
			t.Fatal(err)
		}
		cast := w.Tick
		var shots, waves int
		play := func(c actionCue) {
			if c.id == cueID(p.Rain) {
				shots++
				return
			}
			waves++
			want := rainImpactCue
			if upgraded && waves == count {
				want = rainFinalCue
			}
			due := cast + uint64(waves*config.VolleyTicks)
			if c.position != target || c.id != want || w.Tick < due || w.Tick-due > 2*p.SnapshotEvery {
				t.Fatalf("wave %d at %d, want %s at %d near %v, got %+v", waves, w.Tick, want, due, target, c)
			}
		}
		for w.Tick < cast+uint64((count+1)*config.VolleyTicks) {
			w.Step(config.FixedDelta)
			if w.Tick%p.SnapshotEvery != 0 || w.Tick == cast+config.VolleyTicks {
				continue // drop the first landing packet
			}
			s := w.Snapshot()
			events.observe(s, play)
			events.observe(s, play)
		}
		if shots != 1 || waves != count {
			t.Fatalf("got %d casts, %d of %d waves", shots, waves, count)
		}
	}
}

func TestSoundRainNoReplay(t *testing.T) {
	z := p.Area{Skill: p.Rain, CastTick: 10, VolleyCount: 8}
	var events actionSounds
	play := func(c actionCue) { t.Fatalf("unexpected sound %+v", c) }
	events.observe(p.Snapshot{Tick: 55, Areas: []p.Area{z}}, play)
	events.observe(p.Snapshot{Tick: 56, Areas: []p.Area{z}}, play)
	events.observe(p.Snapshot{Tick: 125, Areas: []p.Area{z}}, play)
	events.observe(p.Snapshot{Tick: 128}, play)
	events.observe(p.Snapshot{Tick: 130}, play)
	events.join(p.Snapshot{Tick: 129, Areas: []p.Area{z}})
	events.observe(p.Snapshot{Tick: 131, RunID: 2}, play)
}

func TestSoundAreaBeats(t *testing.T) {
	var events actionSounds
	var got []cueID
	play := func(c actionCue) { got = append(got, c.id) }
	for tick := uint64(0); tick <= 40; tick += 2 {
		s := p.Snapshot{Tick: tick, Areas: []p.Area{
			{Skill: p.SeraphDescent, VolleyCount: int(tick / 12)},
			{Skill: p.VotiveThread, VolleyCount: int(tick / 21)},
			{Skill: p.JudgmentBell, VolleyCount: (int(tick) + 4) / 20},
			{Skill: p.Earthsplitter, Path: []p.Vec2{{X: 1}, {X: 2}}, StrongFinal: true},
		}, LightPulses: []p.LightPulse{
			{Skill: p.Sanctuary, Tick: 1, Grant: true},
			{Skill: p.HolyFire, Tick: 6},
			{Skill: p.Sanctuary, Tick: 30},
		}}
		events.observe(s, play)
	}
	want := []cueID{stoneImpactCue, fireImpactCue, stoneImpactCue, wingBeatCue, stoneImpactCue, bellImpactCue,
		stoneImpactCue, threadPulseCue, wingBeatCue, sanctuaryPulseCue, seraphImpactCue, bellImpactCue}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestSoundVariations(t *testing.T) {
	bank := readRoomSamples()
	if len(bank[fleshSound][0]) == 0 || len(bank[fleshSound][1]) == 0 {
		t.Fatal("missing body impacts")
	}
	audio := gameAudio{plays: make(map[cueID]uint32)}
	ids := []cueID{rainFinalCue, sanctuaryPulseCue, fireImpactCue, threadPulseCue, bellImpactCue, wingBeatCue, seraphImpactCue}
	for base, variants := range combatVariants {
		ids = append(ids, variants...)
		var prev cueID
		for range len(variants) + 1 {
			id, _ := audio.nextSound(base)
			if id == prev || !slices.Contains(variants, id) {
				t.Fatal(base, id, prev)
			}
			prev = id
		}
	}
	for _, id := range ids {
		pcm := effectPCM(id, bank)
		var energy, peak float64
		for _, x := range pcm {
			energy += float64(x * x)
			peak = max(peak, math.Abs(float64(x)))
		}
		if energy < 1 || math.IsNaN(energy) || peak >= 1 || pcm[len(pcm)-1] != 0 {
			t.Fatalf("%s energy %g peak %g", id, energy, peak)
		}
		t.Logf("%s %.0fms energy %.2f peak %.2f", id, 1000*float64(len(pcm))/sampleRate, energy, peak)
	}
}
