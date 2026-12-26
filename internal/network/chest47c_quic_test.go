package network

import (
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Real two-client QUIC: first successful claim (including a duplicate) is
// public, but each participant's remaining inventory/offer stays private.
func TestChest47cSharedLidQUIC(t *testing.T) {
	_, _, connect, pause := mazeClock(t)
	a, b := connect(p.Ranger), connect(p.Guardian)
	send := func(c *Client, a p.Action) {
		t.Helper()
		if err := c.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	send(a, p.Action{Kind: p.ActionStart, Sequence: 1})
	waitSnapshot(t, a, func(s p.Snapshot) bool { return len(s.Players) == 2 && s.WaitingHost == 0 })
	finishOpeningQUIC(t, a, b)
	pause(a, func(l *party) {
		w := l.world
		room := w.Dungeon.Room("m01")
		w.Players[a.PlayerID()].Position = room.Bounds.Center()
		w.Step(config.FixedDelta)
		for i := 0; i < 400 && room.State == dungeon.RoomActive; i++ {
			for _, e := range w.Enemies {
				e.Dead = true
			}
			w.Step(config.FixedDelta)
		}
		ss := w.Snapshot()
		if len(ss.Chests) != 1 || ss.Chests[0].Opened {
			t.Fatal("fresh chest", ss.Chests)
		}
		for _, h := range w.Players {
			h.Position = ss.Chests[0].Position
		}
		ss = w.Snapshot()
		for _, h := range ss.Players {
			if h.ID == b.PlayerID() {
				w.Players[h.ID].Relics.Best[h.Relics.Nearby.Kind] = 1
			}
		}
	})
	wait := func(c *Client, pred func(p.Chest, *p.Relics) bool) p.Snapshot {
		t.Helper()
		return waitSnapshot(t, c, func(s p.Snapshot) bool {
			if len(s.Chests) != 1 {
				return false
			}
			for _, h := range s.Players {
				if h.ID != c.PlayerID() && h.Relics != nil {
					t.Fatal("private relics leaked")
				}
				if h.ID == c.PlayerID() && h.Relics != nil && pred(s.Chests[0], h.Relics) {
					return true
				}
			}
			return false
		})
	}
	offer := func(c *Client, open bool, seq uint32, slot int) p.Action {
		t.Helper()
		var out p.Action
		wait(c, func(ch p.Chest, r *p.Relics) bool {
			if ch.Opened != open || r.OfferToken == 0 {
				return false
			}
			out = p.Action{Kind: p.ActionClaim, Chest: ch.Room, OfferToken: r.OfferToken, RelicRevision: r.Revision, Choice: slot, Sequence: seq}
			return true
		})
		return out
	}
	bad := offer(b, false, 2, 0) // duplicate requires -1, so it must be rejected
	send(b, bad)
	rejected := time.NewTimer(4 * time.Second)
	defer rejected.Stop()
	for {
		select {
		case ev := <-b.Events():
			if ev.Kind == p.EventRejected {
				goto rejectionReceived
			}
		case <-rejected.C:
			t.Fatal("missing rejected claim event")
		}
	}
rejectionReceived:

	wait(a, func(ch p.Chest, r *p.Relics) bool { return !ch.Opened && r.OfferToken != 0 && r.Revision == 0 })
	// Cancelling a local preview transmits no action; leaving range also does
	// not open the prop or revoke the pending reward.
	pause(a, func(l *party) { l.world.Players[b.PlayerID()].Position = l.world.Dungeon.Start })
	wait(b, func(ch p.Chest, r *p.Relics) bool { return !ch.Opened && r.OfferToken == 0 && r.Revision == 0 })
	pause(a, func(l *party) { l.world.Players[b.PlayerID()].Position = l.world.Snapshot().Chests[0].Position })
	claim := offer(b, false, 3, -1)
	send(b, claim)
	send(b, claim)
	wait(b, func(ch p.Chest, r *p.Relics) bool {
		return ch.Opened && r.Revision == 1 && r.OfferToken == 0 && r.Shards == 1 && len(r.History) == 1
	})
	wait(a, func(ch p.Chest, r *p.Relics) bool {
		return ch.Opened && r.Revision == 0 && r.OfferToken != 0 && len(r.History) == 0
	})
	// Reconnect the still-unclaimed peer: the shared lid and private offer survive.
	a.Close()
	waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	a = connect(p.Ranger)
	pause(b, func(l *party) { l.world.Players[a.PlayerID()].Position = l.world.Snapshot().Chests[0].Position })
	// A chooses to dismantle a new find instead of spending a slot. The
	// pending reward, spent entitlement and shard survive reconnect.
	salvage := offer(a, true, 3, p.DismantleChestChoice)
	send(a, salvage)
	salvage.Sequence++
	send(a, salvage)
	wait(a, func(ch p.Chest, r *p.Relics) bool {
		return ch.Opened && r.Revision == 1 && r.OfferToken == 0 && r.Shards == 1 && r.Slots == ([3]p.Relic{}) && len(r.History) == 1 && r.History[0].Dismantled
	})
	a.Close()
	waitSnapshot(t, b, func(s p.Snapshot) bool { return len(s.Players) == 1 })
	a = connect(p.Ranger)
	wait(a, func(ch p.Chest, r *p.Relics) bool {
		return ch.Opened && r.Shards == 1 && r.Revision == 1 && len(r.History) == 1 && r.History[0].Dismantled
	})
	wait(b, func(ch p.Chest, r *p.Relics) bool {
		return ch.Opened && r.Revision == 1 && r.Shards == 1 && len(r.History) == 1
	})
	pause(b, func(l *party) { l.world.Players[a.PlayerID()].Position = l.world.Dungeon.Start })
	wait(a, func(ch p.Chest, r *p.Relics) bool { return ch.Opened && r.OfferToken == 0 && len(r.History) == 1 })
	pause(b, func(l *party) { l.world.Players[a.PlayerID()].Position = l.world.Snapshot().Chests[0].Position })
	wait(a, func(ch p.Chest, r *p.Relics) bool { return ch.Opened && r.OfferToken == 0 && len(r.History) == 1 })
}
