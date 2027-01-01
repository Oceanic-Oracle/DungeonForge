package dungeon

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

type MazeStats struct{ Rooms, Edges, Springs, Distance, OnPath int }

func matchesGroup(r *Room, group []protocol.EnemyKind) bool {
	if len(group) != len(r.Spawns) || len(r.Waves) != 0 {
		return false
	}
	for i, s := range r.Spawns {
		if s.Kind != group[i] || s.Trait != "" {
			return false
		}
	}
	return true
}

// Walk each branch up to its first reward, counting only actual encounters.
func earlyFork(d *Dungeon, start *Room) bool {
	paths := map[protocol.RoomID][2]int{}
	for _, first := range d.Neighbors(start.ID) {
		prev, cur := start.ID, first.To
		heavy, easy := 0, 0
		for n := 0; n < len(d.Rooms); n++ {
			r := d.Room(cur)
			if r.Role == RoleRest {
				p := paths[cur]
				if heavy == 1 && easy == 0 {
					p[0] = heavy
				}
				if heavy == 0 {
					p[1] = easy
				}
				paths[cur] = p
				if p[0] > 0 && p[1] > p[0] {
					return true
				}
				break
			}
			if r.Role != RoleCombat {
				break
			}
			danger, err := r.InitialDanger()
			if err != nil || danger.Horde {
				break
			}
			if danger.Band == High {
				heavy++
			} else if danger.Band == Low {
				easy++
			} else {
				break
			}
			next := d.Neighbors(cur)
			if len(next) != 2 {
				break
			}
			if next[0].To == prev {
				next[0] = next[1]
			}
			prev, cur = cur, next[0].To
		}
	}
	return false
}

func CheckMaze(l Layout) (MazeStats, error) {
	s := MazeStats{Rooms: len(l.Rooms), Edges: len(l.Transitions), Springs: len(l.Fountains)}
	if s.Rooms < MinMazeRooms || s.Rooms > MaxMazeRooms || s.Springs < minSprings || s.Springs > maxSprings || s.Edges < s.Rooms {
		return s, fmt.Errorf("maze size")
	}
	d, err := l.NewDungeon()
	if err != nil {
		return s, err
	}
	if _, err = d.Public().Install(); err != nil {
		return s, err
	}
	start := d.Room(d.FindRoom(d.Start))
	if err := checkAltars(d); err != nil {
		return s, err
	}
	if d.MazeCurse(1) == nil {
		return s, fmt.Errorf("missing optional combat leaf")
	}
	if !earlyFork(d, start) {
		return s, fmt.Errorf("missing early bypass")
	}
	// Do not expand the final vertex. A BFS tie uses canonical neighbor order.
	queue := []*Room{start}
	dist := map[protocol.RoomID]int{start.ID: 0}
	rewards := map[protocol.RoomID]int{}
	leaves, hordes, traits, rests := 0, 0, 0, 0
	for i := 0; i < len(queue); i++ {
		r := queue[i]
		if r.Role == RoleCombat && len(r.Waves) == 0 {
			danger, err := r.InitialDanger()
			a, c, spears, spirits, ghouls, necromancers := 0, 0, 0, 0, 0, 0
			for _, spawn := range r.Spawns {
				if (spawn.Elite || spawn.Trait != "") && spawn.Kind != W && spawn.Kind != A && spawn.Kind != C {
					return s, fmt.Errorf("invalid maze modifier %s", r.ID)
				}
				switch spawn.Kind {
				case W, rat, skull, protocol.Shieldbearer, protocol.CaveSpider, protocol.PossessedKnight, protocol.Gargoyle, protocol.BoneGolem:
				case A:
					a++
				case C:
					c++
				case spear:
					spears++
				case protocol.Spirit:
					spirits++
				case protocol.Ghoul:
					ghouls++
				case protocol.Necromancer:
					necromancers++
				default:
					return s, fmt.Errorf("invalid maze group %s", r.ID)
				}
			}
			soloScout := len(r.Spawns) == 1 && (spears == 1 || a == 1 || r.Spawns[0].Kind == W || campaignRole(r.Spawns[0].Kind))
			pair := len(r.Spawns) == 2 && spears == 2
			if err != nil || danger.Score == 0 || len(r.Spawns) > len(slots) || (len(r.Spawns) < 2 && !soloScout) ||
				c > 1 || a > 2 || ghouls > 2 || necromancers > 1 || (spears+spirits > 1 && !pair) {
				return s, fmt.Errorf("invalid maze group %s", r.ID)
			}
		}
		for sz := 1; sz <= protocol.MaxParty; sz++ {
			if !validRoleGroup(r, sz) {
				return s, fmt.Errorf("unsafe specialist formation %s/%d", r.ID, sz)
			}
		}
		if err := checkArena(d, r); err != nil {
			return s, err
		}
		if len(r.Waves) > 0 {
			if len(r.Waves) < config.MazeMinWaves {
				return s, fmt.Errorf("short campaign horde %s", r.ID)
			}
			hordes++
		}
		for _, spawn := range r.Spawns {
			if spawn.Trait != "" && r.Role == RoleCombat {
				traits++
			}
		}
		if r.Role == RoleRest {

			rests++
			if !slices.ContainsFunc(d.Fountains, func(f Fountain) bool { return f.Position == r.Bounds.Center() }) {
				return s, fmt.Errorf("missing fountain %s", r.ID)
			}
		}
		if r.Role == RoleFinal {
			if !matchesGroup(r, []protocol.EnemyKind{protocol.Lich}) || r.Spawns[0].Elite {
				return s, fmt.Errorf("final group")
			}
			s.Distance, s.OnPath = dist[r.ID], rewards[r.ID]
			continue
		}
		edges := d.Neighbors(r.ID)
		if len(edges) == 1 && r != start {
			leaves++
		}
		for _, e := range edges {
			if _, ok := dist[e.To]; ok {
				continue
			}
			next := d.Room(e.To)
			dist[e.To] = dist[r.ID] + 1
			rewards[e.To] = rewards[r.ID] + btoi(next.Role == RoleRest)
			queue = append(queue, next)
		}
	}
	if len(queue) != s.Rooms || rests != s.Springs || leaves == 0 || hordes != config.MazeHordes || traits == 0 {
		return s, fmt.Errorf("reachable=%d/%d rests=%d/%d optional leaves=%d hordes=%d traits=%d", len(queue), s.Rooms, rests, s.Springs, leaves, hordes, traits)
	}
	return s, nil
}

func checkArena(d *Dungeon, r *Room) error {
	if r.Combat() != (len(r.Spawns)+len(r.Waves) > 0) || r.Combat() != (r.State == RoomIdle) || r.Visited != (r.Role == RoleStart) {
		return fmt.Errorf("invalid encounter %s", r.ID)
	}
	b := r.Bounds
	local := Dungeon{Rooms: []*Room{r}}
	for _, p := range d.Props {
		if !b.Contains(p.Position) {
			continue
		}
		margin := max(p.Radius, p.Half.Length())
		if !inside(b, p.Position, margin) {
			return fmt.Errorf("protruding prop %s", r.ID)
		}
		local.Props = append(local.Props, p)
	}
	if r.Role == RoleRest {
		for _, v := range []protocol.Vec2{{X: 2}, {X: -2}, {Y: 2}, {Y: -2}} {
			if !local.CanOccupy(r.Bounds.Center().Add(v), config.PlayerRadius) {
				return fmt.Errorf("unsafe revive %s", r.ID)
			}
		}
	}
	checkRoster := func(roster []Spawn) error {
		for i, s := range roster {
			if s.Trait != "" && !(s.Kind == W && s.Trait == protocol.BurningTrail || s.Kind == A && s.Trait == protocol.ThunderMark || s.Kind == C && s.Trait == protocol.Commander) {
				return fmt.Errorf("invalid trait %s", r.ID)
			}
			if s.Kind == protocol.SummonAltar || s.Kind == protocol.LichCrystal || s.Kind == protocol.LichPrison || s.Kind == protocol.LichAnchor || (s.Kind == protocol.Morgrave) != (r.Role == RoleMiniboss) || (s.Kind == protocol.Lich) != (r.Role == RoleFinal) {
				return fmt.Errorf("invalid boss plan %s", r.ID)
			}
			def, ok := config.Monsters[s.Kind]
			if !ok || !inside(b, s.Position, 4) || !local.CanOccupy(s.Position, def.Radius) {
				return fmt.Errorf("unsafe spawn %s", r.ID)
			}
			for _, q := range roster[:i] {
				if q.Position.Distance(s.Position) < def.Radius+config.Monsters[q.Kind].Radius {
					return fmt.Errorf("stacked spawn")
				}
			}
		}
		return nil
	}
	if err := checkRoster(r.Spawns); err != nil {
		return err
	}
	if r.partyPlan != nil {
		if err := checkRoster(r.partyPlan); err != nil {
			return err
		}
	}
	for _, w := range r.Waves {
		for _, kind := range w.Kinds {
			switch kind {
			case protocol.Morgrave, protocol.Lich, protocol.LichCrystal, protocol.LichPrison, protocol.LichAnchor, protocol.SummonAltar:
				return fmt.Errorf("invalid boss in wave %s", r.ID)
			}
		}
		for _, p := range w.Points {
			if !inside(b, p, 4) {
				return fmt.Errorf("wave near entrance")
			}
		}
	}
	for _, e := range d.Neighbors(r.ID) {
		g, _ := opening(b, d.Corridors[e.Corridor])
		if g.Width < 4 || e.Exit != "" && d.Doors[e.Exit].Blocked() {
			return fmt.Errorf("blocked entrance %s", r.ID)
		}
		for _, offset := range []float32{-1.2, 0, 1.2} {
			p := g.Position.Add(g.Inward.Mul(1.5)).Add(g.Inward.Perp().Mul(offset))
			if !local.CanOccupy(p, config.PlayerRadius) {
				return fmt.Errorf("unsafe gather %s", r.ID)
			}
		}
	}
	return nil
}
func inside(b Rect, p protocol.Vec2, m float32) bool {
	return min(p.X-b.Min.X, p.Y-b.Min.Y, b.Max.X-p.X, b.Max.Y-p.Y) >= m
}
