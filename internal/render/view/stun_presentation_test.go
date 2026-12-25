package view

import (
	"math"
	"testing"
	"time"

	p "dungeonforge/internal/protocol"
)

// Actual stamped environment/source-zero, hostile spearman and boss timers
// share [Start,End) on the buffered world clock. This is purely cosmetic:
// local input continues using the unchanged current authoritative packet.
func TestPlayerStunPresentationActualSourcesAndExpiry(t *testing.T) {
	for _, source := range []p.EntityID{0, 55, 99} {
		now := time.Now()
		i := NewInterpolator()
		k := &p.KingState{ID: 99}
		healthy := p.PlayerState{ID: 1, Resources: p.Resources{HP: 100, MaxHP: 100}}
		h := healthy
		h.Conditions = &p.Conditions{}
		const start, end = uint64(101), uint64(124)
		h.Conditions[p.Stun] = p.ConditionTimer{Source: source, Start: start, End: end}
		h.StunnedUntil = float32(end) / p.TickRate
		ghost := h
		ghost.ID = 2
		clearGhost := healthy
		clearGhost.ID = 2
		i.Add(p.Snapshot{Tick: 100, RunID: 1, King: k, Players: []p.PlayerState{healthy}, Ghosts: []p.PlayerState{clearGhost}}, now)
		i.Add(p.Snapshot{Tick: 102, RunID: 1, King: k, Players: []p.PlayerState{h}, Ghosts: []p.PlayerState{ghost}}, now)
		check := func(raw p.Snapshot) {
			t.Helper()
			got := i.PlayerStunPresentation(raw)
			want := float32(0)
			if float64(start) <= raw.SwarmTick && raw.SwarmTick < float64(end) {
				want = float32(float64(end)-raw.SwarmTick) / p.TickRate
			}
			drawNow := float32(raw.Tick)/p.TickRate + raw.FrameOffset
			for _, q := range append(append([]p.PlayerState(nil), got.Players...), got.Ghosts...) {
				actual := max(float32(0), q.StunnedUntil-drawNow)
				if math.Abs(float64(actual-want)) > 1e-5 {
					t.Fatalf("src=%d tick=%.3f hero=%d got %.6f want %.6f", source, raw.SwarmTick, q.ID, actual, want)
				}
			}
			if source == k.ID {
				king := i.KingStunPresentation(raw)
				if king.Players[0].StunnedUntil != got.Players[0].StunnedUntil || king.Ghosts[0].StunnedUntil != got.Ghosts[0].StunnedUntil {
					t.Fatal("Morgrave stun presentation regressed")
				}
			}
			// Neither the stored packet nor the input-facing sample changed.
			if raw.Players[0].StunnedUntil != i.Latest().Players[0].StunnedUntil || raw.Ghosts[0].StunnedUntil != i.Latest().Ghosts[0].StunnedUntil {
				t.Fatal("presentation altered packet")
			}
			if raw.Players[0].Conditions != got.Players[0].Conditions {
				t.Fatal("authoritative conditions replaced")
			}
		}
		for _, alpha := range []float64{0, .4, .5, .75, 1} {
			check(i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha))))
		}
		i.Add(p.Snapshot{Tick: end - 1, RunID: 1, King: k, Players: []p.PlayerState{h}, Ghosts: []p.PlayerState{ghost}}, now)
		i.Add(p.Snapshot{Tick: end + 1, RunID: 1, King: k, Players: []p.PlayerState{healthy}, Ghosts: []p.PlayerState{clearGhost}}, now)
		for _, alpha := range []float64{0, .25, .5, .75, 1} {
			check(i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha))))
		}
	}
}

func TestPlayerStunPresentationLegacyAndRunIsolation(t *testing.T) {
	i := NewInterpolator()
	now := time.Now()
	h := p.PlayerState{ID: 1, Conditions: &p.Conditions{}, StunnedUntil: 9}
	h.Conditions[p.Stun] = p.ConditionTimer{Start: 5, End: 270}
	i.Add(p.Snapshot{Tick: 10, RunID: 1, Training: p.TrainingState{Epoch: 1}, Players: []p.PlayerState{h}}, now)
	h.Conditions = nil
	h.StunnedUntil = 0
	i.Add(p.Snapshot{Tick: 11, RunID: 1, Training: p.TrainingState{Epoch: 2}, Players: []p.PlayerState{h}}, now)
	got := i.PlayerStunPresentation(i.Sample(1, now))
	if got.Players[0].StunnedUntil != 0 {
		t.Fatal("stale stun crossed practice reset")
	}
	legacy := p.Snapshot{SwarmTick: 11, Tick: 12, Players: []p.PlayerState{{ID: 1, StunnedUntil: 4}}}
	if i.PlayerStunPresentation(legacy).Players[0].StunnedUntil != 4 {
		t.Fatal("unstamped legacy deadline changed")
	}
}
