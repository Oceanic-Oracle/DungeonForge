package dungeon

import (
	"slices"

	"dungeonforge/internal/protocol"
)

// PartySpawns is a private, pre-authored roster selected exactly once on entry.
// The solo map remains the original rollout, including its enemy positions.
func (r *Room) PartySpawns(size int) []Spawn {
	if size <= 1 || r.partyPlan == nil {
		return r.Spawns
	}
	n := len(r.partyPlan)
	if size == 2 {
		n = r.duoCount
	}
	return r.partyPlan[:n:n]
}

// Distances are frozen in the seed's graph, not the party's exploration
// history or level. Even a shortcut to a distant room takes on its authored
// difficulty; healing, dying and walking in circles cannot affect this ramp.
func (l *Layout) encounterDepths() map[protocol.RoomID]int {
	return l.walkDistances("m02")
}

func (l *Layout) walkDistances(firstSpring protocol.RoomID) map[protocol.RoomID]int {
	d := (*Dungeon)(l)
	depths := map[protocol.RoomID]int{firstSpring: 0}
	queue := []protocol.RoomID{firstSpring}
	for i := 0; i < len(queue); i++ {
		for _, e := range d.Neighbors(queue[i]) {
			if _, seen := depths[e.To]; seen {
				continue
			}
			depths[e.To] = depths[queue[i]] + 1
			queue = append(queue, e.To)
		}
	}
	return depths
}

func partyTarget(base, depth, size int) int {
	if size <= 1 {
		return base
	}
	percent := 155
	if size >= 3 {
		percent = 190
	}
	switch {
	case depth <= 4:
		if size == 2 {
			percent = 130
		} else {
			percent = 160
		}
	case depth <= 7:
		if size == 2 {
			percent = 145
		} else {
			percent = 180
		}
	}
	return (percent*base + 50) / 100
}

// A separate stream per room, never the player class or another room's state.
// Reserve wide wings away from the doorways and opposite the original line;
// the existing maze validator also checks every added actor's footprint.
func (l *Layout) placePartyEncounters(seed int64, attempt int) {
	depths := l.encounterDepths()
	for _, r := range l.Rooms[6:] { // both paths to the first fountain are authored
		if r.Role != RoleCombat || len(r.Waves) != 0 || len(r.Spawns) == 0 || campaignRole(r.Spawns[0].Kind) {
			continue
		}
		rng := stream(seed, attempt, 14, "maze/party/"+string(r.ID))
		g, _ := groupDanger(r.Spawns)
		base := g.Total()
		plan := make([]Spawn, len(r.Spawns), len(r.Spawns)+12)
		copy(plan, r.Spawns)
		// Rats alone are a warm-up, not a reason to double the number of rats.
		if len(plan) >= 3 && partyTarget(base, depths[r.ID], 2)-base >= 2 && !slices.ContainsFunc(plan, func(s Spawn) bool { return s.Kind != rat }) {
			plan[rng.IntN(len(plan))].Kind = skull
		} else if !slices.ContainsFunc(plan, func(s Spawn) bool { return s.Kind != skull }) {
			// A second front is useful; doubling suicidal bombers alone only
			// produces stacked explosions. A ghoul costs two more than a skull.
			plan[rng.IntN(len(plan))].Kind = protocol.Ghoul
		}
		// Pick a distinct flank on each side before drawing the remaining
		// inside positions. All offsets are >=4m from the smallest room's edge.
		x := float32(6)
		if rng.IntN(2) == 0 {
			x = -x
		}
		candidates := []protocol.Vec2{{X: x, Y: -4}, {X: -x, Y: -3}, {Y: -6}, {X: x, Y: 1}, {X: -x, Y: 2},
			{X: x, Y: 5}, {X: -x, Y: 5}, {X: 3, Y: -5}, {X: -3, Y: -5}, {Y: -2}, {X: 3, Y: -2}, {X: -3, Y: -2}}
		choices := []protocol.EnemyKind{protocol.Ghoul, spear, protocol.Spirit, W}
		rng.Shuffle(len(choices), func(i, j int) { choices[i], choices[j] = choices[j], choices[i] })
		for size := 2; size <= protocol.MaxParty; size++ {
			target := partyTarget(base, depths[r.ID], size)
			// A full ten-person formation takes precedence over spending
			// the last few points. Do not pack the doorway with filler.
			for len(candidates) > 0 && len(plan) < 10 {
				group, _ := groupDanger(plan)
				if group.Total() >= target {
					break
				}
				pos := r.Bounds.Center().Add(candidates[0])
				candidates = candidates[1:]
				if slices.ContainsFunc(plan, func(s Spawn) bool { return pos.Distance(s.Position) < 2 }) {
					continue
				}
				kind := reinforcementKind(plan, choices, target, target-group.Total())
				plan = append(plan, Spawn{Kind: kind, Position: pos})
			}
			if size == 2 {
				r.duoCount = len(plan)
			}
		}
		r.partyPlan = plan
	}
}

// Choose a compact first/frontier pack, then prefer different movement roles
// among choices that require the same minimum number of reinforcement actors.
// No extra archers or healers, no additional spear if one is already present.
func reinforcementKind(plan []Spawn, choices []protocol.EnemyKind, target, remaining int) protocol.EnemyKind {
	bestKind, bestSize, bestCount := rat, len(plan)+remaining+1, len(plan)+1
	// Estimate remaining actors with the base costs 1,3,4,5. Two points
	// always require two rats. Role and density limits take priority.
	minActors := func(points int) int {
		if points == 2 {
			return 2
		}
		return (points + 4) / 5
	}
	for _, kinds := range [][]protocol.EnemyKind{choices, {skull, rat}} {
		for _, k := range kinds {
			count := 0
			for _, s := range plan {
				if s.Kind == k {
					count++
				}
			}
			if (k == spear || k == protocol.Spirit) && slices.ContainsFunc(plan, func(s Spawn) bool { return s.Kind == spear || s.Kind == protocol.Spirit }) {
				continue
			}
			if k == protocol.Ghoul && count >= 2 {
				continue
			}
			next, _ := groupDanger(append(plan, Spawn{Kind: k}))
			left := target - next.Total()
			if left < 0 || left >= remaining {
				continue
			}
			// Spend exact multiples of four without consuming the last
			// five-point role needed by the next party size.
			if remaining >= 8 && remaining%4 == 0 && k == W && left == remaining-4 {
				return W
			}
			num := 1 + minActors(left)
			if num < bestSize || num == bestSize && count < bestCount {
				bestKind, bestSize, bestCount = k, num, count
			}
		}
	}
	return bestKind
}
