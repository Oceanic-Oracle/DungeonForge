package dungeon

import (
	"slices"

	p "dungeonforge/internal/protocol"
)

// A field slot is worth five points. Rotate its occupant independently of
// the number of players. A priest always has a companion, and only the
// existing two-spearman patrol may bring two sources of hard control.
const fieldSlot p.EnemyKind = "field_slot"

var fieldGroups = map[int][][]p.EnemyKind{
	4:  {{W}, {rat, skull}},
	5:  {{A}, {W, rat}, {spear}},
	6:  {{fieldSlot, rat}, {A, rat}, {W, rat, rat}},
	7:  {{fieldSlot, rat, rat}, {C, rat}, {W, skull}},
	8:  {{fieldSlot, skull}, {W, W}, {C, rat, rat}, {A, skull}},
	9:  {{W, fieldSlot}, {C, skull}, {A, skull, rat}},
	10: {{W, C}, {W, fieldSlot, rat}, {A, fieldSlot}, {fieldSlot, p.Ghoul}},
	16: {{W, W, fieldSlot, skull}, {W, C, fieldSlot, rat}, {A, fieldSlot, p.Ghoul, rat}, {C, fieldSlot, p.Ghoul}, {A, C, fieldSlot}},
	19: {{W, W, C, fieldSlot}, {W, W, fieldSlot, p.Ghoul, rat}, {A, fieldSlot, p.Ghoul, skull, rat}},
	20: {{W, W, W, fieldSlot, skull}, {W, W, C, fieldSlot, rat}, {A, C, fieldSlot, skull, rat}},
	21: {{W, A, fieldSlot, p.Ghoul}, {W, C, fieldSlot, p.Ghoul, rat}},
	26: {{W, W, A, C, fieldSlot}},
}

func (l *Layout) varyEncounters(seed int64, attempt int) {
	depths := l.encounterDepths()
	roles := []p.EnemyKind{p.Spirit, p.Ghoul, spear}
	rotation := stream(seed, attempt, 15, "maze/field-roles")
	next := len(roles)
	for _, r := range l.Rooms[6:] {
		if r.Role != RoleCombat || len(r.Spawns) == 0 || slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Trait != "" }) {
			continue
		}
		g, _ := groupDanger(r.Spawns)
		cost := g.Total() - g.Elite
		early := depths[r.ID] <= 2 && cost >= 16
		if early {
			// Keep the chest, but soften back-to-back high rolls after m02.
			cost = 16
		}
		pool := fieldGroups[cost]
		rng := stream(seed, attempt, 15, "maze/formation/"+string(r.ID))
		pairedSpears := len(r.Spawns) == 2 && r.Spawns[0].Kind == spear && r.Spawns[1].Kind == spear
		if len(pool) == 0 || pairedSpears || !early && rng.IntN(5) == 0 {
			continue
		}
		elite := r.Spawns[0].Elite
		if elite {
			pool = slices.DeleteFunc(slices.Clone(pool), func(k []p.EnemyKind) bool { return k[0] != W })
			if len(pool) == 0 {
				continue
			}
		}
		kinds := pool[rng.IntN(len(pool))]
		r.Spawns = make([]Spawn, len(kinds))
		for i, k := range kinds {
			if k == fieldSlot {
				if next == len(roles) {
					rotation.Shuffle(len(roles), func(i, j int) { roles[i], roles[j] = roles[j], roles[i] })
					next = 0
				}
				k = roles[next]
				next++
			}
			r.Spawns[i] = Spawn{Kind: k, Position: r.Bounds.Center().Add(slots[i]), Elite: elite && i == 0}
		}
	}
}
