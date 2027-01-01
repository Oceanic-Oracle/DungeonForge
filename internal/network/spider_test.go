package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
	"time"
)

// Real loopback QUIC (normal host, reliable actions, game snapshots). Isolate
// the encounter by placing the starting hero in the polygon leaf; use only
// World.Step for the enemy's phases and let the disconnected solo clock pause.
func TestSpiderReconnect50B(t *testing.T) {
	s, ctx, _, pause := mazeClockWithSeedPolicy(t, true)
	dial := func() *Lobby {
		l, err := Dial(ctx, s.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		return l
	}
	l := dial()
	res, err := l.Request(ctx, p.MessageCreate, "Silk tester", p.LobbyInfo{Limit: 1, HasSeed: true, Seed: p.TrainingSeed}, "")
	if err != nil {
		t.Fatal(err)
	}
	enter := func(l *Lobby) *Client {
		c, err := l.Join(ctx, "Silk tester", p.Guardian)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	c := enter(l)
	if err = c.SendAction(p.Action{Sequence: 1, Kind: p.ActionStart}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, func(s p.Snapshot) bool { return s.Training.Epoch == 1 && s.WaitingHost == 0 })
	pause(c, func(room *party) {
		w := room.world
		r := w.Dungeon.Room("spider")
		h := w.Players[c.PlayerID()]
		h.Position = r.Bounds.Center().Add(p.Vec2{X: -2.7, Y: 1.2})
		for i := 0; i < 450; i++ {
			w.Step(config.FixedDelta)
			for _, e := range w.Enemies {
				if e.Kind == p.CaveSpider && e.State == p.SpiderTraverse && w.Tick >= e.PhaseTick+2 {
					return
				}
			}
		}
		t.Error("could not reach wall")
	})
	wall := func(s p.Snapshot) bool {
		for _, e := range s.Enemies {
			if e.Kind == p.CaveSpider && e.State == p.SpiderTraverse && e.Spider != nil && e.Spider.Grip == 1 {
				return true
			}
		}
		return false
	}
	first := waitSnapshot(t, c, wall)
	old := first.Enemies[0]
	c.Close()
	next := dial()
	var last error
	for i := 0; i < 45; i++ {
		_, last = next.Request(ctx, p.MessageEnter, "Silk tester", p.LobbyInfo{ID: res.Lobby.ID}, "")
		if last == nil {
			break
		}
		time.Sleep(time.Second / 30)
	}
	if last != nil {
		t.Fatal(last)
	}
	back := enter(next)
	if back.Run.RunID != c.Run.RunID {
		t.Fatal("run changed")
	}
	after := waitSnapshot(t, back, wall)
	cur := after.Enemies[0]
	if old.ID != cur.ID || old.PhaseTick != cur.PhaseTick || old.Spider.Normal != cur.Spider.Normal || cur.Position.Distance(old.Position) > .95 || cur.TargetID != back.PlayerID() {
		t.Fatal("lost authoritative wall run", old, cur)
	}
	if err = back.SendAction(p.Action{Sequence: 1, Kind: p.ActionTraining, Command: "repeat", Epoch: 1}); err != nil {
		t.Fatal(err)
	}
	fresh := waitSnapshot(t, back, func(s p.Snapshot) bool { return s.Training.Epoch == 2 && len(s.Enemies) > 0 })
	if len(fresh.Projectiles) > 0 || fresh.Enemies[0].Spider.Grip != 0 || fresh.Enemies[0].HP != fresh.Enemies[0].MaxHP {
		t.Fatal("stale after repeat", fresh.Projectiles, fresh.Enemies)
	}
	t.Logf("wall: tick %d -> %d, run %d, confirmed phase %d, restored owner ID %d -> %d; next epoch %d", first.Tick, after.Tick, back.Run.RunID, cur.PhaseTick, c.PlayerID(), back.PlayerID(), fresh.Training.Epoch)
}
func TestSpiderPartiesQUIC50B(t *testing.T) {
	for _, n := range []int{2, 3} {
		t.Run([]string{"", "", "duo", "trio"}[n], func(t *testing.T) {
			_, _, join, pause := mazeClock(t)
			host := join(p.Guardian)
			peer := join(p.Ranger)
			clients := []*Client{host, peer}
			if n == 3 {
				clients = append(clients, join(p.Cleric))
			}
			if err := host.SendAction(p.Action{Sequence: 1, Kind: p.ActionStart}); err != nil {
				t.Fatal(err)
			}
			waitSnapshot(t, host, func(s p.Snapshot) bool { return s.WaitingHost == 0 && len(s.Players) == n })
			finishOpeningQUIC(t, clients...)
			pause(host, func(room *party) {
				w := room.world
				r := w.Dungeon.Room("m01")
				c := r.Bounds.Center()
				r.Spawns = []dungeon.Spawn{{Kind: p.CaveSpider, Position: c}}
				for i, client := range clients {
					w.Players[client.PlayerID()].Position = c.Add(p.Vec2{X: -2.7, Y: 1.2 + float32(i)*.42})
				}
				for i := 0; i < 600; i++ {
					w.Step(config.FixedDelta)
					for _, e := range w.Enemies {
						if e.Kind == p.CaveSpider && e.State == p.SpiderTraverse && w.Tick > e.PhaseTick {
							return
						}
					}
				}
				t.Error("could not advance normal spider AI to wall")
			})
			recv := func(c *Client, after uint64) p.Snapshot {
				return waitSnapshot(t, c, func(s p.Snapshot) bool {
					return s.Tick > after && len(s.Enemies) == 1 && s.Enemies[0].State == p.SpiderTraverse && s.Enemies[0].Spider != nil
				})
			}
			a := recv(peer, 0)
			b := recv(peer, a.Tick)
			peer.Close()
			waitSnapshot(t, host, func(s p.Snapshot) bool { return len(s.Players) == n-1 })
			back := join(p.Ranger)
			c := recv(back, b.Tick)
			if c.RunID != a.RunID || c.Enemies[0].ID != a.Enemies[0].ID || c.Enemies[0].PhaseTick != a.Enemies[0].PhaseTick || c.Enemies[0].Spider.Normal != a.Enemies[0].Spider.Normal || len(c.Players) != n {
				t.Fatal("server replaced running wall encounter")
			}
			t.Logf("n=%d: %d / %d / %d, wall %d, actor %d retained", n, a.Tick, b.Tick, c.Tick, c.Enemies[0].PhaseTick, c.Enemies[0].ID)
		})
	}
}
