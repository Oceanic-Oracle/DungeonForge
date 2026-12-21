package dungeon

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	"slices"
)

// Points are ordered by preference, including private reserves.
type Wave struct {
	Kinds  []protocol.EnemyKind
	Points []protocol.Vec2
}

func waveKinds(n config.WaveSize) []protocol.EnemyKind {
	var kinds []protocol.EnemyKind
	for range n.Rats {
		kinds = append(kinds, protocol.BoneRat)
	}
	for range n.Skulls {
		kinds = append(kinds, protocol.ExplodingSkull)
	}
	return kinds
}

func planHorde(d *Dungeon, seed int64, attempt int) {
	stage := config.HordeFirst + stream(seed, attempt, 0, "horde-room").IntN(config.HordeLast-config.HordeFirst+1)
	r := d.Rooms[2*stage-1]
	planWaves(r, seed, attempt, "horde-points", config.HordeWaves)
}
func planWaves(r *Room, seed int64, attempt int, purpose string, plan []config.WaveSize) {
	r.Spawns = nil
	for i, n := range plan {
		wave := Wave{Kinds: waveKinds(n)}
		for y := -3; y <= 3; y += 2 {
			for x := -4; x <= 4; x += 2 {
				wave.Points = append(wave.Points, r.Bounds.Center().Add(protocol.Vec2{X: float32(x), Y: float32(y)}))
			}
		}
		stream(seed, attempt, i, purpose).Shuffle(len(wave.Points), func(a, b int) { wave.Points[a], wave.Points[b] = wave.Points[b], wave.Points[a] })
		r.Waves = append(r.Waves, wave)
	}
}

// Each hero can block at most one candidate, even for the largest creature.
func (d *Dungeon) validateWaves(r *Room) error {
	plan := config.HordeWaves
	if d.maze || d.training {
		plan = config.MazeWaves
	}
	if len(r.Waves) != len(plan) || r.Role != RoleCombat || len(r.Spawns) != 0 {
		return fmt.Errorf("invalid waves %s", r.ID)
	}
	for i, w := range r.Waves {
		if len(w.Kinds) == 0 || !slices.Equal(w.Kinds, waveKinds(plan[i])) || len(w.Points) < len(w.Kinds)+2*protocol.MaxParty {
			return fmt.Errorf("invalid wave %s/%d", r.ID, i)
		}
		radius := config.HordeRadius()
		for j, p := range w.Points {
			b := r.Bounds
			if !b.Contains(p) || p.Y < b.Min.Y+4 || p.Y > b.Max.Y-2 || p.X < b.Min.X+radius || p.X > b.Max.X-radius || !d.CanOccupy(p, radius) {
				return fmt.Errorf("unsafe wave point %s", r.ID)
			}
			for _, q := range w.Points[:j] {
				if p.Distance(q) <= 2*(radius+config.PlayerRadius) {
					return fmt.Errorf("crowded wave points %s", r.ID)
				}
			}
		}
	}
	return nil
}
