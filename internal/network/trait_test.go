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

func TestTraitModes(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	if s.UseTrait("trail") == nil {
		t.Fatal("overrode standard")
	}
	s.UseGenerated(false)
	if s.UseTrait("unknown") == nil {
		t.Fatal("unknown trait accepted")
	}
	for _, mode := range []string{"off", "trail", "thunder", "commander"} {
		if err := s.UseTrait(mode); err != nil {
			t.Fatal(err)
		}
		p, err := s.prepareParty()
		if err != nil {
			t.Fatal(err)
		}
		found := "off"
		for _, spawn := range p.world.Dungeon.Rooms[11].Spawns {
			if spawn.Trait != "" {
				found = string(spawn.Trait)
			}
		}
		if mode != found {
			t.Fatal(mode, found)
		}
	}
}

func TestTraitQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	first := g.Layout.Rooms[1]
	first.Spawns = []dungeon.Spawn{{Kind: protocol.SkeletonArcher, Trait: protocol.ThunderMark, Position: first.Bounds.Center()}}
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
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		if len(s.Enemies) > 0 {
			return true
		}
		seq++
		if err := runner.SendInput(protocol.Input{Sequence: seq, Move: protocol.Vec2{Y: 1}}); err != nil {
			t.Fatal(err)
		}
		return false
	})
	a := waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.TraitAreas) > 0 && s.TraitAreas[0].Locked })
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	back := connect(protocol.Ranger)
	b := waitSnapshot(t, back, func(s protocol.Snapshot) bool { return len(s.Enemies) > 0 })
	if len(b.Enemies) != 1 || b.Enemies[0].Trait != protocol.ThunderMark || len(b.TraitAreas) != 1 || !reflect.DeepEqual(b.TraitAreas, a.TraitAreas) || b.TraitAreas[0].Active {
		t.Fatal("missing pending mark", b.TraitAreas)
	}
	moving := func(s protocol.Snapshot) bool { return len(s.TraitAreas) == 1 && s.Tick >= a.TraitAreas[0].Until+7 }
	firstFront := waitSnapshot(t, host, moving)
	secondFront := waitSnapshot(t, back, moving)
	if !reflect.DeepEqual(firstFront.TraitAreas, secondFront.TraitAreas) || !firstFront.TraitAreas[0].Active || len(firstFront.TraitAreas[0].Strikes) == 0 {
		t.Fatal("different strikes", firstFront.TraitAreas, secondFront.TraitAreas)
	}
	back.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	again := connect(protocol.Ranger)
	resumed := waitSnapshot(t, again, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	if len(resumed.TraitAreas) != 1 || resumed.TraitAreas[0].CastID != firstFront.TraitAreas[0].CastID || len(resumed.TraitAreas[0].Strikes) < 1 || resumed.TraitAreas[0].Strikes[0] != firstFront.TraitAreas[0].Strikes[0] {
		t.Fatal("lost wave", resumed.Tick, resumed.TraitAreas)
	}
	t.Log("start, impact, observations and return", a.TraitAreas[0].Start, a.TraitAreas[0].Until, firstFront.Tick, secondFront.Tick, resumed.Tick, len(firstFront.TraitAreas[0].Strikes))
}

func TestStormTrainingQUIC(t *testing.T) {
	for _, size := range []int{1, 2} {
		s := NewServer("127.0.0.1:0", protocol.TrainingSeed)
		if size == 1 {
			s.UseMaze(false)
		} else {
			// Only the test server uses normal party rules on the training layout.
			s.layout = dungeon.TrainingLayout(protocol.TrainingSeed)
		}
		_, ctx, _, pause := partyTestClock(t, s, false)
		var clients []*Client
		for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger}[:size] {
			c, err := Connect(ctx, s.Addr(), string(class), class)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(c.Close)
			clients = append(clients, c)
		}
		host := clients[0]
		if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		waitSnapshot(t, host, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 && len(s.Players) == size })
		pause(host, func(room *party) {
			w := room.world
			for i, c := range clients {
				hero := w.Players[c.PlayerID()]
				hero.Position = w.Dungeon.Room("thunder").Bounds.Center().Add(protocol.Vec2{X: float32(i) * 2, Y: 1})
				// This wire fixture isolates one full storm's lifetime, not
				// survival balance. A stationary hero could legitimately wipe
				// before the afterglow ends; allow the real damage to land
				// without defeating the whole party midway through the cast.
				hero.Resources.HP, hero.Resources.MaxHP = 1000, 1000
			}
		})
		var first protocol.TraitArea
		for i, c := range clients {
			snap := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return len(s.TraitAreas) == 1 && len(s.TraitAreas[0].Strikes) > 0 })
			a := snap.TraitAreas[0]
			if i == 0 {
				first = a
			} else if a.CastID != first.CastID || a.Position != first.Position || a.Strikes[0] != first.Strikes[0] {
				t.Fatal(first, a)
			}
			t.Log(size, c.Run.Mode, c.Run.Seed, snap.Tick, a)
		}
		// Initial strikes appear near Until+1. Waiting nearly the entire
		// 171-tick active/trace lifetime in one wall-clock wait leaves
		// almost no scheduling margin in the six-second snapshot helper.
		// Observe the same cast halfway through, then verify its actual
		// expiry; keep the server's overall test context unchanged.
		midpoint := first.Until + config.StormDuration/2
		expiry := first.Until + config.StormDuration + config.StormTrace
		assertActive := func(s protocol.Snapshot) {
			if len(s.TraitAreas) != 1 || s.TraitAreas[0].CastID != first.CastID || !s.TraitAreas[0].Active {
				t.Fatalf("storm disappeared before expiry at tick %d: areas=%+v victory=%v defeat=%v players=%+v enemies=%+v", s.Tick, s.TraitAreas, s.Victory, s.Defeat, s.Players, s.Enemies)
			}
		}
		for _, c := range clients {
			middle := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Tick >= midpoint })
			if middle.Tick >= expiry {
				t.Fatal("missed the active storm interval", middle.Tick, expiry)
			}
			assertActive(middle)
		}
		for i, c := range clients {
			ended := waitSnapshot(t, c, func(s protocol.Snapshot) bool {
				if s.Tick < expiry {
					assertActive(s)
					return false
				}
				if len(s.TraitAreas) != 0 {
					t.Fatalf("storm remained after expiry at tick %d (expiry %d): %+v", s.Tick, expiry, s.TraitAreas)
				}
				return true
			})
			t.Logf("party %d peer %d storm expiry=%d, observed=%d", size, i, expiry, ended.Tick)
		}
	}
}
