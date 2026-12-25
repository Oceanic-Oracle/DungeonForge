package network

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

// Use the same seed/lobby, map transfer, reliable action, snapshot packets and
// host boundary as PLAY-LOCAL. No direct mutation of authoritative state.
func TestTrainingLichQUIC(t *testing.T) {
	server := NewServer("127.0.0.1:0", p.TrainingSeed)
	server.UseMaze(false)
	_, ctx, _, _ := partyTestClock(t, server, false)
	c, err := Connect(ctx, server.Addr(), "Lich tester", p.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if c.Run.Mode != "training" || c.Map.Room("lich") == nil || len(c.Map.Neighbors("lich")) != 1 || c.Map.Room("king") == nil {
		t.Fatal("boss galleries missing")
	}
	var sequence uint32
	send := func(a p.Action) {
		t.Helper()
		sequence++
		a.Sequence = sequence
		if err := c.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	send(p.Action{Kind: p.ActionStart})
	waitSnapshot(t, c, func(s p.Snapshot) bool { return s.WaitingHost == 0 && s.Training.Epoch == 1 })
	epoch := uint64(1)
	for phase := 3; phase >= 1; phase-- {
		read := func(epoch uint64) p.Snapshot {
			return waitSnapshot(t, c, func(s p.Snapshot) bool {
				return s.Training.Epoch == epoch && s.Training.LichPhase == phase && s.Lich != nil && s.Lich.Phase == phase && len(s.Players) == 1 && s.Players[0].RoomID == "lich"
			})
		}
		send(p.Action{Kind: p.ActionTraining, Epoch: epoch, Command: "lich", Choice: phase})
		epoch++ // scene cut invalidates inputs queued in the hub
		s := read(epoch)
		if s.King != nil || s.Lich.ID == 0 || s.Lich.End < s.Lich.Start {
			t.Fatalf("invalid cast: %+v", s.Lich)
		}
		send(p.Action{Kind: p.ActionTraining, Epoch: epoch, Command: "repeat"})
		epoch++
		read(epoch)
		send(p.Action{Kind: p.ActionTraining, Epoch: epoch, Command: "center"})
		epoch++
		waitSnapshot(t, c, func(s p.Snapshot) bool {
			return s.Training.Epoch == epoch && s.Lich == nil && s.King == nil && len(s.Players) == 1 && s.Players[0].RoomID == "hub"
		})
	}
}
