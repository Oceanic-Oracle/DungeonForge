package dungeon

import "dungeonforge/internal/protocol"

// Patrol alternatives are indexed by their exact danger cost. An authored room
// keeps its original budget instead of gaining an extra spearman on top.
const spear = protocol.Spearman

var spearPatrols = [...][][]protocol.EnemyKind{
	5:  {{spear}},
	6:  {{spear, rat}},
	7:  {{spear, rat, rat}},
	8:  {{spear, skull}, {spear, rat, rat, rat}},
	9:  {{spear, skull, rat}},
	10: {{spear, spear}, {spear, protocol.Ghoul}, {spear, skull, rat, rat}},
}

// The v13 roster draw is independent per room. It must not change the v12
// difficulty roll, rooms, bosses, altars, waves, or another room's roster.
func (l *Layout) placeSpearPatrols(seed int64, attempt int) {
	// Leave the authored bypass to the first fountain untouched.
	for _, r := range l.Rooms[6:] {
		if r.Role != RoleCombat || len(r.Waves) != 0 || len(r.Spawns) == 0 {
			continue
		}
		g, err := groupDanger(r.Spawns)
		if err != nil || g.Total() >= len(spearPatrols) {
			continue
		}
		pool := spearPatrols[g.Total()]
		if len(pool) == 0 {
			continue
		}
		rng := stream(seed, attempt, 13, "maze/spear-patrol/"+string(r.ID))
		if r.Spawns[0].Kind != spear && rng.IntN(5) != 0 {
			continue
		}
		kinds := pool[rng.IntN(len(pool))]
		r.Spawns = make([]Spawn, len(kinds))
		for i, k := range kinds {
			r.Spawns[i] = Spawn{Kind: k, Position: r.Bounds.Center().Add(slots[i])}
		}
	}
}
