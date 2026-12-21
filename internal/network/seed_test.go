package network

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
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
