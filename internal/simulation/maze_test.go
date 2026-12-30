package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"reflect"
	"slices"
	"testing"
)

func mazeGates(t *testing.T, d *dungeon.Dungeon, from, to *dungeon.Room) (*dungeon.Door, *dungeon.Door) {
	t.Helper()
	for _, e := range d.Neighbors(from.ID) {
		if e.To == to.ID {
			return d.Doors[e.Exit], d.Doors[e.Entry]
		}
	}
	t.Fatalf("no passage %s -> %s", from.ID, to.ID)
	return nil, nil
}

// Walk the threshold centers even when the passage is diagonal. Follow
// the four cardinal approaches immediately around a spring.
func mazeCross(t *testing.T, w *World, p *Player, to *dungeon.Room) {
	t.Helper()
	from := w.Dungeon.Room(p.RoomID)
	a, b := from.Bounds.Center(), to.Bounds.Center()
	exit, entry := mazeGates(t, w.Dungeon, from, to)
	dir := entry.Inward
	walk := func(target protocol.Vec2) {
		for i := 0; i < 350 && !w.Victory; i++ {
			if to.Role == dungeon.RoleFinal && w.canOpenCrypt(p) {
				if err := w.ApplyAction(p.ID, protocol.Action{Kind: protocol.ActionOpenCrypt, Sequence: p.LastActionSequence + 1}); err != nil {
					t.Fatal(err)
				}
			}
			delta := target.Sub(p.Position)
			if delta.Length() < .01 {
				return
			}
			p.Input.Move = delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
			p.InputAge = 0
			w.Step(config.FixedDelta)
			p.Input.Move = protocol.Vec2{}
			if w.king != nil {
				playKing(t, w)
			}
			for j := 0; w.inCombat() && j < config.HordeMaxWaves*(config.HordeMaxPause+config.HordeRise+2); j++ {
				for _, e := range w.Enemies {
					if !e.Dead {
						w.damageEnemy(e, 10000, p.ID)
					}
				}
				w.Step(config.FixedDelta)
			}
		}
		if !w.Victory {
			t.Fatal("blocked", p.Position, target)
		}
	}
	if from.Role == dungeon.RoleRest {
		v := p.Position.Sub(a).Normalize()
		for n := 0; n < 4 && v.Dot(dir) < .99; n++ {
			next := v.Perp()
			walk(a.Add(v.Add(next).Mul(2)))
			walk(a.Add(next.Mul(2)))
			v = next
		}
	}
	if to.Role == dungeon.RoleRest {
		b = b.Sub(dir.Mul(2))
	}
	walk(exit.Position)
	walk(entry.Position)
	walk(b)
	if !to.Visited || to.State != dungeon.RoomCleared || p.RoomID != to.ID {
		t.Fatal("failed crossing", to.ID)
	}
}

func TestMazeDoorReturn(t *testing.T) {
	g, err := dungeon.GenerateMaze(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	for i, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian} {
		if err := w.AddPlayer(protocol.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	d := w.Dungeon
	scout, leader := w.Players[1], w.Players[2]
	for _, e := range d.Neighbors(d.FindRoom(d.Start)) {
		gate := d.Doors[e.Entry]
		t.Log("seed 42", gate.Inward, "enemies", len(d.Room(e.To).Spawns))
		if gate.Inward.X == 0 {
			continue
		}
		walkGraphHero(t, w, scout, d.Start)
		walkGraphHero(t, w, scout, gate.Position.Add(gate.Inward.Mul(.1)))
		w.RemovePlayer(1)
		walkGraphHero(t, w, leader, d.Start)
		walkGraphHero(t, w, leader, gate.Position.Add(gate.Inward.Mul(1.2)))
		if !gate.Closed || d.CanOccupy(scout.Position, config.PlayerRadius) {
			t.Fatal("door did not cover scout")
		}
		if err := w.AddPlayer(3, scout.Name, scout.Class); err != nil {
			t.Fatal(err)
		}
		back := w.Players[3]
		if back.RoomID != e.To || !d.CanOccupy(back.Position, config.PlayerRadius) || gate.Near(back.Position) {
			t.Fatal("unsafe return")
		}
	}
	if w.Players[3] == nil {
		t.Fatal("missing side gate")
	}
}

func TestOptionalDetour(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	w.EnableCurse(true)
	if err = w.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	d, p := w.Dungeon, w.Players[1]
	branch := d.Room(w.curse.Room)
	entry := d.Neighbors(branch.ID)[0]
	gate := d.Opening(entry)
	path := func(goal func(*dungeon.Room) bool) []protocol.RoomID {
		q := []protocol.RoomID{p.RoomID}
		prev := map[protocol.RoomID]protocol.RoomID{p.RoomID: ""}
		for i := 0; i < len(q); i++ {
			id := q[i]
			if goal(d.Room(id)) {
				var out []protocol.RoomID
				for ; id != p.RoomID; id = prev[id] {
					out = append(out, id)
				}
				slices.Reverse(out)
				return out
			}
			for _, e := range d.Neighbors(id) {
				if _, seen := prev[e.To]; !seen && e.To != branch.ID && d.Room(e.To).Role != dungeon.RoleFinal {
					prev[e.To] = id
					q = append(q, e.To)
				}
			}
		}
		t.Fatal("no path")
		return nil
	}
	travel := func(route []protocol.RoomID) {
		t.Log(route)
		for _, id := range route {
			mazeCross(t, w, p, d.Room(id))
		}
	}
	parent := func(r *dungeon.Room) bool { return r.ID == entry.To }
	travel(path(parent))
	t.Log("branch", branch.ID, "gate", gate, "parent", entry.To)
	original := p.Position
	outer := d.Doors[entry.Entry].Position
	walkGraphHero(t, w, p, outer)
	walkGraphHero(t, w, p, gate.Position.Add(outer.Sub(gate.Position).Normalize().Mul(2)))
	if branch.Visited || w.inCombat() || !slices.ContainsFunc(w.Snapshot().Thresholds, func(h protocol.Threshold) bool { return h.Room == branch.ID && h.Blood }) {
		t.Fatal("preview")
	}
	walkGraphHero(t, w, p, outer)
	walkGraphHero(t, w, p, original)
	travel(path(func(r *dungeon.Room) bool { return !r.Visited && r.Combat() }))
	travel(path(func(r *dungeon.Room) bool { return !r.Visited && r.Role == dungeon.RoleRest }))
	if err = w.ActivateFountain(1); err != nil {
		t.Fatal(err)
	}
	chooseFirstReward(t, w, p)
	travel(path(parent))
	mazeCross(t, w, p, branch)
	if !w.curse.Open || !d.CanOccupy(w.curse.Position, config.PlayerRadius) || d.Doors[entry.Exit].Blocked() {
		t.Fatal("blocked deal")
	}
	token := w.dealFor(p).Token
	mazeCross(t, w, p, d.Room(entry.To))
	mazeCross(t, w, p, branch)
	if token == 0 || w.dealFor(p).Token != token || len(p.Used) != 1 {
		t.Fatal("revisit")
	}
	mazeCross(t, w, p, d.Room(entry.To))
	travel(path(func(r *dungeon.Room) bool { return !r.Visited && r.Combat() }))
	if w.curse.Open || w.dealFor(p).Token != 0 {
		t.Fatal("expired")
	}
}

func TestMazeRoutes(t *testing.T) {
	for _, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric} {
		t.Run(string(c), func(t *testing.T) { mazeRoutes(t, c) })
	}
}
func mazeRoutes(t *testing.T, class protocol.ClassID) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	var first protocol.Offer
	for _, long := range []bool{false, true} {
		w := layoutWorld(t, 15, g.Layout)
		w.EnableCurse(true)
		branch := w.Dungeon.Room(w.curse.Room)
		if err := w.AddPlayer(1, "Tester", class); err != nil {
			t.Fatal(err)
		}
		p, d := w.Players[1], w.Dungeon
		start := d.Room(p.RoomID)
		var direct, detour []*dungeon.Room
		for _, edge := range d.Neighbors(start.ID) {
			prev, r := start, d.Room(edge.To)
			var route []*dungeon.Room
			for r.Role != dungeon.RoleRest {
				route = append(route, r)
				for _, e := range d.Neighbors(r.ID) {
					if e.To != prev.ID {
						prev, r = r, d.Room(e.To)
						break
					}
				}
			}
			route = append(route, r)
			if len(route) == 2 {
				direct = route
			} else {
				detour = route
			}
		}
		take := func(r *dungeon.Room) {
			if r.Role != dungeon.RoleRest {
				return
			}
			if err := w.ActivateFountain(1); err != nil {
				t.Fatal(err)
			}
			if p.Level == 1 {
				if first.Token != 0 && !reflect.DeepEqual(first, p.Offer) {
					t.Fatal("branch changed reward")
				}
				first = p.Offer
			}
			chooseFirstReward(t, w, p)
			if w.ActivateFountain(1) == nil {
				t.Fatal("reward replay")
			}
		}
		travel := func(route []*dungeon.Room) {
			for _, r := range route {
				if r.Role == dungeon.RoleFinal || !long {
					t.Log("route", r.ID, r.Bounds.Center())
				}
				mazeCross(t, w, p, r)
			}
		}
		if long {
			travel(detour)
		} else {
			travel(direct)
		}
		spring := d.Room(p.RoomID)
		take(spring)
		if long {
			travel([]*dungeon.Room{direct[0], start})
			travel(detour)
			w.RemovePlayer(1)
			if err := w.AddPlayer(1, "Tester", class); err != nil {
				t.Fatal(err)
			}
			p = w.Players[1]
			if w.ActivateFountain(1) == nil || p.Level != 2 {
				t.Fatal("loop reward replay")
			}
			// Visit every side branch before taking the final exit.
			var explore func(*dungeon.Room)
			explore = func(r *dungeon.Room) {
				for _, e := range d.Neighbors(r.ID) {
					next := d.Room(e.To)
					if next.Visited || next.Role == dungeon.RoleFinal {
						continue
					}
					mazeCross(t, w, p, next)
					take(next)
					explore(next)
					mazeCross(t, w, p, r)
				}
			}
			explore(spring)
			beforeFinal := view.Discover(d, w.Snapshot(), p.ID)
			if len(beforeFinal.Rooms) != len(d.Rooms)-1 || len(beforeFinal.Exits) == 0 ||
				len(beforeFinal.Links)+len(beforeFinal.Exits) != len(d.Transitions) ||
				len(beforeFinal.Springs) != len(p.Used) {
				t.Fatal("incomplete discoveries before final encounter")
			}
			for _, f := range beforeFinal.Springs {
				if !f.Used {
					t.Fatal("missing personal reward", f.Position)
				}
			}
			if len(p.Used) < 6 || len(p.Used) != len(d.Fountains) {
				t.Fatal("missing choices", p.Level)
			}
		}
		// The topology still allows reaching the crypt's approach without
		// visiting the optional curse branch, but the campaign key now
		// comes only from the actual knight encounter. Navigate genuine
		// corridors to Morgrave, physically collect the drop, then route
		// onwards to the final boss (no altar awakening required).
		pathTo := func(goal func(*dungeon.Room) bool) []*dungeon.Room {
			origin := d.Room(p.RoomID)
			q := []*dungeon.Room{origin}
			parent := map[protocol.RoomID]*dungeon.Room{origin.ID: nil}
			for i := 0; i < len(q); i++ {
				r := q[i]
				if goal(r) {
					var path []*dungeon.Room
					for ; r != origin; r = parent[r.ID] {
						path = append(path, r)
					}
					slices.Reverse(path)
					return path
				}
				for _, edge := range d.Neighbors(r.ID) {
					next := d.Room(edge.To)
					if _, ok := parent[next.ID]; ok || (!long && next == branch) || next.Role == dungeon.RoleAltar || next.Role == dungeon.RoleFinal && !goal(next) {
						continue
					}
					parent[next.ID] = r
					q = append(q, next)
				}
			}
			t.Fatal("missing required campaign route", p.RoomID)
			return nil
		}
		if key := w.Snapshot().CryptKey; key == nil || !key.Collected {
			travel(pathTo(func(r *dungeon.Room) bool { return r.Role == dungeon.RoleMiniboss }))
			if key := w.Snapshot().CryptKey; key == nil {
				t.Fatal("routed Morgrave defeat produced no key")
			} else if !key.Collected {
				walkGraphHero(t, w, p, key.Position)
				if !w.Snapshot().CryptKey.Collected {
					t.Fatal("actual walk did not collect crypt key")
				}
				walkGraphHero(t, w, p, d.Room(p.RoomID).Bounds.Center())
			}
		}
		if !w.Snapshot().CryptKey.Collected || d.Room("morgrave").State != dungeon.RoomCleared {
			t.Fatal("final route skipped genuine key prerequisite")
		}
		travel(pathTo(func(r *dungeon.Room) bool { return r.Role == dungeon.RoleFinal }))

		expectedDrops := 0
		for _, room := range d.Rooms {
			danger, err := room.InitialDanger()
			if err != nil {
				t.Fatal(err)
			}
			if room.Visited && room.Role == dungeon.RoleCombat && danger.Band == dungeon.High {
				expectedDrops++
			}
		}
		for _, drop := range p.pending {
			if drop.Rank != 1 {
				t.Fatal(drop)
			}
		}
		if len(p.pending) != expectedDrops || expectedDrops == 0 || p.pending[0].Room != direct[0].ID {
			t.Fatal("route rewards including returns and final", expectedDrops, p.Relics)
		}
		if branch.Visited != long {
			t.Fatal("optional branch", branch.ID)
		}
		if !w.Victory || !long && detour[0].Visited || len(w.Enemies) != 1 || w.Snapshot().Enemies[0].Kind != protocol.Lich {
			t.Fatal("wrong outcome", len(w.Enemies))
		}
		if long {
			complete := view.Discover(d, w.Snapshot(), p.ID)
			if len(complete.Rooms) != len(d.Rooms) || len(complete.Links) != len(d.Transitions) || len(complete.Exits) != 0 {
				t.Fatal("incomplete map after long route")
			}
		}
		t.Log("long", long, "choices", len(p.Used), "ticks", w.Tick)
	}
}
