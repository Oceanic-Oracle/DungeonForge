package network

import (
	"testing"

	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func TestConditionSnapshotsQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		w.Traps[901] = &simulation.Trap{ID: 901, OwnerID: 902, Hostile: true, Position: w.Players[peer.PlayerID()].Position, Life: 3}
	})
	var want p.ConditionTimer
	read := func(c *Client, after uint64) uint64 {
		t.Helper()
		s := waitSnapshot(t, c, func(s p.Snapshot) bool {
			if s.Tick <= after {
				return false
			}
			for _, h := range s.Players {
				if h.ID == peer.PlayerID() && h.Conditions.Active(p.Slow, s.Tick) {
					timer := h.Conditions[p.Slow]
					if timer.Source != 902 || timer.End-timer.Start != 75 || want.End != 0 && timer != want {
						t.Fatal(timer, want)
					}
					want = timer
					return true
				}
			}
			return false
		})
		return s.Tick
	}
	for _, c := range []*Client{host, peer} {
		read(c, read(c, 0))
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	peer = connect(p.Ranger)
	read(peer, 0)
}
