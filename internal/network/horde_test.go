package network

import (
	"context"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"reflect"
	"testing"
	"time"
)

func TestHordeQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	// Put the generated plan at the first gate to avoid scripting unrelated fights.
	first := g.Layout.Rooms[1]
	for _, r := range g.Layout.Rooms {
		if len(r.Waves) == 0 {
			continue
		}
		first.Spawns, r.Spawns = r.Spawns, first.Spawns
		first.Waves, r.Waves = r.Waves, nil
		for _, wave := range first.Waves {
			for i, p := range wave.Points {
				wave.Points[i] = p.Sub(r.Bounds.Center()).Add(first.Bounds.Center())
			}
		}
		r.Spawns[0].Position = r.Bounds.Center()
	}
	s.layout = g.Layout
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go s.Serve(ctx)
	connect := func(class protocol.ClassID) *Client {
		c, err := Connect(ctx, s.Addr(), string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	host, peer := connect(protocol.Guardian), connect(protocol.Ranger)
	runner := connect(protocol.Cleric)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	var seq uint32
	a := waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		if s.Wave.Phase != "" {
			return true
		}
		seq++
		if err := runner.SendInput(protocol.Input{Sequence: seq, Move: protocol.Vec2{Y: 1}}); err != nil {
			t.Fatal(err)
		}
		return false
	})
	if a.Wave.Phase != protocol.WaveActive || len(a.Enemies) != first.Waves[0].Count[2] {
		t.Fatal(a.Wave, len(a.Enemies))
	}
	for _, e := range a.Enemies {
		if e.State != protocol.Emerging || e.ImpactTick != 0 {
			t.Fatal(e)
		}
	}
	check := func(c *Client) {
		b := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Wave.Phase != "" })
		if !reflect.DeepEqual(b.Wave, protocol.WaveState{RoomID: first.ID, Phase: protocol.WaveActive}) || len(b.Enemies) != len(a.Enemies) {
			t.Fatal(b.Wave)
		}
		for _, e := range b.Enemies {
			if e.PhaseTick != a.Enemies[0].PhaseTick || e.State != protocol.Emerging {
				t.Fatal("lost emergence", e)
			}
		}
	}
	check(peer)
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	check(connect(protocol.Ranger))
}

func TestMazeHordeQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(protocol.Cleric), connect(protocol.Guardian)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	var arena *dungeon.Room
	pause(host, func(room *party) {
		w := room.world
		h := w.Players[host.PlayerID()]
		h.Resources.Ordinary = 0
		h.Resources.MaxOrdinary = 5
		for _, r := range w.Dungeon.Rooms {
			if len(r.Waves) > 0 {
				arena = r
				h.Position = r.Bounds.Center()
				break
			}
		}
	})
	var after uint64
	for i, plan := range arena.Waves {
		active := func(s protocol.Snapshot) bool {
			if s.Tick <= after || s.Wave.Phase != protocol.WaveActive {
				return false
			}
			for _, e := range s.Enemies {
				if !e.Dead && e.State == protocol.Emerging {
					return true
				}
			}
			return false
		}
		for _, c := range []*Client{host, peer} {
			snap := waitSnapshot(t, c, active)
			count := 0
			for _, e := range snap.Enemies {
				if !e.Dead {
					count++
				}
			}
			if count != plan.Count[1] || len(snap.Chests) != 0 || !reflect.DeepEqual(snap.Wave, protocol.WaveState{RoomID: arena.ID, Phase: protocol.WaveActive, Number: i + 1}) {
				t.Fatal(i, count, snap.Wave)
			}
		}
		pause(host, func(room *party) {
			w := room.world
			if w.Players[host.PlayerID()].Resources.Ordinary != 0 {
				t.Fatal("early recovery")
			}
			for _, e := range w.Enemies {
				e.HP = 0
				e.Dead = true
			}
			w.Step(config.FixedDelta)
			after = w.Tick
		})
		if i+1 == len(arena.Waves) {
			break
		}
		empty := func(s protocol.Snapshot) bool { return s.Tick >= after && s.Wave.Phase == protocol.WavePause }
		snap := waitSnapshot(t, host, empty)
		if len(snap.Chests) != 0 || snap.WaitingForReward || !reflect.DeepEqual(snap.Wave, protocol.WaveState{RoomID: arena.ID, Phase: protocol.WavePause, Number: i + 1}) {
			t.Fatal("empty pause cleared")
		}
		if i == 0 {
			peer.Close()
			waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
			peer = connect(protocol.Guardian)
			back := waitSnapshot(t, peer, empty)
			if !reflect.DeepEqual(snap.Wave, back.Wave) {
				t.Fatal("lost encounter")
			}
		}
		pause(host, func(room *party) {
			w := room.world
			for w.Tick < after+plan.Pause {
				w.Step(config.FixedDelta)
			}
		})
	}
	for _, c := range []*Client{host, peer} {
		s := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Wave.Phase == protocol.WaveComplete })
		if len(s.Chests) != 1 || s.Chests[0].Room != s.Wave.RoomID || !reflect.DeepEqual(s.Wave, protocol.WaveState{RoomID: arena.ID, Phase: protocol.WaveComplete, Number: len(arena.Waves)}) {
			t.Fatal(s.Chests)
		}
	}
	pause(host, func(room *party) {
		for range 4 {
			room.world.Step(config.FixedDelta)
		}
		if room.world.Players[host.PlayerID()].Resources.Ordinary != 2 {
			t.Fatal("expected exactly one recovery")
		}
	})
}
