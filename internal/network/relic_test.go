package network

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"reflect"
	"slices"
	"testing"
)

func TestRelicQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	a, b := connect(p.Ranger), connect(p.Guardian)
	if err := a.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, a, b)
	pause(a, func(l *party) {
		w := l.world
		w.Players[a.PlayerID()].Position = w.Dungeon.Room("m01").Bounds.Center()
		w.Step(config.FixedDelta)
		if len(w.Enemies) == 0 {
			t.Fatal("no fight")
		}
	})
	waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Enemies) > 0 })
	b.Close()
	waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 1 })

	pause(a, func(l *party) {
		w := l.world
		for _, e := range w.Enemies {
			e.Dead = true
		}
		w.Step(config.FixedDelta)
	})
	inventory := func(c *Client, n uint32) *p.Relics {
		t.Helper()
		var got *p.Relics
		waitSnapshot(t, c, func(s p.Snapshot) bool {
			for _, hero := range s.Players {
				if hero.ID == c.PlayerID() {
					got = hero.Relics
					if got != nil {
						copy := *got
						copy.LastTick = 0
						got = &copy
					}
				} else if hero.Relics != nil {
					t.Fatal("private inventory leaked")
				}
			}
			return got != nil && got.Revision >= n
		})
		return got
	}
	cleared := waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Chests) == 1 })
	b = connect(p.Guardian)
	restored := waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Chests) == 1 })
	if !slices.Equal(cleared.Scenery, restored.Scenery) || !slices.Equal(cleared.Chests, restored.Chests) {
		t.Fatal("reconnect changed scenery")
	}
	var seq uint32 = 1
	collect := func(id p.RoomID, n uint32) {
		pause(a, func(l *party) {
			w := l.world
			chest := w.Snapshot().Chests[n]
			if chest.Room != id {
				t.Fatal(chest, id)
			}
			for _, h := range w.Players {
				h.Position = chest.Position
			}
		})
		seq++
		for _, c := range []*Client{a, b} {
			var r *p.Relics
			waitSnapshot(t, c, func(s p.Snapshot) bool {
				for _, h := range s.Players {
					if h.ID == c.PlayerID() {
						r = h.Relics
					}
				}
				return r != nil && r.Nearby.Room == id && r.Revision == n && r.OfferToken != 0
			})
			if r.Nearby.Rank != 1 {
				t.Fatal("unexpected drop rank", r.Nearby)
			}
			if id == "m22" && c == b {
				// Esc sends nothing. Reconnect after A has claimed its copy.
				old := *r
				inventory(a, n+1)
				b.Close()
				waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 1 })
				b = connect(p.Guardian)
				c = b
				r = inventory(b, n)
				if r.Nearby != old.Nearby || r.OfferToken == 0 || r.Revision != n || r.Shards != old.Shards || !slices.Equal(r.History, old.History) {
					t.Fatal("changed pending reward", r)
				}
			}
			slot := -1
			if r.Best[r.Nearby.Kind] == 0 {
				slot = slices.Index(r.Slots[:], 0)
				if slot < 0 {
					slot = 1
				}
			}
			action := p.Action{Kind: p.ActionClaim, Choice: slot, Chest: id, OfferToken: r.OfferToken, RelicRevision: n, Sequence: seq}
			for range 2 {
				if err := c.SendAction(action); err != nil {
					t.Fatal(err)
				}
			}
			if id == "m22" && c == b {
				// Race a valid reserve item against the claim with the same revision.
				seq++
				if err := b.SendAction(p.Action{Kind: p.ActionEquip, Relic: p.WindSpurs, Choice: 1, RelicRevision: n, Sequence: seq}); err != nil {
					t.Fatal(err)
				}
				seq++
				action.Sequence = seq
				action.RelicRevision = n + 1
				if err := b.SendAction(action); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, c := range []*Client{a, b} {
			if got := inventory(c, n+1); len(got.History) != int(n)+1 {
				t.Fatal("double claim")
			}
		}
	}
	// Leave the first chest untouched, die and revive at the ordinary spring.
	waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Chests) == 1 })
	pause(a, func(l *party) {
		w := l.world
		h := w.Players[b.PlayerID()]
		h.Position = w.Snapshot().Chests[0].Position
	})
	waitSnapshot(t, b, func(s p.Snapshot) bool {
		return slices.ContainsFunc(s.Players, func(h p.PlayerState) bool { return h.ID == b.PlayerID() && h.Relics != nil && h.Relics.OfferToken != 0 })
	})
	pause(a, func(l *party) {
		w := l.world
		h := w.Players[b.PlayerID()]
		h.Position = w.Dungeon.Start
	})
	waitSnapshot(t, b, func(s p.Snapshot) bool {
		return slices.ContainsFunc(s.Players, func(h p.PlayerState) bool {
			return h.ID == b.PlayerID() && h.Position.Distance(b.Map.Start) < 1 && h.Relics != nil && h.Relics.OfferToken == 0 && h.Relics.Revision == 0
		})
	})
	pause(a, func(l *party) {
		h := l.world.Players[b.PlayerID()]
		h.Dead = true
		h.Resources.HP = 0
	})
	waitSnapshot(t, b, func(s p.Snapshot) bool {
		return slices.ContainsFunc(s.Players, func(h p.PlayerState) bool { return h.ID == b.PlayerID() && h.Dead && h.Relics.Locked })
	})
	pause(a, func(l *party) {
		w := l.world
		w.Players[a.PlayerID()].Position = w.Dungeon.Room("m02").Bounds.Center().Add(p.Vec2{Y: 2})
		w.Step(config.FixedDelta)
	})
	waitSnapshot(t, b, func(s p.Snapshot) bool {
		return slices.ContainsFunc(s.Players, func(h p.PlayerState) bool {
			return h.ID == b.PlayerID() && !h.Dead && h.Resources.HP == h.Resources.MaxHP*.3
		})
	})
	collect("m01", 0)
	first := inventory(a, 1)
	if len(first.History) != 1 || !reflect.DeepEqual(inventory(b, 1), first) {
		t.Fatal("lost offline reward")
	}
	n := uint32(1)
	for _, id := range []p.RoomID{"m08", "m14", "m19", "m10", "m26", "m22"} {
		var found bool
		if id == "m22" {
			before := inventory(b, n)
			pause(a, func(l *party) {
				w := l.world
				w.Players[a.PlayerID()].Position = w.Dungeon.Room(id).Bounds.Center()
				w.Step(config.FixedDelta)
			})
			waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Enemies) > 0 })
			b.Close()
			waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 1 })
			b = connect(p.Guardian)
			mid := inventory(b, n)
			before.Locked = true
			if !reflect.DeepEqual(before, mid) {
				t.Fatal("combat reconnect", before, mid)
			}
		}
		pause(a, func(l *party) {
			w := l.world
			r := w.Dungeon.Room(id)
			if r.Role != d.RoleCombat {
				return
			}
			w.Players[a.PlayerID()].Position = r.Bounds.Center()
			w.Step(config.FixedDelta)
			// Several of the same seven treasure rooms now have waves.
			// Exercise the real clearance and payout after the last pack.
			for i := 0; i < config.MazeMaxWaves*(config.MazeMaxPause+2) && r.State == d.RoomActive; i++ {
				for _, e := range w.Enemies {
					e.HP, e.Dead = 0, true
				}
				w.Step(config.FixedDelta)
			}
			if r.State != d.RoomCleared {
				t.Fatal("treasure room did not clear", id)
			}
			found = len(w.Snapshot().Chests) > int(n)
		})
		if found {
			if id == "m22" {
				pause(a, func(l *party) { l.world.Players[b.PlayerID()].Relics.Best[p.WindSpurs] = 3 })
			}
			collect(id, n)
			n++
		}
	}
	ra, rb := inventory(a, 7), inventory(b, 7)
	if ra.Revision != 7 || rb.Revision != 7 || rb.Best[p.WindSpurs] != 3 || ra.Best[p.WindSpurs] != 1 || ra.Shards != 1 || rb.Shards != 2 || ra.Slots[1] != p.WindSpurs || rb.Slots[1] != p.Sundial || ra.OfferToken != 0 || rb.OfferToken != 0 || !ra.History[6].Equipped || rb.History[6].ShardDelta != 1 {
		t.Fatal(ra, rb)
	}
	// Supply the two missing items and enough currency for one purchase.
	pause(a, func(l *party) {
		for _, h := range l.world.Players {
			r := &h.Relics
			r.Best[p.StoneSeal] = 3
			r.Best[p.HunterTip] = 1
			r.Shards = 3
			r.Revision++
		}
	})
	before := inventory(b, 8)
	other := inventory(a, 8)
	var spare p.Relic
	for k := p.Feather; k < p.RelicCount; k++ {
		if before.Best[k] == 0 {
			t.Fatal("missing type", k, before)
		}
		if !slices.Contains(before.Slots[:], k) {
			spare = k
		}
	}
	cmd := p.Action{Kind: p.ActionEquip, Relic: spare, RelicRevision: before.Revision, Sequence: seq + 1}
	for range 2 {
		if err := b.SendAction(cmd); err != nil {
			t.Fatal(err)
		}
	}
	after := inventory(b, before.Revision+1)
	if after.Revision != before.Revision+1 || after.Slots[0] != spare || !reflect.DeepEqual(other, inventory(a, before.Revision)) {
		t.Fatal("swap", after)
	}
	buy := p.Action{Kind: p.ActionImproveRelic, Sequence: seq + 2, Relic: spare, RelicRevision: before.Revision}
	if err := a.SendAction(buy); err != nil {
		t.Fatal(err)
	}
	if err := b.SendAction(buy); err != nil {
		t.Fatal(err)
	}
	got := inventory(a, before.Revision+1)
	if got.Shards != 0 || got.Best[p.HunterTip] != 2 || got.Slots != other.Slots || after.Shards != 3 {
		t.Fatal(got, after)
	}
	buy.Sequence++
	buy.RelicRevision = after.Revision
	if err := b.SendAction(buy); err != nil {
		t.Fatal(err)
	}
	after = inventory(b, after.Revision+1)
	if after.Shards != 0 || after.Best[p.HunterTip] != 2 || after.Slots[0] != spare || after.Revision != before.Revision+2 {
		t.Fatal(after)
	}
	// B breaks an equipped relic and A's inventory is unchanged. The
	// first reliable action wins even if a stale UI retries with a new sequence.
	dismantle := p.Action{Kind: p.ActionDismantleRelic, Relic: spare, RelicRevision: after.Revision, Sequence: seq + 6}
	for range 2 {
		if err := b.SendAction(dismantle); err != nil {
			t.Fatal(err)
		}
		dismantle.Sequence++
	}
	after = inventory(b, after.Revision+1)
	if after.Best[spare] != 0 || after.Slots[0] != 0 || after.Shards != 1 || !after.History[len(after.History)-1].Dismantled || !reflect.DeepEqual(got, inventory(a, got.Revision)) {
		t.Fatal("private inventory dismantle", after)
	}
	b.Close()
	waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	b = connect(p.Guardian)
	if !reflect.DeepEqual(after, inventory(b, after.Revision)) {
		t.Fatal("reconnect")
	}
	fresh := NewServer("", 15)
	fresh.UseMaze(false)
	run, err := fresh.prepareParty()
	if err != nil {
		t.Fatal(err)
	}
	if err = run.world.AddPlayer(1, string(p.Guardian), p.Guardian); err != nil || run.meta.RunID == a.Run.RunID || run.snapshot().Players[0].Relics != nil {
		t.Fatal("run reset", err)
	}
}

func TestRejectProtocol31(t *testing.T) {
	s := NewServer("", 15)
	reply := s.lobbyRequest(1, p.Message{Kind: p.MessageCreate, Hello: &p.Hello{Protocol: 31, Name: "Old"}})
	if reply.Kind != p.MessageError || reply.Error != "protocol version mismatch" {
		t.Fatal(reply)
	}
}
