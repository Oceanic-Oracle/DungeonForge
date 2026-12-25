package network

import (
	"context"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestMazeCurseModes(t *testing.T) {
	for _, seed := range []int64{1, 15, 42, 9079, -1} {
		s := NewServer("", seed)
		s.UseMaze(false)
		var base *party
		for _, mode := range []string{"", "on", "deal", "off"} {
			if err := s.UseCurse(mode); err != nil {
				t.Fatal(err)
			}
			p, err := s.prepareParty()
			if err != nil {
				t.Fatal(err)
			}
			d := p.world.Dungeon
			if base == nil {
				base = p
			} else if p.meta.MapHash != base.meta.MapHash || !reflect.DeepEqual(d, base.world.Dungeon) {
				t.Fatal("mode changed map", seed)
			}
			room := d.MazeCurse(seed)
			if p.snapshot().Curse != (protocol.Curse{}) {
				t.Fatal("leaked assignment")
			}
			gate := d.Neighbors(room.ID)[0]
			d.Room(gate.To).Visited = true
			snap := p.snapshot()
			if snap.Curse != (protocol.Curse{}) || !slices.ContainsFunc(snap.Thresholds, func(h protocol.Threshold) bool { return h.Room == room.ID && h.Blood == (mode != "off") }) {
				t.Fatal(mode)
			}
			room.Visited = true
			c := p.snapshot().Curse
			if (c.Room == room.ID) != (mode != "off") || c.WithRune != (mode == "" || mode == "on") {
				t.Fatal(mode, c)
			}
			room.Visited = false
			d.Room(gate.To).Visited = false
		}
	}
}

func TestMazeLobbies(t *testing.T) {
	s := NewServer("", 42)
	s.UseMaze(true)
	if s.UseTestEncounter("swarm") == nil || s.UseTrait("off") == nil || s.UseCurse("on") != nil {
		t.Fatal("flags")
	}
	l := func() *party {
		p, err := s.prepareParty()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := l(), l()
	if a.meta.Seed == b.meta.Seed || a.meta.RunID == b.meta.RunID || a.meta.MapHash == b.meta.MapHash {
		t.Fatal("auto seed")
	}
	s.UseMaze(false)
	a, b = l(), l()
	if a.meta.Seed != 42 || a.meta.RunID == b.meta.RunID || a.meta.MapHash != b.meta.MapHash {
		t.Fatal("repeat seed")
	}
}

// A controllable simulation clock keeps the normal QUIC handshake, commands,
// personal snapshots and disconnect handling while accelerating the long run.
func mazeClock(t *testing.T) (*Server, context.Context, func(protocol.ClassID) *Client, func(*Client, func(*party))) {
	return mazeClockWithSeedPolicy(t, false)
}

func mazeClockWithSeedPolicy(t *testing.T, auto bool) (*Server, context.Context, func(protocol.ClassID) *Client, func(*Client, func(*party))) {
	s := NewServer("127.0.0.1:0", 15)
	s.UseMaze(auto)
	return partyTestClock(t, s, auto)
}

func partyTestClock(t *testing.T, s *Server, auto bool) (*Server, context.Context, func(protocol.ClassID) *Client, func(*Client, func(*party))) {
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(s.Close)
	go s.acceptLoop(ctx)
	paused := make(chan chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second / protocol.TickRate)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case resume := <-paused:
				select {
				case <-ctx.Done():
					return
				case <-resume:
				}
			case <-ticker.C:
				s.processCommands(ctx)
				for _, p := range s.rooms {
					p.world.Step(config.FixedDelta)
					s.broadcastEvents(p)
					if p.world.Tick%protocol.SnapshotEvery == 0 {
						s.broadcastSnapshot(p)
					}
				}
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	connect := func(class protocol.ClassID) *Client {
		c, err := Connect(ctx, s.Addr(), string(class), class)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		raw, hash, err := c.Map.Public().Encode()
		if err != nil || hash != c.Run.MapHash || c.Run.Mode != "maze" || c.Run.Generator != dungeon.MazeVersion || (!auto && len(c.Map.Rooms) != 70) {
			t.Fatal("install", err)
		}
		altars := 0
		for _, room := range c.Map.Rooms {
			if room.Role == dungeon.RoleAltar {
				altars++
				neighbors := c.Map.Neighbors(room.ID)
				if len(neighbors) != 1 || c.Map.Room(neighbors[0].To).Role != dungeon.RoleCombat {
					t.Fatal("altar link after install", room.ID)
				}
			}
		}
		if altars != 3 {
			t.Fatal("missing altars", altars)
		}
		t.Log("map bytes", len(raw))
		return c
	}
	return s, ctx, connect, func(host *Client, fn func(*party)) {
		resume := make(chan struct{})
		select {
		case paused <- resume:
		case <-ctx.Done():
			t.Fatal("clock timeout")
		}
		defer close(resume)
		fn(s.membership[host.PlayerID()])
	}
}
func TestMazeQUIC(t *testing.T) {
	s, ctx, connect, pause := mazeClock(t)
	host, peer, third := connect(protocol.Ranger), connect(protocol.Guardian), connect(protocol.Cleric)
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 3 && s.WaitingHost == 0 })
	control := func(fn func(*party)) { pause(host, fn) }
	var door string
	control(func(p *party) {
		w := p.world
		d := w.Dungeon
		for _, e := range d.Neighbors(d.FindRoom(d.Start)) {
			if danger, err := d.Room(e.To).InitialDanger(); err == nil && danger.Band == dungeon.Low {
				door = e.Entry
			}
		}
		gate := d.Doors[door]
		if gate == nil {
			t.Fatal("missing low route")
		}
		w.Players[peer.PlayerID()].Position = gate.Position.Sub(gate.Inward)
		for _, e := range d.Neighbors(d.FindRoom(d.Start)) {
			if e.Entry != door {
				g := d.Doors[e.Entry]
				w.Players[host.PlayerID()].Position = g.Position.Sub(g.Inward)
			}
		}
	})
	for _, cl := range []*Client{host, peer} {
		snap := waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			return len(s.Thresholds) == 2 && len(s.Players) == 3 && s.Players[0].Position.Distance(cl.Map.Start) > 5 && s.Players[1].Position.Distance(cl.Map.Start) > 5
		})
		if snap.Curse != (protocol.Curse{}) || snap.Thresholds[0].Bones == snap.Thresholds[1].Bones {
			t.Fatal("preview", snap.Thresholds)
		}
	}
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	peer = connect(protocol.Guardian)
	waitSnapshot(t, peer, func(s protocol.Snapshot) bool { return len(s.Thresholds) == 2 })
	control(func(p *party) {
		w := p.world
		gate := w.Dungeon.Doors[door]
		w.Players[peer.PlayerID()].Position = gate.Position
	})
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	control(func(p *party) {
		w := p.world
		g := w.Dungeon.Doors[door]
		player := w.Players[host.PlayerID()]
		player.Position = g.Position.Sub(g.Inward)
		for i := 0; i < 20 && !g.Closed; i++ {
			player.Input.Move = g.Inward
			player.InputAge = 0
			w.Step(config.FixedDelta)
		}
		player.Input.Move = protocol.Vec2{}
		if !g.Closed {
			t.Fatal("gate not closed")
		}
	})
	peer = connect(protocol.Guardian)
	compare := func(end bool) {
		var first protocol.Snapshot
		for _, c := range []*Client{host, peer, third} {
			snap := waitSnapshot(t, c, func(s protocol.Snapshot) bool { return s.Victory == end && len(s.Players) == 3 && len(s.Enemies) > 0 })
			if snap.RunID != host.Run.RunID || len(snap.Rooms) != 70 || first.RunID != 0 && (!slices.Equal(first.Doors, snap.Doors) || !slices.Equal(first.Rooms, snap.Rooms)) {
				t.Fatal("desync")
			}
			first = snap
			packets, err := protocol.EncodeSnapshotPackets(snap)
			if err != nil {
				t.Fatal(err)
			}
			size := 0
			for _, packet := range packets {
				size += len(packet)
			}
			t.Log("victory", end, "snapshot bytes", size, "packets", len(packets))
		}
	}
	compare(false)
	var clearFight func(*dungeon.Room)
	control(func(p *party) {
		w := p.world
		d := w.Dungeon
		returning := w.Players[peer.PlayerID()]
		if !d.CanOccupy(returning.Position, config.PlayerRadius) || d.Doors[door].Near(returning.Position) || returning.RoomID != w.Players[host.PlayerID()].RoomID {
			t.Fatal("unsafe return")
		}
		// Skip travel between arenas here. The simulation test walks the entire route.
		clearFight = func(r *dungeon.Room) {
			for i := 0; i < 400 && r.State == dungeon.RoomActive; i++ {
				for _, e := range w.Enemies {
					e.Dead = true
					e.HP = 0
				}
				w.Step(config.FixedDelta)
			}
			if r.State != dungeon.RoomCleared {
				t.Fatal("stalled", r.ID)
			}
		}
		clearFight(d.Room(returning.RoomID))
	})
	third.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 })
	peer = checkMazeDealQUIC(t, control, host, peer, connect, clearFight)
	peer = checkSpringQUIC(t, control, host, peer, connect)
	third = connect(protocol.Cleric)
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 3 })
	control(func(p *party) {
		w := p.world
		d := w.Dungeon
		var final *dungeon.Room
		visit := func(r *dungeon.Room) {
			hero := w.Players[host.PlayerID()]
			hero.Position = r.Bounds.Center()
			if r.Role == dungeon.RoleRest {
				hero.Position.Y += 2
			}
			w.Step(config.FixedDelta)
			if !r.Visited {
				t.Fatal("missed", r.ID)
			}
			clearFight(r)
			if r.Role == dungeon.RoleRest {
				if err := w.ActivateFountain(hero.ID); err != nil {
					t.Fatal(err)
				}
				a := protocol.Action{Choice: 1, OfferToken: hero.Offer.Token}
				if hero.Offer.Choices[0].Skill != "" {
					a.Slot = protocol.SlotQ
				}
				if err := w.ChooseUpgrade(hero.ID, a); err != nil {
					t.Fatal(err)
				}
			}
			w.DrainEvents()
		}
		for _, r := range d.AllRooms() {
			if r.Role == dungeon.RoleFinal {
				final = r
				continue
			}
			if !r.Visited {
				visit(r)
			}
		}
		if len(w.Players[host.PlayerID()].Used) != 12 {
			t.Fatal("missing history")
		}
		if final == nil || w.Snapshot().King != nil {
			t.Fatal("premature reveal")
		}
	})
	third.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && s.King == nil })
	for _, cl := range []*Client{host, peer} {
		if cl.Map.Room("m64").Role != dungeon.RoleCombat || len(cl.Map.Room("m64").Spawns) != 0 {
			t.Fatal("public boss")
		}
	}
	var expected float32
	control(func(p *party) {
		w := p.world
		hero := w.Players[host.PlayerID()]
		hero.Position = w.Dungeon.Room("m64").Bounds.Center()
		w.Step(config.FixedDelta)
		k := w.Snapshot().King
		if k == nil || w.Enemies[k.ID].HP != 1485 {
			t.Fatal("activation")
		}
		for _, h := range w.Players {
			h.InvulnerableUntil = 0
			h.Resources.HP = h.Resources.MaxHP
		}
		expected = hero.Resources.HP - config.KingSweepDamage
		for i := 0; i < int(config.KingIntro)+15 && w.Snapshot().King.Action != protocol.Sweep; i++ {
			w.Step(config.FixedDelta)
		}
		if k := w.Snapshot().King; k.Action != protocol.Sweep {
			t.Fatal("first sweep was not scheduled", k)
		}
	})
	check := func(cl *Client, phase int, action protocol.KingAction, hp float32) *protocol.KingState {
		snap := waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			return s.King != nil && s.King.Phase == phase && s.King.Action == action
		})
		if !slices.ContainsFunc(snap.Enemies, func(e protocol.EnemyState) bool { return e.ID == snap.King.ID && e.HP == hp && e.MaxHP == 1485 }) {
			t.Fatal("king HP")
		}
		return snap.King
	}
	sweep := check(host, 1, protocol.Sweep, 1485)
	other := check(peer, 1, protocol.Sweep, 1485)
	if sweep.SwingSide != 1 || sweep.Direction != other.Direction || sweep.End != other.End || sweep.End-sweep.Start != config.KingSweepTicks {
		t.Fatal("different sweep lock", sweep, other)
	}
	control(func(p *party) {
		w := p.world
		for w.Tick < sweep.End {
			w.Step(config.FixedDelta)
		}
		if w.Players[host.PlayerID()].Resources.HP != expected {
			t.Fatal("sweep damage", expected, w.Players[host.PlayerID()].Resources.HP)
		}
	})
	for _, cl := range []*Client{host, peer} {
		k := check(cl, 1, protocol.Recover, 1485)
		if k.LastAction != protocol.Sweep || k.Contact != k.Start {
			t.Fatal("missing sweep contact", k)
		}
	}
	control(func(p *party) {
		w := p.world
		w.Enemies[w.Snapshot().King.ID].HP = 700
		w.Step(config.FixedDelta)
	})
	roar := check(host, 2, protocol.Roar, 700)
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	peer = connect(protocol.Guardian)
	if !reflect.DeepEqual(roar, check(peer, 2, protocol.Roar, 700)) {
		t.Fatal("transformation restarted")
	}
	control(func(p *party) {
		w := p.world
		for w.Tick < roar.End {
			w.Step(config.FixedDelta)
		}
		if len(w.Enemies) != 1 || w.Players[host.PlayerID()].Resources.HP != expected {
			t.Fatal("unexpected summon or damage from transformation")
		}
		if k := w.Snapshot().King; k.LastAction != protocol.Roar || k.Contact != w.Tick {
			t.Fatal("missing transformation contact", k)
		}
		w.Enemies[roar.ID].HP = 450
		w.Step(config.FixedDelta)
	})
	for _, cl := range []*Client{host, peer} {
		waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			return s.King != nil && s.King.Phase == 2 && s.King.Action != protocol.Roar
		})
	}
	third = connect(protocol.Cleric)
	waitSnapshot(t, third, func(s protocol.Snapshot) bool { return s.King != nil && s.King.Phase == 2 })
	control(func(p *party) {
		w := p.world
		b := w.Enemies[roar.ID]
		b.HP = 0
		b.Dead = true
		for range 3 {
			w.Step(config.FixedDelta)
		}
		if !w.Victory || w.Defeat || len(w.Enemies) != 1 || w.Snapshot().King != nil {
			t.Fatal("end")
		}
		s.broadcastEvents(p)
	})
	compare(true)
	for _, cl := range []*Client{host, peer} {
		wins := 0
		timer := time.NewTimer(500 * time.Millisecond)
	collect:
		for {
			select {
			case event := <-cl.Events():
				if event.Kind == protocol.EventDefeat {
					t.Fatal("conflicting end")
				}
				if event.Kind == protocol.EventVictory {
					wins++
				}
			case <-timer.C:
				break collect
			}
		}
		if wins != 1 {
			t.Fatal("victory events", wins)
		}
	}
	lobby, err := Dial(ctx, s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer lobby.Close()
	if _, err = lobby.Request(ctx, protocol.MessageCreate, "Scout", protocol.LobbyInfo{Limit: 1}, ""); err != nil {
		t.Fatal(err)
	}
	fresh, err := lobby.Join(ctx, "Scout", protocol.Ranger)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	initial := waitSnapshot(t, fresh, func(s protocol.Snapshot) bool { return len(s.Rooms) == 70 })
	c := view.Discover(fresh.Map, initial, fresh.PlayerID())
	if initial.Players[0].Relics != nil || initial.King != nil || len(initial.Enemies) != 0 || initial.Curse != (protocol.Curse{}) || initial.Players[0].Deal != (protocol.Deal{}) || len(initial.Thresholds) != 2 || initial.RunID == host.Run.RunID || fresh.Run.MapHash != host.Run.MapHash || len(c.Rooms) != 1 || len(c.Springs)+len(c.Links) != 0 {
		t.Fatal("stale discoveries")
	}
}

func checkMazeDealQUIC(t *testing.T, control func(func(*party)), host, peer *Client, connect func(protocol.ClassID) *Client, clearFight func(*dungeon.Room)) *Client {
	control(func(p *party) {
		w := p.world
		room := w.Dungeon.MazeCurse(p.meta.Seed)
		w.Players[host.PlayerID()].Position = room.Bounds.Center()
		w.Step(config.FixedDelta)
		for id, hero := range w.Players {
			hero.InvulnerableUntil = 0
			w.Projectiles[id] = &simulation.Projectile{ID: id, Hostile: true, Position: hero.Position, Life: 1, Damage: 1, Radius: .1}
		}
		w.Step(config.FixedDelta)
	})
	for _, cl := range []*Client{host, peer} {
		snap := waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			return s.Curse.WithRune && len(s.Players) == 2 && s.Players[0].Rune.Due > 0 && s.Players[1].Rune.Due > 0
		})
		if snap.Curse.Position != (protocol.Vec2{}) || snap.Players[0].Rune.Position == snap.Players[1].Rune.Position {
			t.Fatal("runes")
		}
	}
	control(func(p *party) {
		w := p.world
		clearFight(w.Dungeon.MazeCurse(p.meta.Seed))
		pos := w.Snapshot().Curse.Position
		for _, hero := range w.Players {
			hero.Position = pos
			pos.Y += 1
		}
	})
	read := func(cl *Client, resolved bool) protocol.PlayerState {
		var out protocol.PlayerState
		waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			if !s.Curse.Open {
				return false
			}
			for _, p := range s.Players {
				if p.ID == cl.PlayerID() {
					out = p
				} else if p.Deal != (protocol.Deal{}) {
					t.Fatal("remote deal")
				}
			}
			return out.Deal.Resolved() == resolved && (resolved || out.Deal.Token != 0)
		})
		return out
	}
	reconnect := func() {
		peer.Close()
		waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
		peer = connect(protocol.Guardian)
	}
	token := read(peer, false).Deal.Token
	reconnect()
	if read(peer, false).Deal.Token != token {
		t.Fatal("stale offer")
	}
	for i, cl := range []*Client{peer, host} {
		a := protocol.Action{Kind: protocol.ActionDeal, Sequence: 5, Choice: 3 - 2*i, OfferToken: read(cl, false).Deal.Token}
		if err := cl.SendAction(a); err != nil {
			t.Fatal(err)
		}
		if p := read(cl, true); p.Deal.Chains != (i == 0) || p.Deal.Accepted != (i == 1) {
			t.Fatal(p.Deal)
		}
		a.Sequence++
		if err := cl.SendAction(a); err != nil {
			t.Fatal(err)
		}
	}
	reconnect()
	if p := read(peer, true); !p.Deal.Chains || p.Resources.MaxHP != 180 {
		t.Fatal("lost purchase")
	}
	return peer
}

func checkSpringQUIC(t *testing.T, control func(func(*party)), host, peer *Client, connect func(protocol.ClassID) *Client) *Client {
	var spring protocol.RoomID
	var gate *dungeon.Door
	control(func(p *party) {
		w := p.world
		d := w.Dungeon
		f := d.Fountains[0]
		spring = d.FindRoom(f.Position)
		gate = d.RoomDoors(d.Room(spring))[0]
		ally := w.Players[peer.PlayerID()]
		ally.Dead = true
		ally.Resources.HP = 0
		hero := w.Players[host.PlayerID()]
		hero.Position = gate.Position.Add(gate.Inward.Mul(.2))
		w.Step(config.FixedDelta)
		if d.Room(spring).Visited || !ally.Dead {
			t.Fatal("preview triggered discovery")
		}
		hero.Position = f.Position.Sub(gate.Inward.Mul(2))
		w.Step(config.FixedDelta)
	})
	discovered := func(s protocol.Snapshot) bool {
		return slices.ContainsFunc(s.Rooms, func(r protocol.RoomState) bool { return r.ID == spring && r.Visited })
	}
	for _, client := range []*Client{host, peer} {
		snap := waitSnapshot(t, client, discovered)
		if c := view.Discover(client.Map, snap, client.PlayerID()); len(c.Springs) != 1 || c.Springs[0].Used {
			t.Fatal("revival consumed reward")
		}
		if !slices.ContainsFunc(snap.Players, func(p protocol.PlayerState) bool {
			return p.ID == peer.PlayerID() && !p.Dead && p.Resources.HP == p.Resources.MaxHP*.3
		}) {
			t.Fatal("revival missing")
		}
	}
	if err := host.SendAction(protocol.Action{Kind: protocol.ActionFountain, Sequence: 12}); err != nil {
		t.Fatal(err)
	}
	var offer protocol.Offer
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		for _, player := range s.Players {
			if player.ID == host.PlayerID() {
				offer = player.Offer
			}
		}
		return offer.Token != 0
	})
	control(func(p *party) {
		for _, g := range p.world.Dungeon.RoomDoors(p.world.Dungeon.Room(spring)) {
			if g.Blocked() {
				t.Fatal("locked spring")
			}
		}
	})
	action := protocol.Action{Kind: protocol.ActionUpgrade, Choice: 1, Sequence: 13, OfferToken: offer.Token}
	if offer.Choices[0].Skill != "" {
		action.Slot = protocol.SlotQ
	}
	if err := host.SendAction(action); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, host, func(s protocol.Snapshot) bool {
		return slices.ContainsFunc(s.Players, func(p protocol.PlayerState) bool { return p.ID == host.PlayerID() && p.Used[offer.Fountain] })
	})
	peer.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 1 })
	peer = connect(protocol.Guardian)
	remote := view.Discover(peer.Map, waitSnapshot(t, peer, discovered), peer.PlayerID())
	local := view.Discover(host.Map, waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && discovered(s) }), host.PlayerID())
	if !reflect.DeepEqual(local.Rooms, remote.Rooms) || !reflect.DeepEqual(local.Links, remote.Links) ||
		!reflect.DeepEqual(local.Exits, remote.Exits) || !reflect.DeepEqual(local.Doors, remote.Doors) {
		t.Fatal("different maps after reconnect")
	}
	if len(local.Springs) != 1 || len(remote.Springs) != 1 || local.Springs[0].Position != remote.Springs[0].Position ||
		!local.Springs[0].Used || remote.Springs[0].Used {
		t.Fatal("personal reward after reconnect")
	}
	control(func(p *party) {
		w := p.world
		d := w.Dungeon
		hero, ally := w.Players[host.PlayerID()], w.Players[peer.PlayerID()]
		ally.Dead = true
		ally.Resources.HP = 0
		hero.Position = gate.Position.Sub(gate.Inward.Mul(2))
		w.Step(config.FixedDelta)
		hero.Position = d.Room(spring).Bounds.Center().Sub(gate.Inward.Mul(2))
		w.Step(config.FixedDelta)
		if !ally.Dead || w.ActivateFountain(hero.ID) == nil || hero.Level != 2 {
			t.Fatal("spring replay")
		}
	})
	return peer
}
