package network

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestSpearReconnectQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	host, peer := connect(p.Guardian), connect(p.Ranger)
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, host, peer)
	pause(host, func(room *party) {
		w := room.world
		r := w.Dungeon.Room("m01")
		c := r.Bounds.Center()
		r.Spawns = []dungeon.Spawn{{Kind: p.Spearman, Position: c}}
		w.Players[host.PlayerID()].Position = c.Add(p.Vec2{Y: 3.5})
		w.Players[peer.PlayerID()].Position = c.Add(p.Vec2{X: 3.5})
	})
	read := func(c *Client, after uint64) p.Snapshot {
		return waitSnapshot(t, c, func(s p.Snapshot) bool {
			return s.Tick > after && len(s.Enemies) == 1 && s.Enemies[0].State == "spear_lunge"
		})
	}
	a := read(peer, 0)
	b := read(peer, a.Tick)
	if b.Enemies[0].Kind != p.Spearman || b.Enemies[0].PhaseTick != a.Enemies[0].PhaseTick || b.Enemies[0].Aim != a.Enemies[0].Aim {
		t.Fatal(a.Enemies, b.Enemies)
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	back := connect(p.Ranger)
	s := waitSnapshot(t, back, func(s p.Snapshot) bool { return len(s.Enemies) == 1 && s.Tick > b.Tick })
	if s.Enemies[0].ID != a.Enemies[0].ID || s.Enemies[0].Kind != p.Spearman {
		t.Fatal(s.Enemies)
	}
}
