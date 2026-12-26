package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"testing"
)

func TestAwakeningQUIC(t *testing.T) {
	old := config.Passives
	t.Cleanup(func() { config.Passives = old })
	config.Passives = map[p.ClassID][]p.PassiveID{p.Ranger: {"a", "b", "c", "d"}, p.Guardian: {"e", "f", "g", "h"}}
	checkAltarQUIC(t, false)
}
func TestPassiveQUIC(t *testing.T) { checkAltarQUIC(t, true) }
func checkAltarQUIC(t *testing.T, real bool) {
	_, _, connect, pause := mazeClock(t)
	a, b := connect(p.Ranger), connect(p.Guardian)
	if err := a.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, a, b)
	visit := func(id p.RoomID) {
		pause(a, func(l *party) {
			w := l.world
			// This isolated fixture tests personal altar offers, not the boss
			// fight (the genuine route QUIC test defeats Morgrave). Honor the
			// new protected altar exit before entering it directly.
			if room := w.Dungeon.Room(id); room.Role == dungeon.RoleAltar {
				for _, edge := range w.Dungeon.Neighbors(id) {
					if guard := w.Dungeon.Room(edge.To); guard.Role == dungeon.RoleMiniboss {
						guard.Visited, guard.State = true, dungeon.RoomCleared
					}
				}
				w.Dungeon.SetCampaignBossLocks()
			}
			for _, h := range w.Players {
				h.Position = w.Dungeon.Room(id).Bounds.Center()
				h.RoomID = id
			}
		})
	}
	read := func(c *Client, id p.RoomID, n int) p.Awakening {
		t.Helper()
		var got p.Awakening
		waitSnapshot(t, c, func(s p.Snapshot) bool {
			ok := false
			for _, h := range s.Players {
				if h.ID != c.PlayerID() {
					if h.Awakening != nil {
						t.Fatal("leak")
					}
					continue
				}
				if h.Awakening != nil {
					got = *h.Awakening
					ok = got.Offer.Room == id && (n == 0 || got.Used[n-1] != "")
				}
			}
			return ok
		})
		return got
	}
	var seq uint32 = 1
	send := func(c *Client, v p.Awakening, i int) {
		seq++
		choice := v.Offer
		choice.ID = v.Options[i].ID
		if err := c.SendAction(p.Action{Kind: p.ActionAwaken, Sequence: seq, Awakening: choice}); err != nil {
			t.Fatal(err)
		}
	}
	visit("altar2")
	stale := read(a, "altar2", 0)
	for n, id := range []p.RoomID{"altar1", "altar2", "altar3"} {
		visit(id)
		first, second := read(a, id, n), read(b, id, n)
		for _, offer := range []p.Awakening{first, second} {
			for _, v := range offer.Options {
				if v.Level != n+1 {
					t.Fatalf("altar %d offered rank %d to %v", n+1, v.Level, offer.Offer.Hero)
				}
			}
		}
		if n == 1 {
			send(a, stale, 0)
			staleSequence := seq
			b.Close()
			waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 1 })
			b = connect(p.Guardian)
			restored := read(b, id, n)
			pause(a, func(l *party) {
				if l.world.Players[a.PlayerID()].LastActionSequence != staleSequence {
					t.Fatal("stale command not processed")
				}
			})
			second.Offer.Hero = b.PlayerID()
			if restored != second || read(a, id, n) != first {
				t.Fatal("reroll or stale claim")
			}
		}
		i := 0
		if n == 2 {
			i = 1
		}
		send(a, first, i)
		send(a, first, i)
		if read(a, "", n+1).Current != first.Options[i] || read(b, id, n) != second {
			t.Fatal("personal")
		}
		if real && second.Options[0].ID != config.Resolve {
			t.Fatal(second.Options)
		}
		send(b, second, 0)
		if read(b, "", n+1).Current != second.Options[0] {
			t.Fatal("peer")
		}
	}
	if real {
		visit("m01")
		waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Enemies) > 0 })
		pause(a, func(l *party) {
			w := l.world
			h := w.Players[b.PlayerID()]
			w.Players[a.PlayerID()].Position.X += 3
			h.Resources.HP = 40
			w.Projectiles[500] = &simulation.Projectile{ID: 500, Kind: p.Arrow, Position: h.Position, Life: 1, Damage: 10, Hostile: true}
			w.Step(config.FixedDelta)
			if h.Resources.HP != 32 {
				t.Fatal("resolve III", h.Resources)
			}
		})
		waitSnapshot(t, b, func(s p.Snapshot) bool {
			for _, h := range s.Players {
				if h.ID == b.PlayerID() && h.Resources.HP == 32 {
					return true
				}
			}
			return false
		})
	}
	a.Close()
	b.Close()
	_, _, fresh, _ := mazeClock(t)
	c := fresh(p.Ranger)
	if c.Run.RunID == a.Run.RunID {
		t.Fatal("same run")
	}
	waitSnapshot(t, c, func(s p.Snapshot) bool {
		if len(s.Players) == 0 {
			return false
		}
		if s.Players[0].Awakening != nil {
			t.Fatal("carried slot")
		}
		return true
	})
}
