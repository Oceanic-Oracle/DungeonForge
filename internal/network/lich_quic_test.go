package network

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Gob treats absent and allocated-empty slices equally. Compare semantic
// membership and order, not a local slice header which cannot cross the wire.
func sameLichWire(a, b *p.LichState) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	if !slices.Equal(x.Zones, y.Zones) || !slices.Equal(x.Summons, y.Summons) {
		return false
	}
	x.Zones, y.Zones, x.Summons, y.Summons = nil, nil, nil, nil
	return reflect.DeepEqual(x, y)
}

// Check the wire data taken from an actual encounter, not an invented model
// of one. Repeated and reordered transport fragments must still yield exactly
// one copy of this tick's spell, summon IDs and persistent hazard geometry.
func checkLichPackets(t *testing.T, s p.Snapshot) {
	t.Helper()
	packets, err := p.EncodeSnapshotPackets(s)
	if err != nil || len(packets) < 2 {
		t.Fatal("expected fragmented maze snapshot", len(packets), err)
	}
	var a p.SnapshotAssembler
	var got *p.Snapshot
	total := 0
	for i := len(packets) - 1; i >= 0; i-- {
		b := packets[i]
		total += len(b)
		if len(b) > p.MaxDatagramSize {
			t.Fatal("oversized snapshot fragment", len(b))
		}
		d, err := p.DecodeDatagram(b)
		if err != nil || d.Fragment == nil {
			t.Fatal("invalid fragment", i, err)
		}
		if i == len(packets)-1 {
			if _, complete, err := a.Push(*d.Fragment); err != nil || complete {
				t.Fatal("early assembly", err)
			}
		}
		v, complete, err := a.Push(*d.Fragment)
		if err != nil || complete != (i == 0) {
			t.Fatal("premature/missing complete state", i, complete, err)
		}
		if complete {
			got = v
		}
	}
	if got == nil || got.Tick != s.Tick || got.RunID != s.RunID || !sameLichWire(got.Lich, s.Lich) {
		t.Fatal("Lich wire state changed", got, s.Lich)
	}
	t.Logf("phase %d: %d bytes in %d datagrams", s.Lich.Phase, total, len(packets))
}

// The test clock stops the game, not QUIC: map installation, clients, the
// reliable welcome, duplicate snapshots and reconnect processing are real.
// This lets us reconnect on the *same* authoritative cast tick, even on a
// loaded runner, then advance across precisely one contact.
func TestLichLockedCastAndRuinsQUIC(t *testing.T) {
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(false)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	go s.acceptLoop(ctx)
	pump := func(pred func() bool) {
		t.Helper()
		for !pred() {
			select {
			case <-ctx.Done():
				t.Fatal("server commands timed out")
			default:
			}
			s.processCommands(ctx)
			time.Sleep(time.Millisecond)
		}
	}
	connect := func(class p.ClassID) *Client {
		t.Helper()
		type result struct {
			c   *Client
			err error
		}
		ch := make(chan result, 1)
		go func() { v, e := Connect(ctx, s.Addr(), string(class), class); ch <- result{v, e} }()
		var cl *Client
		pump(func() bool {
			select {
			case r := <-ch:
				if r.err != nil {
					t.Fatal(r.err)
				}
				cl = r.c
				return true
			default:
				return false
			}
		})
		t.Cleanup(cl.Close)
		return cl
	}
	host, ranger, cleric := connect(p.Guardian), connect(p.Ranger), connect(p.Cleric)
	room := s.membership[host.PlayerID()]
	if err := host.SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	pump(func() bool { return room.started })
	w := room.world
	finishOpeningOnStoppedClock(t, w)
	var final *dungeon.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			final = r
		}
	}
	if final == nil {
		t.Fatal("no final room")
	}
	for _, h := range w.Players {
		h.InvulnerableUntil = w.Time + 600
	}
	prepareBossTestArena(t, w, final)
	w.Players[host.PlayerID()].Position = final.Bounds.Center()
	w.Step(config.FixedDelta)
	revealLichFixture(t, w)
	if l := w.Snapshot().Lich; l == nil || l.Phase != 1 {
		t.Fatal("Lich not installed in final room", l)
	}
	advance := func(ready func(p.Snapshot) bool) p.Snapshot {
		t.Helper()
		for range 2400 {
			v := room.snapshot()
			if v.Defeat || v.Victory || v.Lich == nil {
				t.Fatal("unexpected end before requested cast", v.Defeat, v.Victory, v.Tick)
			}
			if ready(v) {
				return v
			}
			w.Step(config.FixedDelta)
		}
		t.Fatal("cast not observed", room.snapshot().Lich)
		return p.Snapshot{}
	}
	broadcast := func(v p.Snapshot, clients ...*Client) {
		t.Helper()
		s.broadcastSnapshot(room)
		for _, cl := range clients {
			got := waitSnapshot(t, cl, func(n p.Snapshot) bool { return n.Tick == v.Tick && n.Lich != nil })
			if got.RunID != v.RunID || !sameLichWire(got.Lich, v.Lich) {
				t.Fatal("client changed cast", got.Lich, v.Lich)
			}
		}
	}
	volley := advance(func(v p.Snapshot) bool {
		return v.Lich.Phase == 1 && v.Lich.Action == p.LichVolley && v.Lich.End > v.Tick
	})
	broadcast(volley, host, ranger, cleric)
	// Exact duplicate fragments are normally suppressed by the client. A
	// later tick of the same cast must still be delivered once, unchanged.
	s.broadcastSnapshot(room)
	w.Step(config.FixedDelta)
	follow := room.snapshot()
	if !sameLichWire(volley.Lich, follow.Lich) {
		t.Fatal("one tick restarted the cast")
	}
	broadcast(follow, host, ranger, cleric)
	volley = follow
	checkLichPackets(t, volley)
	rejoin := func(v p.Snapshot, reconnectTarget bool) {
		t.Helper()
		// Both spectator and locked-target reconnects keep the same shot.
		// A returning hero has a *new* transport ID but the same character.
		slot, class := &ranger, p.Ranger
		if reconnectTarget {
			switch v.Lich.TargetID {
			case host.PlayerID():
				slot, class = &host, p.Guardian
			case ranger.PlayerID():
			case cleric.PlayerID():
				slot, class = &cleric, p.Cleric
			default:
				t.Fatal("no real victim on locked volley", v.Lich)
			}
		} else if (*slot).PlayerID() == v.Lich.TargetID {
			slot, class = &cleric, p.Cleric
		}
		id := (*slot).PlayerID()
		(*slot).Close()
		pump(func() bool { return w.Players[id] == nil })
		*slot = connect(class)
		initial := waitSnapshot(t, *slot, func(s p.Snapshot) bool { return s.RunID == v.RunID })
		expected := *v.Lich
		if reconnectTarget {
			expected.TargetID = (*slot).PlayerID()
			if expected.TargetID == id {
				t.Fatal("transport ID did not change")
			}
		}
		if initial.Tick != v.Tick || initial.King != nil || !sameLichWire(initial.Lich, &expected) {
			t.Fatal("reconnect restarted or dropped spell", &expected, initial.Lich)
		}
		w.Players[(*slot).PlayerID()].InvulnerableUntil = w.Time + 600
	}
	rejoin(volley, false)
	rejoin(room.snapshot(), true)
	for w.Tick <= volley.Lich.End {
		w.Step(config.FixedDelta)
	}
	if n := w.Snapshot().Lich; n == nil || (n.Action == p.LichVolley && n.Start == volley.Lich.Start) {
		t.Fatal("same cast replayed after its deadline", n)
	}
	boss := w.Enemies[volley.Lich.ID]
	boss.HP = boss.MaxHP * .52
	withAdds := advance(func(v p.Snapshot) bool { return v.Lich.Phase == 2 && (v.Lich.Immune || len(v.Lich.Summons) > 0) })
	broadcast(withAdds, host, ranger, cleric)
	checkLichPackets(t, withAdds)
	rejoin(withAdds, false)
	seen := map[p.EntityID]bool{}
	for _, id := range withAdds.Lich.Summons {
		if seen[id] || w.Enemies[id] == nil {
			t.Fatal("stale/duplicate summon", id)
		}
		seen[id] = true
	}
	for _, e := range w.Enemies {
		if e.Kind == p.LichCrystal {
			e.HP = 0
			e.Dead = true
		}
	}
	boss.HP = boss.MaxHP * .19
	ruined := advance(func(v p.Snapshot) bool {
		if v.Lich.Phase != 3 {
			return false
		}
		for _, z := range v.Lich.Zones {
			if z.Kind == p.LichCollapse && z.Start <= v.Tick && z.Impact <= v.Tick {
				return true
			}
		}
		return false
	})
	broadcast(ruined, host, ranger, cleric)
	checkLichPackets(t, ruined)
	rejoin(ruined, false)
}
