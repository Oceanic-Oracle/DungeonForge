package network

import (
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestGhoulReconnectQUIC(t *testing.T) {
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
		r.Spawns = []dungeon.Spawn{{Kind: p.Ghoul, Position: c}}
		w.Players[host.PlayerID()].Position = c.Add(p.Vec2{Y: 3})
		w.Players[peer.PlayerID()].Resources.HP = 65
	})
	var timer p.ConditionTimer
	read := func(c *Client, after uint64) uint64 {
		t.Helper()
		return waitSnapshot(t, c, func(s p.Snapshot) bool {
			for _, h := range s.Players {
				if h.ID == peer.PlayerID() && s.Tick > after && h.Conditions.Active(p.Infection, s.Tick) {
					v := h.Conditions[p.Infection]
					if len(s.Enemies) != 1 || s.Enemies[0].ID != v.Source || v.End-v.Start != 45*p.TickRate || timer.End != 0 && timer != v {
						t.Fatal(v, timer)
					}
					timer = v
					return true
				}
			}
			return false
		}).Tick
	}
	for _, c := range []*Client{host, peer} {
		read(c, read(c, 0))
	}
	reconnect := func() {
		peer.Close()
		waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
		peer = connect(p.Ranger)
	}
	reconnect()
	read(peer, 0)
	pause(host, func(room *party) { room.world.Tick = timer.End - 1 })
	var id p.EntityID
	turned := func(c *Client, after uint64) uint64 {
		t.Helper()
		return waitSnapshot(t, c, func(s p.Snapshot) bool {
			if s.Tick <= after || len(s.Players) != 2 {
				return false
			}
			for _, z := range s.Enemies {
				if z.Kind != p.Zombie {
					continue
				}
				if z.FormerID != peer.PlayerID() || z.FormerClass != p.Ranger || z.FormerName != string(p.Ranger) || id != 0 && id != z.ID || len(s.Enemies) != 2 {
					t.Fatal(z)
				}
				id = z.ID
				for _, h := range s.Players {
					if h.ID == z.FormerID {
						return h.Dead && !h.Conditions.Active(p.Infection, s.Tick)
					}
				}
			}
			return false
		}).Tick
	}
	turned(host, 0)
	turned(peer, 0)
	reconnect()
	turned(peer, turned(peer, 0))
}
