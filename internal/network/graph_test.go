package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"slices"
	"testing"
	"time"
)

func TestGraphQUIC(t *testing.T) {
	server := NewServer("127.0.0.1:0", 42)
	server.UseGraph()
	if server.UseCurse("on") == nil || server.UseTrait("off") == nil || server.UseTestEncounter("swarm") == nil {
		t.Fatal("incompatible flags")
	}
	a, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	b, err := server.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	a.world.Dungeon.SetStartLocked(false)
	if a.meta.RunID == b.meta.RunID || !b.world.Dungeon.StartExits()[0].Blocked() {
		t.Fatal("shared lobby")
	}
	if err := server.Listen(); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	go server.Serve(ctx)
	connect := func(class protocol.ClassID) *Client {
		c, err := Connect(ctx, server.Addr(), string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		_, hash, err := c.Map.Public().Encode()
		if err != nil || hash != b.meta.MapHash || c.Run.Mode != "graph" || c.Run.MapHash != hash {
			t.Fatal("wrong map", err)
		}
		return c
	}
	host, peer := connect(protocol.Ranger), connect(protocol.Guardian)
	compare := func(state string, lobby bool) {
		get := func(c *Client) protocol.Snapshot {
			return waitSnapshot(t, c, func(s protocol.Snapshot) bool {
				if len(s.Players) != 2 || (s.WaitingHost != 0) != lobby {
					return false
				}
				for _, r := range s.Rooms {
					if r.ID == "b" {
						return r.State == state
					}
				}
				return false
			})
		}
		x, y := get(host), get(peer)
		if x.RunID != y.RunID || x.RunID != host.Run.RunID || len(x.Rooms) != 8 || len(x.Doors) != len(host.Map.Doors) || !slices.Equal(x.Doors, y.Doors) || !slices.Equal(x.Rooms, y.Rooms) {
			t.Fatal("snapshot mismatch", state)
		}
		for _, door := range x.Doors {
			expected := lobby && door.ID[0] == 's' || state == "active" && door.ID[0] == 'b'
			if door.Closed != expected {
				t.Fatal(state, door)
			}
		}
	}
	compare("idle", true)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	compare("idle", false)
	var seq uint32
	input := func(move, aim protocol.Vec2) {
		seq++
		if err := host.SendInput(protocol.Input{Sequence: seq, Move: move, Aim: aim}); err != nil {
			t.Fatal(err)
		}
	}
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		if len(s.Enemies) > 0 {
			input(protocol.Vec2{}, protocol.Vec2{X: 1})
			return true
		}
		input(protocol.Vec2{X: 1}, protocol.Vec2{X: 1})
		return false
	})
	compare("active", false)
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	peer = connect(protocol.Guardian)
	compare("active", false)
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		for _, r := range s.Rooms {
			if r.ID == "b" && r.State == "cleared" {
				return true
			}
		}
		for _, p := range s.Players {
			if p.ID == host.PlayerID() && len(s.Enemies) > 0 {
				input(protocol.Vec2{}, s.Enemies[0].Position.Sub(p.Position).Normalize())
				if p.AttackCooldown <= 0 {
					if err := host.SendAction(protocol.Action{Kind: protocol.ActionAttack, Sequence: seq + 1}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		return false
	})
	compare("cleared", false)
}
