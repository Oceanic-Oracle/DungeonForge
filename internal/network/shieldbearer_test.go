package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestGuardRejectsV58(t *testing.T) {
	s := NewServer("", 15)
	reply := s.lobbyRequest(1, p.Message{Kind: p.MessageCreate, Hello: &p.Hello{Protocol: 58, Name: "Old"}})
	if reply.Kind != p.MessageError || reply.Error != "protocol version mismatch" {
		t.Fatal(reply)
	}
}
func TestGuardPartyQUIC50A(t *testing.T) {
	// Training itself is deliberately solo. The co-op fixtures substitute this
	// *one test room* on the server, not a released campaign spawn or wave.
	for _, n := range []int{2, 3} {
		t.Run([]string{"", "", "duo", "trio"}[n], func(t *testing.T) {
			_, _, connect, pause := mazeClock(t)
			host := connect(p.Guardian)
			peer := connect(p.Ranger)
			all := []*Client{host, peer}
			if n == 3 {
				all = append(all, connect(p.Cleric))
			}
			if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == n && s.WaitingHost == 0 })
			finishOpeningQUIC(t, all...)
			pause(host, func(room *party) {
				w := room.world
				r := w.Dungeon.Room("m01")
				c := r.Bounds.Center()
				r.Spawns = []dungeon.Spawn{{Kind: p.Shieldbearer, Position: c}, {Kind: p.SkeletonArcher, Position: c.Add(p.Vec2{X: -2.3})}}
				for i, a := range all {
					w.Players[a.PlayerID()].Position = c.Add(p.Vec2{X: 4.2, Y: float32(i)})
				}
			})
			read := func(c *Client, after uint64) p.Snapshot {
				return waitSnapshot(t, c, func(s p.Snapshot) bool {
					return s.Tick > after && len(s.Enemies) == 2 && s.Enemies[0].Kind == p.Shieldbearer && s.Enemies[0].State == config.GuardRaised
				})
			}
			a := read(peer, 0)
			b := read(peer, a.Tick)
			if b.Enemies[0].PhaseTick != a.Enemies[0].PhaseTick || b.Enemies[0].ID != a.Enemies[0].ID {
				t.Fatal("unstable guard", a, b)
			}
			peer.Close()
			waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == n-1 })
			back := connect(p.Ranger)
			s := read(back, b.Tick)
			if s.RunID != a.RunID || s.Enemies[0].ID != a.Enemies[0].ID || len(s.Players) != n {
				t.Fatal("guard replaced on reconnect", a.Enemies, s.Enemies)
			}
		})
	}
}
