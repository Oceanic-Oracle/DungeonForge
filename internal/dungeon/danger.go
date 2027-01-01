package dungeon

import (
	"fmt"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

type DangerBand string

const (
	Low    DangerBand = "low"
	Medium DangerBand = "medium"
	High   DangerBand = "high"
)

type GroupDanger struct {
	Base, Pair, Support, Elite, Trait int
}

func (g GroupDanger) Total() int { return g.Base + g.Pair + g.Support + g.Elite + g.Trait }

type Danger struct {
	Score  int
	Band   DangerBand
	Horde  bool
	Groups []GroupDanger
}

func ceilPoints(n, divisor int) int { return (n + divisor - 1) / divisor }

func groupDanger(spawns []Spawn) (GroupDanger, error) {
	var g GroupDanger
	var warriors int
	var archer, cleric, board bool
	for _, s := range spawns {
		base, ok := config.DangerBase(s.Kind)
		if !ok {
			return GroupDanger{}, fmt.Errorf("unknown enemy kind %q", s.Kind)
		}
		g.Base += base
		if s.Elite {
			g.Elite += ceilPoints(base, config.DangerEliteDivisor)
		}
		if s.Trait != "" {
			g.Trait += config.DangerTrait
		}
		if s.Kind == protocol.Shieldbearer {
			board = true
		}
		switch s.Kind {
		case protocol.SkeletonWarrior, protocol.Shieldbearer:
			warriors++
		case protocol.SkeletonArcher:
			archer = true
		case protocol.SkeletonCleric:
			cleric = true
		}
	}
	if warriors > 0 && archer {
		g.Pair = config.DangerPair
		// Shooting past a physical board is substantially stronger than an
		// ordinary frontliner. Pay for that protection instead of adding bodies.
		if board {
			g.Pair += config.DangerBoardCover
		}
		if warriors == 2 && len(spawns) == 3 {
			g.Pair++
		}
	}
	if cleric && len(spawns) > 1 {
		g.Support = config.DangerSupport
	}
	return g, nil
}

// InitialDanger is the authored, party-independent score for legacy map and
// reward rules (solo ordinary roster, full wave schedule). Use PartyDanger
// for the actual encounter. Groups follow the original wave order.
func (r *Room) InitialDanger() (Danger, error) {
	return r.planDanger(0)
}

// PartyDanger reports the actual fixed roster, not the horde's full private
// plan or the score of an unscaled solo room.
func (r *Room) PartyDanger(size int) (Danger, error) {
	return r.planDanger(max(1, min(size, protocol.MaxParty)))
}

func (r *Room) planDanger(size int) (Danger, error) {
	if !r.Combat() {
		return Danger{}, nil
	}
	d := Danger{Horde: len(r.Waves) > 0}
	if d.Horde && len(r.Spawns) > 0 {
		return Danger{}, fmt.Errorf("mixed wave and spawn plans")
	}
	peak, sum := 0, 0
	for i := 0; i < max(1, len(r.Waves)); i++ {
		spawns := r.PartySpawns(size)
		if d.Horde {
			kinds := r.Waves[i].Kinds
			if size > 0 {
				kinds = r.Waves[i].ForParty(size)
			}
			spawns = make([]Spawn, len(kinds))
			for j, k := range kinds {
				spawns[j].Kind = k
			}
		}
		g, err := groupDanger(spawns)
		if err != nil {
			return Danger{}, err
		}
		d.Groups = append(d.Groups, g)
		peak = max(peak, g.Total())
		sum += g.Total()
	}
	d.Score = peak + ceilPoints(sum-peak, config.DangerWaveDivisor)
	switch {
	case d.Score >= config.DangerHigh:
		d.Band = High
	case d.Score >= config.DangerMedium:
		d.Band = Medium
	case d.Score > 0:
		d.Band = Low
	}
	return d, nil
}
