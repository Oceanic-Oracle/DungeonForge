package dungeon

import (
	p "dungeonforge/internal/protocol"
	"slices"
)

// Keep the authored fork, elite packs, waves and reward budgets. Use a
// separate stream so adding a formation cannot reshuffle the whole layout.
func (l *Layout) placeNecromancers(seed int64, attempt int) {
	const n = p.Necromancer
	groups := map[int][][]p.EnemyKind{
		16: {{n, W, p.Ghoul}},
		19: {{n, W, W, W}},
		20: {{n, W, C, skull}},
		21: {{n, W, W, C}, {n, W, A, skull}},
		26: {{n, W, W, C, spear}},
	}
	rng := stream(seed, attempt, 16, "maze/occult")
	depths := l.encounterDepths()
	var heavy, medium []*Room
	for _, r := range l.Rooms[6:] {
		if r.Role != RoleCombat || len(r.Waves) != 0 || depths[r.ID] < 3 || slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Elite || s.Trait != "" }) {
			continue
		}
		z, err := r.InitialDanger()
		if err != nil {
			continue
		}
		if z.Band == High && len(groups[z.Score]) > 0 {
			heavy = append(heavy, r)
		}
		if z.Band == Medium && len((*Dungeon)(l).Neighbors(r.ID)) > 1 {
			medium = append(medium, r)
		}
	}
	rng.Shuffle(len(heavy), func(i, j int) { heavy[i], heavy[j] = heavy[j], heavy[i] })
	for _, r := range heavy[:min(2, len(heavy))] {
		z, _ := r.InitialDanger()
		pool := groups[z.Score]
		kinds := pool[rng.IntN(len(pool))]
		r.Spawns = nil
		for i, k := range kinds {
			r.Spawns = append(r.Spawns, Spawn{Kind: k, Position: r.Bounds.Center().Add(slots[i])})
		}
	}
	if len(medium) > 0 {
		medium[rng.IntN(len(medium))].Mimic = true
	}
}
