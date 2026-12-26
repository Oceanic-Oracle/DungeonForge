package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"reflect"
	"testing"
)

func TestSeedQUIC(t *testing.T) {
	s, ctx, _, pause := mazeClock(t)
	s.UseMaze(true)
	join := func(name string, id protocol.EntityID, seed int64, class protocol.ClassID) (*Client, protocol.EntityID) {
		l, err := Dial(ctx, s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		kind := protocol.MessageCreate
		if id != 0 {
			kind = protocol.MessageEnter
		}
		r, err := l.Request(ctx, kind, name, protocol.LobbyInfo{ID: id, Limit: 3, Seed: seed, HasSeed: true}, "")
		if err != nil {
			t.Fatal(err)
		}
		c, err := l.Join(ctx, name, class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		if r.Lobby.Seed != c.Run.Seed {
			t.Fatal(r.Lobby)
		}
		return c, r.Lobby.ID
	}
	a, id := join("one", 0, 15, protocol.Ranger)
	const long int64 = -9223372036854775808
	b, _ := join("two", 0, long, protocol.Guardian)
	repeat, _ := join("three", 0, 15, protocol.Cleric)
	peer, _ := join("peer", id, 123, protocol.Guardian)
	if err := a.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, a, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 })
	peer.Close()
	waitSnapshot(t, a, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	peer, _ = join("peer", id, 999, protocol.Guardian)
	if peer.Run.RunID != a.Run.RunID || repeat.Run.RunID == a.Run.RunID {
		t.Fatal("run")
	}
	for c, seed := range map[*Client]int64{a: 15, b: long, repeat: 15, peer: 15} {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		_, h, err := d.Public().Encode()
		if err != nil || c.Run.Seed != seed || c.Run.MapHash != h {
			t.Fatal(seed, err, c.Run)
		}
		pause(c, func(p *party) {
			if p.world.Seed() != seed {
				t.Fatal(seed)
			}
		})
	}
}
func TestSeedPolicy(t *testing.T) {
	s := NewServer("", 42)
	s.UseGenerated(true)
	if _, err := s.prepareLobby(protocol.LobbyInfo{HasSeed: true}); err == nil {
		t.Fatal("zero")
	}
	info := protocol.LobbyInfo{HasSeed: true, Seed: 15}
	p, err := s.prepareLobby(info)
	if err != nil || p.world.Seed() != 15 {
		t.Fatal(err)
	}
	auto, err := s.prepareParty()
	if err != nil || auto.meta.Seed == 15 || auto.meta.Seed == 0 {
		t.Fatal("auto", err)
	}
	s.UseGenerated(false)
	p, err = s.prepareLobby(info)
	if err != nil || p.meta.Seed != 42 || !s.settings().Fixed {
		t.Fatal(err)
	}
}

// Same client path as solo mode: choose the effective seed at create, *then*
// choose a class. A public map hash alone cannot detect different private
// rosters, so compare every plan and an actual first wave received over QUIC.
func TestCampaignSeedAcrossClassesQUIC(t *testing.T) {
	s, ctx, _, pause := mazeClockWithSeedPolicy(t, true)
	const seed int64 = -8281379412234
	expected, err := dungeon.GenerateMaze(seed)
	if err != nil {
		t.Fatal(err)
	}
	d, err := expected.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := d.Public().Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric} {
		l, err := Dial(ctx, s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		reply, err := l.Request(ctx, protocol.MessageCreate, string(class), protocol.LobbyInfo{Limit: 1, HasSeed: true, Seed: seed}, "")
		if err != nil || !reply.Lobby.HasSeed || reply.Lobby.Seed != seed {
			t.Fatal("seed at create", err, reply.Lobby)
		}
		c, err := l.Join(ctx, string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		if c.Run.Seed != seed || c.Run.MapHash != hash || c.Run.Generator != dungeon.MazeVersion {
			t.Fatal("choosing class changed map", class, c.Run)
		}
		if err := c.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.WaitingHost == 0 })
		finishOpeningQUIC(t, c)
		pause(c, func(p *party) {
			w := p.world
			var horde, patrol *dungeon.Room
			for _, r := range w.Dungeon.AllRooms() {
				want := d.Room(r.ID)
				if want == nil || !reflect.DeepEqual(r.Spawns, want.Spawns) || !reflect.DeepEqual(r.Waves, want.Waves) {
					t.Fatalf("%s: different encounter in %s", class, r.ID)
				}
				if len(r.Waves) != 0 {
					horde = r
				}
				if len(r.Spawns) > 1 && r.Spawns[0].Kind == protocol.Spearman && r.Spawns[1].Kind != protocol.Spearman {
					patrol = r
				}
			}
			if patrol == nil || horde == nil {
				t.Fatal("seed fixture must cover both a mixed patrol and a horde")
			}
			hero := w.Players[c.PlayerID()]
			hero.Position = patrol.Bounds.Center().Add(protocol.Vec2{X: 7})
			w.Step(config.FixedDelta)
			s.broadcastSnapshot(p)
			first := waitSnapshot(t, c, func(v protocol.Snapshot) bool { return v.Tick == w.Tick && len(v.Enemies) > 0 })
			if len(first.Enemies) != len(patrol.Spawns) {
				t.Fatal("wrong visible patrol count", class, first.Enemies)
			}
			for i, mob := range first.Enemies {
				want := d.Room(patrol.ID).Spawns[i]
				// Unlike rising waves, ordinary mobs can take one real AI step
				// before the first post-entry snapshot is sent.
				if mob.RoomID != patrol.ID || mob.Kind != want.Kind || mob.Position.Distance(want.Position) > .3 {
					t.Fatal("wrong visible patrol", class, mob, want)
				}
				w.Enemies[mob.ID].Dead = true
				w.Enemies[mob.ID].HP = 0
			}
			w.Step(config.FixedDelta)
			if patrol.State != dungeon.RoomCleared {
				t.Fatal("patrol did not clear")
			}
			// Skip travel only. Step still executes normal room activation and
			// releases the genuine roster. Keep hero off reserved spawn points.
			hero.Position = horde.Bounds.Center().Add(protocol.Vec2{X: 7})
			w.Step(config.FixedDelta)
			s.broadcastSnapshot(p)
			got := waitSnapshot(t, c, func(v protocol.Snapshot) bool { return v.Tick == w.Tick && len(v.Enemies) > 0 })
			wave := d.Room(horde.ID).Waves[0]
			kinds := wave.ForParty(1)
			if len(got.Enemies) != len(kinds) {
				t.Fatal(class, "wrong mob count", len(got.Enemies), kinds)
			}
			for i, mob := range got.Enemies {
				if mob.RoomID != horde.ID || mob.Kind != kinds[i] || mob.Position != wave.Points[i] || mob.State != protocol.Emerging {
					t.Fatal(class, "wrong live spawn", i, mob)
				}
			}
		})
		c.Close()
	}
}
