package dungeon

import (
	"cmp"
	"slices"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Replace a share of the existing high-danger encounters after shaping the
// halls. This preserves the map, the opening fork and the relic economy.
func (l *Layout) placeMazeHordes(seed int64, attempt int) {
	d := (*Dungeon)(l)
	reserved := d.MazeCurse(seed)
	depths := l.encounterDepths()
	var arenas, halls, leaves []*Room
	for _, r := range l.Rooms[6:] {
		if len(r.Waves) > 0 {
			arenas = append(arenas, r)
			continue
		}
		if r.Role != RoleCombat || r == reserved || r.Mimic || slices.ContainsFunc(r.Spawns, func(s Spawn) bool {
			return s.Trait != "" || s.Kind == p.Necromancer
		}) {
			continue
		}
		z, err := r.InitialDanger()
		if err != nil || z.Band != High {
			continue
		}
		if len(d.Neighbors(r.ID)) > 1 {
			halls = append(halls, r)
		} else {
			leaves = append(leaves, r)
		}
	}
	rng := stream(seed, attempt, 18, "maze/hordes")
	rng.Shuffle(len(halls), func(i, j int) { halls[i], halls[j] = halls[j], halls[i] })
	candidates := append(halls, leaves...)
	arenas = append(arenas, candidates[:min(len(candidates), config.MazeHordes-len(arenas))]...)
	slices.SortStableFunc(arenas, func(a, b *Room) int { return cmp.Compare(depths[a.ID], depths[b.ID]) })
	for i, r := range arenas {
		n := config.MazeMinWaves + i*(config.MazeMaxWaves-config.MazeMinWaves+1)/len(arenas)
		d.planMazeHorde(r, seed, attempt, n)
	}
}

// These v18 rows remain the seed-dependent budget recipes. Keep their order:
// the original selection, warm-up swap, and timing/point RNG draws depend on
// it. Each row is a solo pack plus one pair per additional player.
var mazePacks = [][]p.EnemyKind{
	{p.Ghoul, rat, rat, W, rat, p.Ghoul, skull},
	{spear, rat, rat, p.Ghoul, rat, W, A},
	{W, skull, rat, p.Ghoul, rat, p.Spirit, W},
	{p.Spirit, p.Ghoul, rat, W, rat, p.Ghoul, W},
	{A, rat, rat, W, skull, p.Ghoul, spear},
	{p.Ghoul, skull, rat, spear, rat, W, A},
	{spear, skull, rat, W, rat, p.Ghoul, W},
	{p.Spirit, rat, rat, W, rat, A, p.Ghoul},
	{W, p.Ghoul, rat, p.Ghoul, rat, A, W},
	{p.Ghoul, rat, rat, W, A, spear, rat},
	{W, rat, rat, A, rat, p.Spirit, W},
}

func (d *Dungeon) planMazeHorde(r *Room, seed int64, attempt, n int) {
	rng := stream(seed, attempt, 18, "maze/waves/"+string(r.ID))
	var points []p.Vec2
	for y := -4; y <= 4; y += 2 {
		for x := -4; x <= 4; x += 2 {
			pos := r.Bounds.Center().Add(p.Vec2{X: float32(x), Y: float32(y)})
			if d.CanOccupy(pos, config.MazeWaveRadius()) {
				points = append(points, pos)
			}
		}
	}
	r.Spawns, r.partyPlan, r.duoCount = nil, nil, 0
	r.Waves = make([]Wave, n)
	// Keep the most dangerous pairs out of the first two waves. Later
	// packs are drawn without replacement, so a formation cannot repeat.
	order := rng.Perm(len(mazePacks))
	for i := 0; i < 2; i++ {
		for j := i; j < len(order); j++ {
			if mazePacks[order[j]][1] == rat && mazePacks[order[j]][2] == rat {
				order[i], order[j] = order[j], order[i]
				break
			}
		}
	}
	packs := composeMazeWaves(order[:n])
	for i := range r.Waves {
		w := &r.Waves[i]
		w.Kinds = slices.Clone(packs[i])
		for j := range w.Count {
			w.Count[j] = config.MazeWaveLimit(j + 1)
		}
		w.Points = slices.Clone(points)
		rng.Shuffle(len(w.Points), func(i, j int) { w.Points[i], w.Points[j] = w.Points[j], w.Points[i] })
		w.Interval = uint64(config.MazeMinInterval + rng.IntN(config.MazeMaxInterval-config.MazeMinInterval+1))
		w.Pause = uint64(config.MazeMinPause + rng.IntN(config.MazeMaxPause-config.MazeMinPause+1))
	}
}
