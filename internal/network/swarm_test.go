package network

import (
	"context"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestSwarmFightReconnect(t *testing.T) {
	generated := NewServer("", 42)
	generated.UseGenerated(false)
	if generated.UseTestEncounter("swarm") == nil {
		t.Fatal("generated accepted swarm")
	}
	s := NewServer("127.0.0.1:0", 42)
	if err := s.UseTestEncounter("swarm"); err != nil {
		t.Fatal(err)
	}
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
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
	host := connect(protocol.Guardian)
	peer := connect(protocol.Ranger)
	runner := connect(protocol.Cleric)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	var seq uint32
	var warning protocol.EnemyState
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		for _, e := range s.Enemies {
			if e.Kind == protocol.ExplodingSkull && (e.State == "fuse" || e.State == "dive") && e.ImpactTick > s.Tick {
				warning = e
				return len(s.Enemies) == 5
			}
		}
		seq++
		if err := runner.SendInput(protocol.Input{Sequence: seq, Move: protocol.Vec2{Y: 1}}); err != nil {
			t.Fatal(err)
		}
		return false
	})
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	back := connect(protocol.Ranger)
	snap := waitSnapshot(t, back, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	if back.Run.RunID != host.Run.RunID || snap.Tick >= warning.ImpactTick {
		t.Fatal("did not return during fuse")
	}
	for _, e := range snap.Enemies {
		if e.ID == warning.ID && (e.State == "fuse" || e.State == "dive") && e.ImpactTick == warning.ImpactTick && e.SwarmPoint == warning.SwarmPoint && e.PhaseTick == warning.PhaseTick && e.Aim.Sub(e.Position).Distance(warning.Aim.Sub(warning.Position)) < .001 {
			return
		}
	}
	t.Fatal("lost warning", snap.Enemies)
}
