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
		if err != nil || hash != c.Run.MapHash || c.Run.Mode != "maze" || c.Run.Generator != dungeon.MazeVersion {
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
	finishOpeningQUIC(t, host, peer, third)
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
			snap := waitSnapshot(t, c, func(s protocol.Snapshot) bool {
				return s.Victory == end && len(s.Players) == 3 && (end || len(s.Enemies) > 0)
			})
			if snap.RunID != host.Run.RunID || len(snap.Rooms) != len(c.Map.Rooms) || first.RunID != 0 && (!slices.Equal(first.Doors, snap.Doors) || !slices.Equal(first.Rooms, snap.Rooms)) {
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
	var guardID, altarID, finalID protocol.RoomID
	var finalKeyDoor string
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
		for _, r := range d.Rooms {
			if r.Role == dungeon.RoleFinal {
				finalID = r.ID
			}
			if slices.ContainsFunc(r.Spawns, func(x dungeon.Spawn) bool { return x.Kind == protocol.Morgrave }) {
				if guardID != "" {
					t.Fatal("duplicate Morgrave")
				}
				guardID = r.ID
				for _, e := range d.Neighbors(r.ID) {
					if d.Room(e.To).Role == dungeon.RoleAltar {
						altarID = e.To
					}
				}
			}
		}
		if guardID == "" || altarID == "" || finalID == "" || guardID == finalID {
			t.Fatal("missing separate encounters", guardID, altarID, finalID)
		}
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
		// Take a combat room before each outstanding spring. A real campaign
		// no longer pays multiple levels for walking between empty basins.
		var fights, rests, other []*dungeon.Room
		for _, r := range d.AllRooms() {
			if r.ID == finalID || r.ID == guardID || r.ID == altarID || r.Visited {
				continue
			}
			switch r.Role {
			case dungeon.RoleCombat:
				fights = append(fights, r)
			case dungeon.RoleRest:
				rests = append(rests, r)
			default:
				other = append(other, r)
			}
		}
		for _, spring := range rests {
			if len(fights) == 0 {
				t.Fatal("no combat left for next spring")
			}
			visit(fights[0])
			fights = fights[1:]
			visit(spring)
		}
		for _, r := range append(fights, other...) {
			visit(r)
		}
		if len(w.Players[host.PlayerID()].Used) != len(d.Fountains) {
			t.Fatal("missing history")
		}
		if w.Victory || w.Snapshot().King != nil || w.Snapshot().Lich != nil || w.Snapshot().CryptKey != nil {
			t.Fatal("premature reveal or key")
		}
		// The final predecessor was really visited and cleared during this
		// route. A missing Morgrave key alone must still keep the Lich sealed.
		for _, e := range d.Neighbors(finalID) {
			finalKeyDoor = e.Exit
		}
		if finalKeyDoor == "" || !d.Doors[finalKeyDoor].Blocked() || d.CampaignBossReady(d.Room(finalID)) {
			t.Fatal("could bypass mandatory Morgrave key")
		}
		w.Players[host.PlayerID()].Position = d.Room(finalID).Bounds.Center()
		w.Step(config.FixedDelta)
		if w.Snapshot().Lich != nil || d.Room(finalID).Visited {
			t.Fatal("premature final arena activation")
		}
	})
	third.Close()
	waitSnapshot(t, host, func(s protocol.Snapshot) bool { return len(s.Players) == 2 && s.King == nil })
	for _, cl := range []*Client{host, peer} {
		if cl.Map.Room(finalID).Role != dungeon.RoleCombat || len(cl.Map.Room(finalID).Spawns) != 0 || cl.Map.Room(guardID).Role != dungeon.RoleCombat || len(cl.Map.Room(guardID).Spawns) != 0 {
			t.Fatal("public boss")
		}
	}
	const duoKingHP = config.MazeKingHP + config.MazeKingPerAlly
	var expected float32
	control(func(p *party) {
		w := p.world
		hero := w.Players[host.PlayerID()]
		hero.Position = w.Dungeon.Room(guardID).Bounds.Center()
		w.Step(config.FixedDelta)
		k := w.Snapshot().King
		if k == nil || w.Enemies[k.ID].HP != duoKingHP {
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
		if !slices.ContainsFunc(snap.Enemies, func(e protocol.EnemyState) bool { return e.ID == snap.King.ID && e.HP == hp && e.MaxHP == duoKingHP }) {
			t.Fatal("king HP")
		}
		return snap.King
	}
	sweep := check(host, 1, protocol.Sweep, duoKingHP)
	other := check(peer, 1, protocol.Sweep, duoKingHP)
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
		k := check(cl, 1, protocol.Recover, duoKingHP)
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
	var dropped protocol.CryptKeyState
	control(func(p *party) {
		w := p.world
		// Keep the other players away from the contact. The key must be a
		// visible world drop before anyone touches it, not an automatic award.
		for _, h := range w.Players {
			h.InvulnerableUntil = w.Time + 60
		}
		for _, cl := range []*Client{peer, third} {
			h := w.Players[cl.PlayerID()]
			h.Position = keyFarPosition(t, w, w.Dungeon.Room(guardID), w.Enemies[roar.ID].Position)
			h.Input.Move = protocol.Vec2{}
		}
		finishMazeBossWithArrow(t, w, host.PlayerID(), roar.ID)
		if w.Victory || w.Defeat || w.Snapshot().King != nil || w.Dungeon.Room(guardID).State != dungeon.RoomCleared {
			t.Fatal("side boss incorrectly ended the run")
		}
		key := w.Snapshot().CryptKey
		if key == nil || key.RoomID != guardID || key.Collected || key.DropTick == 0 || key.CollectTick != 0 || !w.Dungeon.CanOccupy(key.Position, config.PlayerRadius) {
			t.Fatal("Morgrave did not drop one accessible uncollected key", key)
		}
		dropped = *key
		if w.Dungeon.CampaignBossReady(w.Dungeon.Room(finalID)) || !w.Dungeon.Doors[finalKeyDoor].Blocked() {
			t.Fatal("death alone opened final gate")
		}
		for _, door := range w.Dungeon.RoomDoors(w.Dungeon.Room(guardID)) {
			if door.Blocked() {
				t.Fatal("uncleared side gate", door.ID)
			}
		}
		s.broadcastEvents(p)
	})
	for _, cl := range []*Client{host, peer, third} {
		v := waitSnapshot(t, cl, func(v protocol.Snapshot) bool {
			return !v.Victory && v.King == nil && v.Lich == nil && v.CryptKey != nil && slices.ContainsFunc(v.Rooms, func(r protocol.RoomState) bool { return r.ID == guardID && r.State == dungeon.RoomCleared })
		})
		if *v.CryptKey != dropped || !keyDoorSnapshot(t, v, finalKeyDoor).KeyLocked || !keyDoorSnapshot(t, v, finalKeyDoor).Closed {
			t.Fatal("clients disagree on key/locked Lich gate", v.CryptKey)
		}
	}
	// Reconnect while the drop is on the floor, then test access without
	// pickup and collect it as the non-host guardian. Every player should
	// receive the same persistent party key state.
	peer.Close()
	waitSnapshot(t, host, func(v protocol.Snapshot) bool { return len(v.Players) == 2 })
	peer = connect(protocol.Guardian)
	v := waitSnapshot(t, peer, func(v protocol.Snapshot) bool { return v.CryptKey != nil })
	if *v.CryptKey != dropped {
		t.Fatal("uncollected key reset on reconnect", v.CryptKey)
	}
	var collected protocol.CryptKeyState
	control(func(p *party) {
		w := p.world
		w.Players[host.PlayerID()].Position = w.Dungeon.Room(finalID).Bounds.Center()
		w.Step(config.FixedDelta)
		if w.Snapshot().Lich != nil || w.Dungeon.Room(finalID).Visited || w.Snapshot().CryptKey.Collected {
			t.Fatal("uncollected key allowed Lich entry")
		}
		h := w.Players[peer.PlayerID()]
		h.Position, h.RoomID, h.Input.Move = dropped.Position, guardID, protocol.Vec2{}
		w.Step(config.FixedDelta)
		k := w.Snapshot().CryptKey
		if k == nil || !k.Collected || k.DropTick != dropped.DropTick || k.CollectTick < k.DropTick || w.Dungeon.CampaignBossReady(w.Dungeon.Room(finalID)) || !w.Dungeon.Doors[finalKeyDoor].Blocked() {
			t.Fatal("party pickup must leave final approach locked", k)
		}
		collected = *k
	})
	for _, cl := range []*Client{host, peer, third} {
		v := waitSnapshot(t, cl, func(v protocol.Snapshot) bool { return v.CryptKey != nil && v.CryptKey.Collected })
		if *v.CryptKey != collected || !keyDoorSnapshot(t, v, finalKeyDoor).KeyLocked || !keyDoorSnapshot(t, v, finalKeyDoor).Closed {
			t.Fatal("party pickup not replicated", v.CryptKey)
		}
	}
	control(func(p *party) {
		w := p.world
		h := w.Players[host.PlayerID()]
		h.Position = w.Dungeon.Room(altarID).Bounds.Center()
		w.Step(config.FixedDelta)
		snap := w.Snapshot()
		if !slices.ContainsFunc(snap.Players, func(h protocol.PlayerState) bool {
			return h.ID == host.PlayerID() && h.Awakening != nil && h.Awakening.Offer.Room == altarID
		}) {
			t.Fatal("guarded altar did not offer normal personal awakening")
		}
		h.Position = w.Dungeon.Room(guardID).Bounds.Center()
		w.Step(config.FixedDelta)
		if w.Snapshot().King != nil || w.Victory || w.Snapshot().CryptKey == nil || *w.Snapshot().CryptKey != collected {
			t.Fatal("guard or key reset on backtrack")
		}
		gate := w.Dungeon.Doors[finalKeyDoor]
		h.Position = gate.Position.Sub(gate.Inward.Mul(1.5))
		if err := w.ApplyAction(h.ID, protocol.Action{Kind: protocol.ActionOpenCrypt, Sequence: h.LastActionSequence + 1}); err != nil {
			t.Fatal(err)
		}
		h.Position = w.Dungeon.Room(finalID).Bounds.Center()
		w.Step(config.FixedDelta)
	})
	for _, cl := range []*Client{host, peer, third} {
		waitSnapshot(t, cl, func(s protocol.Snapshot) bool {
			return !s.Victory && s.King == nil && s.Lich != nil && s.Lich.Phase == 1
		})
	}
	control(func(p *party) {
		w := p.world
		l := w.Snapshot().Lich
		if l == nil {
			t.Fatal("no final lich")
		}
		finishMazeBossWithArrow(t, w, host.PlayerID(), l.ID)
		if !w.Victory || w.Defeat || w.Snapshot().Lich != nil {
			t.Fatal("Lich did not end run once")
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
	initial := waitSnapshot(t, fresh, func(s protocol.Snapshot) bool { return len(s.Rooms) == len(fresh.Map.Rooms) })
	c := view.Discover(fresh.Map, initial, fresh.PlayerID())
	if initial.Players[0].Relics != nil || initial.King != nil || initial.Lich != nil || initial.CryptKey != nil || len(initial.Enemies) != 0 || initial.Curse != (protocol.Curse{}) || initial.Players[0].Deal != (protocol.Deal{}) || len(initial.Thresholds) != 2 || initial.RunID == host.Run.RunID || fresh.Run.MapHash != host.Run.MapHash || len(c.Rooms) != 1 || len(c.Springs)+len(c.Links) != 0 {
		t.Fatal("stale discoveries")
	}
}

// Accelerate the HP grind without bypassing the actual final player attack,
// projectile contact, kill handling, room reward or network victory event.
func finishMazeBossWithArrow(t *testing.T, w *simulation.World, hero, boss protocol.EntityID) {
	t.Helper()
	h, b := w.Players[hero], w.Enemies[boss]
	if b != nil && b.Kind == protocol.Lich {
		if l := w.Snapshot().Lich; l != nil && l.Action == protocol.LichIntro {
			revealLichFixture(t, w)
			// Wait an ordinary stationary cast after the reveal pause;
			// other tests intentionally finish a moving/active caster.
			for range 600 {
				l = w.Snapshot().Lich
				if l != nil && (l.Action == protocol.LichGrasp || l.Action == protocol.LichVolley || l.Action == protocol.LichCurse) && l.End >= w.Tick+12 {
					break
				}
				w.Step(config.FixedDelta)
			}
		}
	}
	if h.Class != protocol.Ranger || b == nil || b.Dead {
		t.Fatal("bad finishing actor")
	}
	for n := 0; n < 180 && (w.Time < h.StunnedUntil || h.AttackCooldown > 0); n++ {
		w.Step(config.FixedDelta)
	}
	distance := float32(2)
	if b.Kind == protocol.Morgrave {
		// Finish at range during an ordinary static window so the world
		// drop can be observed before any hero's proximity pickup.
		distance = 4
		for range 600 {
			k := w.Snapshot().King
			if k != nil && (k.Action == protocol.Recover || k.Action == protocol.Roar || k.Action == protocol.Exposed) && k.End >= w.Tick+12 && w.Time >= h.StunnedUntil && h.AttackCooldown <= 0 {
				break
			}
			w.Step(config.FixedDelta)
		}
		for id, peer := range w.Players {
			if id != h.ID {
				peer.Position = keyFarPosition(t, w, w.Dungeon.Room(b.RoomID), b.Position)
				peer.Input.Move = protocol.Vec2{}
			}
		}
	}
	for _, dir := range []protocol.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		pos := b.Position.Sub(dir.Mul(distance))
		if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.Dungeon.LineClear(pos, b.Position) {
			continue
		}
		h.Position = pos
		h.Aim = dir
		h.Input.Aim = dir
		h.Input.Move = protocol.Vec2{}
		h.InputAge = 0
		break
	}
	b.HP = 1
	if err := w.ApplyAction(h.ID, protocol.Action{Kind: protocol.ActionAttack, Sequence: h.LastActionSequence + 1}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30 && !b.Dead; i++ {
		h.InputAge = 0
		w.Step(config.FixedDelta)
	}
	if !b.Dead {
		t.Fatal("the authoritative finisher never struck", b.Kind, b.Position, h.Position)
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
