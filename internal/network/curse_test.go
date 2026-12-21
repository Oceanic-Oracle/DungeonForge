package network

import (
	"context"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestCurseModes(t *testing.T) {
	s := NewServer("", 42)
	if s.UseCurse("on") == nil {
		t.Fatal("standard override")
	}
	standard, err := s.prepareParty()
	if err != nil || standard.snapshot().Curse.Room != "" {
		t.Fatal("standard", err)
	}
	s.UseGenerated(false)
	if s.UseCurse("invalid") == nil {
		t.Fatal("unknown mode")
	}
	for _, mode := range []string{"", "on", "deal", "off"} {
		if err := s.UseCurse(mode); err != nil {
			t.Fatal(err)
		}
		p, err := s.prepareParty()
		if err != nil {
			t.Fatal(err)
		}
		if p.snapshot().Curse != (protocol.Curse{}) {
			t.Fatal("curse leaked")
		}
		for _, r := range p.world.Dungeon.Rooms {
			r.Visited = true
		}
		c := p.snapshot().Curse
		if (c.Room == "") != (mode == "off") || c.WithRune != (mode == "" || mode == "on") {
			t.Fatal(mode, c)
		}
	}
}

func TestCurseQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 42)
	s.UseGenerated(false)
	party, err := s.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	// Start the fixture at the cleared exit, before the server owns the world.
	for _, r := range party.world.Dungeon.Rooms {
		r.Visited = true
	}
	party.world.Dungeon.Room(party.snapshot().Curse.Room).State = dungeon.RoomActive
	party.world.Step(1.0 / 30)
	c := party.snapshot().Curse
	party.world.Checkpoint = c.Position
	party.id, party.limit = 1, 3
	party.emptySince = time.Now()
	s.rooms[1] = party
	if err = s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	go s.Serve(ctx)
	connect := func(class protocol.ClassID) *Client {
		cl, err := Connect(ctx, s.Addr(), string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cl.Close)
		return cl
	}
	a, b := connect(protocol.Guardian), connect(protocol.Ranger)
	if err := a.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for i, cl := range []*Client{a, b} {
		var token uint64
		waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			if len(s.Players) != 2 || s.WaitingHost != 0 || !s.Curse.Open {
				return false
			}
			for _, p := range s.Players {
				if p.ID == cl.PlayerID() {
					token = p.Deal.Token
				} else if p.Deal != (protocol.Deal{}) {
					t.Fatal("private deal leaked")
				}
			}
			return token != 0
		})
		if i == 1 {
			cl.Close()
			waitSnapshot(t, a, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
			cl = connect(protocol.Ranger)
		}
		if err := cl.SendAction(protocol.Action{Kind: protocol.ActionDeal, Sequence: 2, OfferToken: token, Choice: i + 1}); err != nil {
			t.Fatal(err)
		}
		waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			for _, p := range s.Players {
				if p.ID == cl.PlayerID() && p.Deal.Resolved() {
					if p.Deal.Accepted != (i == 0) || p.Deal.Declined != (i == 1) || s.WaitingForReward {
						t.Fatal(p.Deal)
					}
					return true
				}
			}
			return false
		})
		if i == 1 {
			a.Close()
			waitSnapshot(t, cl, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
			back := connect(protocol.Guardian)
			waitSnapshot(t, back, func(s protocol.Snapshot) bool {
				for _, p := range s.Players {
					if p.ID == back.PlayerID() {
						return p.Deal.Accepted && p.Resources.MaxHP == 160 && p.Upgrades[p.Deal.Upgrade]
					}
				}
				return false
			})
		}
	}
}
