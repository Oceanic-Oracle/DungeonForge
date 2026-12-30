package dungeon

import (
	"fmt"
	"slices"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Kinds is the full private roster. Smaller parties use a prefix, fixed on entry.
type Wave struct {
	Kinds           []p.EnemyKind
	Count           [p.MaxParty]int
	Points          []p.Vec2
	Interval, Pause uint64
}

func (w Wave) ForParty(size int) []p.EnemyKind {
	return w.Kinds[:w.Count[size-1]]
}

func planHorde(d *Dungeon, seed int64, attempt int) {
	stage := config.HordeFirst + stream(seed, attempt, 0, "horde-room").IntN(config.HordeLast-config.HordeFirst+1)
	planWaves(d.Rooms[2*stage-1], seed, attempt, "horde-points")
}

func planWaves(r *Room, seed int64, attempt int, purpose string) {
	r.Spawns = nil
	rng := stream(seed, attempt, 0, purpose+"/roster")
	n := config.HordeMinWaves + rng.IntN(config.HordeMaxWaves-config.HordeMinWaves+1)
	r.Waves = make([]Wave, n)
	cost := make([]int, n)
	// Spread costly actors first. Break ties in seeded order. Even a full
	// overlap has only one source of fear or sweeping crowd control.
	add := func(kind p.EnemyKind) {
		i := rng.IntN(n)
		start := i
		for offset := 1; offset < n; offset++ {
			j := (start + offset) % n
			if cost[j] < cost[i] {
				i = j
			}
		}
		points, _ := config.DangerBase(kind)
		cost[i] += points
		r.Waves[i].Kinds = append(r.Waves[i].Kinds, kind)
	}
	for size := 1; size <= p.MaxParty; size++ {
		switch size {
		case 1:
			add(p.Ghoul)
			add([]p.EnemyKind{p.Spirit, p.Spearman}[rng.IntN(2)])
			for range 2 + rng.IntN(2) {
				add(p.ExplodingSkull)
			}
		case 2:
			add(p.Ghoul)
			add(p.ExplodingSkull)
			add(p.ExplodingSkull)
		case 3:
			add(p.Ghoul)
			add(p.Ghoul)
		}
		left := config.HordeBudget(size)
		for _, v := range cost {
			left -= v
		}
		for range left {
			add(p.BoneRat)
		}
		for i := range r.Waves {
			r.Waves[i].Count[size-1] = len(r.Waves[i].Kinds)
		}
	}
	for i := range r.Waves {
		w := &r.Waves[i]
		timing := stream(seed, attempt, i, purpose+"/time")
		w.Interval = uint64(config.HordeMinInterval + timing.IntN(config.HordeMaxInterval-config.HordeMinInterval+1))
		w.Pause = uint64(config.HordeMinPause + timing.IntN(config.HordeMaxPause-config.HordeMinPause+1))
		for y := -4; y <= 4; y += 2 {
			for x := -5; x <= 5; x += 2 {
				w.Points = append(w.Points, r.Bounds.Center().Add(p.Vec2{X: float32(x), Y: float32(y)}))
			}
		}
		stream(seed, attempt, i, purpose).Shuffle(len(w.Points), func(a, b int) { w.Points[a], w.Points[b] = w.Points[b], w.Points[a] })
	}
}

func (d *Dungeon) validateWaves(r *Room) error {
	minWaves, maxWaves := config.HordeMinWaves, config.HordeMaxWaves
	minInterval, maxInterval := uint64(config.HordeMinInterval), uint64(config.HordeMaxInterval)
	minPause, maxPause := uint64(config.HordeMinPause), uint64(config.HordeMaxPause)
	// Classic hordes allow full overlap. Campaign reinforcements wait until
	// at most one survivor per party member remains. Each body can occupy
	// two grid points, including a warrior between adjacent positions.
	reserve := 3 * p.MaxParty
	for _, w := range r.Waves {
		reserve += len(w.Kinds)
	}
	// The historical base layout still uses the short, classic plan.
	// CheckMaze requires the longer schedule on every finished maze.
	campaign := d.maze && len(r.Waves) > config.HordeMaxWaves
	radius := config.HordeRadius()
	if campaign {
		radius = config.MazeWaveRadius()
		minWaves, maxWaves = config.MazeMinWaves, config.MazeMaxWaves
		minInterval, maxInterval = config.MazeMinInterval, config.MazeMaxInterval
		minPause, maxPause = config.MazeMinPause, config.MazeMaxPause
		reserve = config.MazeWaveLimit(p.MaxParty) + 4*p.MaxParty
	}
	if len(r.Waves) < minWaves || len(r.Waves) > maxWaves || r.Role != RoleCombat || len(r.Spawns) != 0 || len(r.partyPlan) != 0 {
		return fmt.Errorf("invalid waves %s", r.ID)
	}
	var costs [p.MaxParty]int
	control := 0
	// Successive waves reshuffle the same grid. Validate each unique
	// position against scenery once, and spacing separately for each wave.
	checked := make(map[p.Vec2]bool)
	for i, w := range r.Waves {
		if w.Interval < minInterval || w.Interval > maxInterval || w.Pause < minPause || w.Pause > maxPause ||
			w.Count[0] < 1 || !slices.IsSorted(w.Count[:]) || w.Count[p.MaxParty-1] != len(w.Kinds) || len(w.Points) < reserve {
			return fmt.Errorf("invalid wave %s/%d", r.ID, i)
		}
		if campaign {
			for j, count := range w.Count {
				if count != config.MazeWaveLimit(j+1) {
					return fmt.Errorf("invalid party roster %s/%d", r.ID, i)
				}
			}
			if !slices.ContainsFunc(mazePacks, func(pack []p.EnemyKind) bool { return slices.Equal(pack, w.Kinds) }) {
				return fmt.Errorf("invalid maze wave %s/%d", r.ID, i)
			}
		} else {
			for j, k := range w.Kinds {
				switch k {
				case p.Spirit, p.Spearman:
					control++
				case p.BoneRat, p.ExplodingSkull, p.Ghoul:
				default:
					return fmt.Errorf("invalid horde kind %q", k)
				}
				value, _ := config.DangerBase(k)
				for size, n := range w.Count {
					if j < n {
						costs[size] += value
					}
				}
			}
		}
		for j, pos := range w.Points {
			b := r.Bounds
			if !b.Contains(pos) || pos.Y < b.Min.Y+4 || pos.Y > b.Max.Y-2 || pos.X < b.Min.X+radius || pos.X > b.Max.X-radius || !checked[pos] && !d.CanOccupy(pos, radius) {
				return fmt.Errorf("unsafe wave point %s", r.ID)
			}
			checked[pos] = true
			for _, q := range w.Points[:j] {
				if pos.Distance(q) < 2 {
					return fmt.Errorf("crowded wave points %s", r.ID)
				}
			}
		}
	}
	for i, cost := range costs {
		if cost > config.HordeBudget(i+1) || control > 1 {
			return fmt.Errorf("excessive horde %s", r.ID)
		}
	}
	return nil
}
