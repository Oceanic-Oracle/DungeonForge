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
	if a.Wave.Phase != protocol.WaveWarning || len(a.Wave.Warnings) != 4 || len(a.Enemies) != 0 {
		t.Fatal(a.Wave)
	}
	check := func(c *Client) {
		b := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Wave.Phase != "" })
		if !reflect.DeepEqual(a.Wave, b.Wave) || len(b.Enemies) != 0 {
			t.Fatal(b.Wave)
		}
	}
	check(peer)
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	back := connect(protocol.Ranger)
	check(back)
	for _, c := range []*Client{host, back} {
		b := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Wave.Phase == protocol.WaveActive })
		if len(b.Wave.Warnings) != 0 || len(b.Enemies) != 4 || b.Wave.Number != 1 {
			t.Fatal(b.Wave)
		}
		for _, e := range b.Enemies {
			if e.Kind != protocol.BoneRat {
				t.Fatal("future enemy")
			}
		}
	}
}

func TestMazeHordeQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(protocol.Cleric), connect(protocol.Guardian)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	pause(host, func(room *party) {
		w := room.world
		h := w.Players[host.PlayerID()]
		h.Resources.Ordinary = 0
		h.Resources.MaxOrdinary = 5
		for _, r := range w.Dungeon.Rooms {
			if len(r.Waves) > 0 {
				h.Position = r.Bounds.Center()
				break
			}
		}
	})
	for i, count := range []int{6, 8, 11} {
		n := i + 1
		warning := func(s protocol.Snapshot) bool { return s.Wave.Number == n && s.Wave.Phase == protocol.WaveWarning }
		snap := waitSnapshot(t, host, warning)
		if len(snap.Wave.Warnings) != count || len(snap.Chests) != 0 {
			t.Fatal(snap.Wave)
		}
		if n == 3 {
			peer.Close()
			waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
			peer = connect(protocol.Guardian)
			if back := waitSnapshot(t, peer, warning); !reflect.DeepEqual(snap.Wave, back.Wave) {
				t.Fatal("lost wave")
			}
		}
		pause(host, func(room *party) {
			w := room.world
			for w.Tick < snap.Wave.NextTick {
				w.Step(config.FixedDelta)
			}
		})
		active := waitSnapshot(t, peer, func(s protocol.Snapshot) bool { return s.Wave.Number == n && s.Wave.Phase == protocol.WaveActive })
		alive := 0
		for _, e := range active.Enemies {
			if !e.Dead {
				alive++
			}
		}
		if alive != count {
			t.Fatal(n, alive)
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
			if n < 3 {
				for j := 0; j < 60; j++ {
					w.Step(config.FixedDelta)
				}
			}
		})
	}
	for _, c := range []*Client{host, peer} {
		s := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Wave.Phase == protocol.WaveComplete })
		if len(s.Chests) != 1 || s.Chests[0].Room != s.Wave.RoomID {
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
