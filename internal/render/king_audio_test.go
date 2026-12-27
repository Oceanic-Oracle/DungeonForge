package render

import (
	"math"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestKingSoundRoar(t *testing.T) {
	e := p.EnemyState{ID: 8, Kind: p.Morgrave, RoomID: "crypt", Position: p.Vec2{X: 18}}
	h := p.PlayerState{RoomID: e.RoomID}
	k := p.KingState{ID: e.ID, Phase: 2, Action: p.Roar, Start: 52, End: 100}
	s := p.Snapshot{Tick: 106, SwarmTick: 99.5, King: &k, Enemies: []p.EnemyState{e}}
	frame := func() kingSound { return kingSoundFrame(morgraveClock(s), h, p.Vec2{X: 1}) }
	if frame().id != "" {
		t.Fatal("cry during wind-up")
	}
	k.Action, k.LastAction, k.Contact, k.Start, k.End = p.Recover, p.Roar, 100, 100, 100+config.KingRoarRecover
	if frame().id != "" {
		t.Fatal("server contact ahead of the visible wave")
	}
	s.SwarmTick = 101.5
	f := frame()
	if f.id != kingRoarCue || f.level <= 0 || !f.startsAfter(99, 101) {
		t.Fatal("missing room-wide cry after crossing contact", f)
	}
	if f.startsAfter(101, 101) || f.startsAfter(101, 103) || f.startsAfter(90, 110) {
		t.Fatal("replayed cry on repeat, join or stale contact")
	}
	h.RoomID = "elsewhere"
	if frame().id != "" {
		t.Fatal("cry outside the arena")
	}
	h.RoomID = e.RoomID
	s.Enemies[0].Dead = true
	if frame().id != "" {
		t.Fatal("dead boss still crying")
	}
}

func TestKingSoundRush(t *testing.T) {
	e := p.EnemyState{ID: 7, Kind: p.Morgrave, RoomID: "crypt", Position: p.Vec2{X: -6}}
	h := p.PlayerState{RoomID: e.RoomID}
	k := p.KingState{ID: e.ID, Phase: 2, Action: p.Pounce, Pass: 1, Start: 90, End: 102, RunLength: 12}
	s := p.Snapshot{King: &k, Enemies: []p.EnemyState{e}}
	frame := func(tick uint64) kingSound {
		s.Tick = tick
		return kingSoundFrame(s, h, p.Vec2{X: 1})
	}
	left := frame(90)
	s.Enemies[0].Position.X = 3
	right := frame(99)
	if !left.startsAfter(89, 90) || left.pan <= .5 || right.pan >= .5 || right.level <= left.level || right.startsAfter(90, 99) {
		t.Fatal("crossing did not track the boss", left, right)
	}
	k.Start, k.End, k.Pass = 102, 110, 2
	next := frame(103)
	if !next.startsAfter(101, 103) || next.id == left.id {
		t.Fatal("missed reversal", next)
	}
	k.Pass = config.KingPounceCount
	if safe := frame(103); safe.level <= 0 || safe.level >= next.level || safe.pitch >= next.pitch {
		t.Fatal("safe return should be softer and lower", safe)
	}
	k.Action = p.KingLeap
	if frame(103).id != "" {
		t.Fatal("jump triggered a dash")
	}
}

func TestKingSoundPCM(t *testing.T) {
	bank := readRoomSamples()
	roar := effectPCM(kingRoarCue, bank)
	rush := effectPCM(kingRushCue, bank)
	alt := effectPCM(kingRushAltCue, bank)
	if len(roar) != config.KingRoarRecover*sampleRate/p.TickRate || slices.Equal(rush, alt) {
		t.Fatal("wrong cry duration or identical passes")
	}
	for i, pcm := range [][]float32{roar, rush, alt} {
		var energy, tail float64
		for j, x := range pcm {
			if math.IsNaN(float64(x)) || math.Abs(float64(x)) >= 1 {
				t.Fatalf("clip %d invalid sample at %d", i, j)
			}
			energy += float64(x * x)
			if j >= config.KingStun*sampleRate/p.TickRate {
				tail += float64(x * x)
			}
		}
		if energy < 1 || pcm[len(pcm)-1] != 0 {
			t.Fatal("silent or cut off clip", i)
		}
		if i == 0 && (tail == 0 || tail > .05*energy) {
			t.Fatal("the pickup should contain just a fading echo", tail)
		}
	}
}
