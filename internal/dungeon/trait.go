package dungeon

import "dungeonforge/internal/protocol"

// OverrideTrait changes only the private encounter. Fallback stays Standard.
func (g *Generation) OverrideTrait(mode string) {
	if mode == "" || mode == "auto" || g.Fallback {
		return
	}
	setTrait((*Dungeon)(&g.Layout), protocol.Trait(mode))
	if g.Layout.maze {
		// Reprice and copy the overridden traits into the party-specific plan.
		g.Layout.placePartyEncounters(g.Seed, g.Attempt)
	}
}

func setTrait(d *Dungeon, trait protocol.Trait) {
	kind := map[protocol.Trait]protocol.EnemyKind{
		protocol.BurningTrail: W, protocol.ThunderMark: A, protocol.Commander: C,
	}[trait]
	fight := 0
	for _, room := range d.Rooms {
		if !room.Combat() {
			continue
		}
		fight++
		if fight != 6 {
			continue
		}
		assigned := false
		for i := range room.Spawns {
			s := &room.Spawns[i]
			s.Trait = ""
			if !assigned && s.Kind == kind {
				s.Trait = trait
				assigned = true
			}
		}
		return
	}
}
