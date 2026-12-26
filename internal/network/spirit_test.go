package network

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestSpiritReconnectQUIC(t *testing.T) {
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
		r.Spawns = []dungeon.Spawn{{Kind: p.Spirit, Position: c}}
		w.Players[host.PlayerID()].Position = c.Add(p.Vec2{Y: 3})
		w.Players[peer.PlayerID()].Position = c.Add(p.Vec2{X: 2})
	})
	warning := waitSnapshot(t, peer, func(s p.Snapshot) bool { return len(s.Enemies) == 1 && s.Enemies[0].State == "scream" }).Enemies[0]
	if warning.Kind != p.Spirit || warning.ImpactTick-warning.PhaseTick != config.SpiritScreamWindup {
		t.Fatal(warning)
	}
	read := func(c *Client, after uint64) uint64 {
		t.Helper()
		return waitSnapshot(t, c, func(s p.Snapshot) bool {
			if s.Tick <= after {
				return false
			}
			for _, hero := range s.Players {
				if hero.ID == peer.PlayerID() && hero.Conditions.Active(p.Fear, s.Tick) {
					timer := hero.Conditions[p.Fear]
					if timer.Source != warning.ID || timer.Start != warning.ImpactTick || timer.End != timer.Start+config.SpiritFearTicks {
						t.Fatal(timer)
					}
					return true
				}
			}
			return false
		}).Tick
	}
	for _, c := range []*Client{host, peer} {
		read(c, read(c, 0))
	}
	peer.Close()
	waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	peer = connect(p.Ranger)
	read(peer, 0)
	waitSnapshot(t, peer, func(s p.Snapshot) bool {
		for _, hero := range s.Players {
			if hero.ID == peer.PlayerID() && hero.Conditions.Active(p.ControlImmunity, s.Tick) {
				if hero.Conditions.Active(p.Fear, s.Tick) || hero.Conditions[p.ControlImmunity].Start != warning.ImpactTick+config.SpiritFearTicks {
					t.Fatal(hero.Conditions)
				}
				return true
			}
		}
		return false
	})
}
