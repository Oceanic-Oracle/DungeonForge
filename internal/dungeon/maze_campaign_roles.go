package dungeon

import (
	"cmp"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"slices"
)

func roleThreat(kinds []p.EnemyKind) int {
	var spawns [10]Spawn
	if len(kinds) > len(spawns) {
		return math.MaxInt
	}
	for i, k := range kinds {
		spawns[i].Kind = k
	}
	z, err := groupDanger(spawns[:len(kinds)])
	if err != nil {
		return math.MaxInt
	}
	return z.Total()
}
func roleHP(k p.EnemyKind) int {
	v := int(config.Monsters[k].MaxHP)
	switch k {
	case p.BoneGolem:
		return v + 2*int(config.Monsters[W].MaxHP)
	case p.Shieldbearer:
		return v + 20
	}
	return v
}
func roleRadius(k p.EnemyKind) float32 { return config.Monsters[k].Radius }

type roleRoster struct {
	kinds []p.EnemyKind
	ends  [3]int
	score int
}

// Enumerate small *authored complements*, not arbitrary monster bags. No
// additional archers, healers, hard control or casters. Minimize HP/actor
// displacement vs the original footprint (golem pays for both children).
func selectRoleRoster(r *Room, kind p.EnemyKind) (roleRoster, bool) {
	var target, oldHP, oldN [3]int
	for i := range target {
		z, e := r.PartyDanger(i + 1)
		if e != nil {
			return roleRoster{}, false
		}
		target[i] = z.Score
		a := r.PartySpawns(i + 1)
		oldN[i] = len(a)
		for _, v := range a {
			if v.Elite || v.Trait != "" {
				return roleRoster{}, false
			}
			oldHP[i] += roleHP(v.Kind)
		}
	}
	var prefix []p.EnemyKind
	switch kind {
	case p.BoneGolem:
		if target[0] != 20 {
			return roleRoster{}, false
		}
		prefix = []p.EnemyKind{kind}
	case p.Shieldbearer:
		if target[0] < 16 || target[0] > 19 {
			return roleRoster{}, false
		}
		prefix = []p.EnemyKind{kind, A}
	case p.PossessedKnight:
		if target[0] < 7 || target[0] > 10 {
			return roleRoster{}, false
		}
		prefix = []p.EnemyKind{kind}
	case p.Gargoyle, p.CaveSpider:
		if target[0] < 5 || target[0] > 10 {
			return roleRoster{}, false
		}
		prefix = []p.EnemyKind{kind}
	default:
		return roleRoster{}, false
	}
	best := roleRoster{score: math.MaxInt}
	var ends [3]int
	// Prefer one clean duel when exact ties allow it. Rat/skull/ghoul/warrior
	// are the only escorts; their limited multiplicity keeps rows readable.
	var choices = []p.EnemyKind{p.Ghoul, W, skull, rat}
	var build func([]p.EnemyKind, int, int, int)
	build = func(row []p.EnemyKind, party, from, penalty int) {
		if penalty >= best.score {
			return
		}
		danger := roleThreat(row)
		if danger > target[party] {
			return
		}
		capN := min(10, oldN[party]+1)
		if party == 0 {
			capN = min(capN, len(slots))
		}
		if kind == p.BoneGolem {
			capN = [3]int{1, 3, 5}[party]
		}
		if kind == p.Shieldbearer && party == 0 {
			capN = min(capN, 3) // the protected shooter gets at most one light escort
		}
		if kind == p.PossessedKnight && party == 0 {
			capN = min(capN, 2)
		}
		if len(row) > capN {
			return
		}
		if danger == target[party] {
			hp := 0
			for _, k := range row {
				hp += roleHP(k)
			}
			pp := penalty + absRolePoints(hp-oldHP[party]) + 8*absRolePoints(len(row)-oldN[party])
			ends[party] = len(row)
			if party == 2 {
				if pp < best.score {
					best = roleRoster{slices.Clone(row), ends, pp}
				}
				return
			}
			build(row, party+1, 0, pp)
			return
		}
		if len(row) == capN {
			return
		}
		for j := from; j < len(choices); j++ {
			k := choices[j]
			count := 0
			for _, n := range row {
				if k == n {
					count++
				}
			}
			maxCount := 2
			if k == rat {
				maxCount = 4
			}
			if k == skull {
				maxCount = 1
			}
			if (kind == p.PossessedKnight || kind == p.Shieldbearer) && party == 0 && k != rat && k != skull {
				continue
			}
			if kind == p.BoneGolem && party == 0 {
				continue
			}
			if count >= maxCount {
				continue
			}
			build(append(row, k), party, j, penalty)
		}
	}
	build(prefix, 0, 0, 0)
	return best, best.score != math.MaxInt
}
func statueColonnadeRegion(r *Room) bool { return r.Region == Catacombs || r.Region == Chapel }
func placeRoleRoster(d *Dungeon, r *Room, rr roleRoster) ([]Spawn, bool) {
	kind := rr.kinds[0]
	b := r.Bounds
	if min(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y) < 16 {
		return nil, false
	}
	if kind == p.BoneGolem && min(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y) < 20 {
		return nil, false
	}
	var seats []p.Vec2
	if kind == p.Gargoyle {
		seats = d.CampaignGargoyleSeats(r)
		if len(seats) == 0 {
			return nil, false
		}
	}
	cent := b.Center()
	var points []p.Vec2
	for _, s := range r.PartySpawns(3) {
		points = append(points, s.Position)
	}
	for y := -6; y <= 6; y += 2 {
		for x := -6; x <= 6; x += 2 {
			q := cent.Add(p.Vec2{X: float32(x), Y: float32(y)})
			if !slices.Contains(points, q) {
				points = append(points, q)
			}
		}
	}
	hull := d.RoomDoors(r)
	if len(hull) == 0 {
		return nil, false
	}
	gate := hull[0]
	if kind == p.Gargoyle {
		// Prefer the last canonical carving, but only spawn at the same
		// existing stone seat that the client can derive from public geometry.
		preferred := slices.Clone(seats)
		slices.Reverse(preferred)
		points = append(preferred, points...)
	}
	if kind == p.BoneGolem {
		slices.SortStableFunc(points, func(a, b p.Vec2) int { return cmp.Compare(a.Distance(cent), b.Distance(cent)) })
	}
	var placed []Spawn
	for i, k := range rr.kinds {
		rad := roleRadius(k)
		ok := false
		for _, q := range points {
			if !inside(b, q, 4) || !d.CanOccupy(q, rad+.10) {
				continue
			}
			if i == 0 && (kind == p.BoneGolem || kind == p.PossessedKnight || kind == p.Shieldbearer) && !d.CanOccupy(q, rad+1.5) {
				continue
			}
			if k == p.Gargoyle && !slices.Contains(seats, q) {
				continue
			}
			if slices.ContainsFunc(hull, func(g *Door) bool { return g.Position.Distance(q) < 4.2 }) {
				continue
			}
			if slices.ContainsFunc(placed, func(s Spawn) bool { return s.Position.Distance(q) < rad+roleRadius(s.Kind)+.75 }) {
				continue
			}
			if i == 1 && k == A && kind == p.Shieldbearer {
				dir := placed[0].Position.Sub(gate.Position).Normalize()
				line := q.Sub(placed[0].Position)
				if line.Dot(dir) < 1.55 || line.Length() > 6 || float32(math.Abs(float64(line.Dot(dir.Perp())))) > 2.7 || !d.LineClear(q, placed[0].Position) {
					continue
				}
			}
			placed = append(placed, Spawn{Kind: k, Position: q})
			ok = true
			break
		}
		if !ok {
			return nil, false
		}
	}
	return placed, true
}

// One row per major role at most. Use only a few of the interchangeable
// encounters (one independent shuffle per role); leave scripted rooms alone.
func (l *Layout) placeCampaignRoles(seed int64, attempt int) {
	d := (*Dungeon)(l)
	curse := d.MazeCurse(seed)
	used := map[p.RoomID]bool{}
	for _, k := range []p.EnemyKind{p.BoneGolem, p.Shieldbearer, p.Gargoyle, p.PossessedKnight, p.CaveSpider} {
		var pool []*Room
		for _, r := range l.Rooms[6:] {
			if used[r.ID] || r.Role != RoleCombat || len(r.Waves) != 0 || r.Mimic || r == curse || slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Elite || s.Trait != "" || s.Kind == p.Necromancer }) {
				continue
			}
			pool = append(pool, r)
		}
		rng := stream(seed, attempt, 19, "maze/new-role/"+string(k))
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		if k == p.PossessedKnight {
			slices.SortStableFunc(pool, func(a, b *Room) int {
				x, _ := a.PartyDanger(1)
				y, _ := b.PartyDanger(1)
				return cmp.Compare(absRolePoints(x.Score-7), absRolePoints(y.Score-7))
			})
		}
		for _, r := range pool {
			row, ok := selectRoleRoster(r, k)
			if !ok {
				continue
			}
			placed, ok := placeRoleRoster(d, r, row)
			if !ok {
				continue
			}
			r.Spawns = slices.Clone(placed[:row.ends[0]])
			r.partyPlan = placed
			r.duoCount = row.ends[1]

			used[r.ID] = true
			break
		}
	}
}
func absRolePoints(v int) int { return max(v, -v) }

// A web harrier can take one 5-point mobile role; a knight (7) can
// replace a 5-point role only together with a 3→1 escort in the SAME
// 3/2/2 party tier. Never replace the ranged identity or supporting cleric.
// Full batch rows do not contain another controller, even for trio.
func mobileWaveVariant(before []p.EnemyKind, who p.EnemyKind) ([]p.EnemyKind, int) {
	if len(before) != 7 || slices.Contains(before, C) || slices.Contains(before, p.Spirit) {
		return nil, 99
	}
	for i, old := range before {
		if old != spear && old != p.Ghoul {
			continue
		}
		rep := slices.Clone(before)
		rep[i] = who
		if slices.Contains(rep, spear) {
			continue
		}
		if who == p.PossessedKnight {
			lo, hi := 0, 3
			if i >= 5 {
				lo, hi = 5, 7
			} else if i >= 3 {
				lo, hi = 3, 5
			}
			n := slices.Index(rep[lo:hi], skull)
			if n < 0 {
				continue
			}
			rep[lo+n] = rat
		}
		for _, n := range []int{3, 5, 7} {
			if roleThreat(rep[:n]) != roleThreat(before[:n]) {
				return nil, 99
			}
		}
		return rep, i
	}
	return nil, 99
}

// Random order within a cohort; prefer examples seen in solo. Every horde
// receives at most one special wave. Most waves remain original variations.
func (l *Layout) placeCampaignRoleWaves(seed int64, attempt int) {
	var arenas []*Room
	for _, r := range l.Rooms {
		if len(r.Waves) > 0 {
			arenas = append(arenas, r)
		}
	}
	used := map[*Room]bool{}

	for j, k := range []p.EnemyKind{p.PossessedKnight, p.CaveSpider, p.CaveSpider} {
		rng := stream(seed, attempt, 19, fmt.Sprintf("maze/new-wave/%d/%s", j, k))
		rng.Shuffle(len(arenas), func(i, j int) { arenas[i], arenas[j] = arenas[j], arenas[i] })
		best := 99
		var room *Room
		wi := 0
		var row []p.EnemyKind
		for _, r := range arenas {
			if used[r] || min(r.Bounds.Max.X-r.Bounds.Min.X, r.Bounds.Max.Y-r.Bounds.Min.Y) < 18 {
				continue
			}
			for _, i := range rng.Perm(len(r.Waves) - 2) {
				i += 2
				newrow, slot := mobileWaveVariant(r.Waves[i].Kinds, k)
				if slot < best {
					best, wi, row, room = slot, i, newrow, r
				}
			}
			if best == 0 {
				break
			}
		}
		if room != nil {
			room.Waves[wi].Kinds = row
			used[room] = true

		}
	}
}

// Standard and training modes never consult this role catalogue.
func campaignRole(k p.EnemyKind) bool {
	switch k {
	case p.Shieldbearer, p.CaveSpider, p.PossessedKnight, p.Gargoyle, p.BoneGolem:
		return true
	}
	return false
}
func validRoleGroup(r *Room, size int) bool {
	sp := r.PartySpawns(size)
	role := p.EnemyKind("")
	var archer bool
	for _, s := range sp {
		if s.Kind == p.SkeletonArcher {
			archer = true
		}
		if campaignRole(s.Kind) {
			if s.Elite || s.Trait != "" || role != "" {
				return false
			}
			role = s.Kind
		}
	}
	if role == "" {
		return true
	}
	if r.Role != RoleCombat || r.Mimic || len(r.Waves) != 0 || len(sp) == 0 || sp[0].Kind != role {
		return false
	}
	for _, s := range sp[1:] {
		switch s.Kind {
		case rat, skull, W, p.Ghoul:
		case A:
			if role != p.Shieldbearer {
				return false
			}
		default:
			return false
		}
		if s.Elite || s.Trait != "" {
			return false
		}
	}
	switch role {
	case p.BoneGolem:
		return len(sp)+2 <= config.MazeWaveLimit(size) && min(r.Bounds.Max.X-r.Bounds.Min.X, r.Bounds.Max.Y-r.Bounds.Min.Y) >= 20
	case p.Shieldbearer:
		if !archer || size == 1 && len(sp) > 3 {
			return false
		}
		if size == 1 {
			for _, s := range sp[1:] {
				if s.Kind != A && s.Kind != rat && s.Kind != skull {
					return false
				}
			}
		}
		return true
	case p.Gargoyle:
		return statueColonnadeRegion(r)
	}
	return true
}
