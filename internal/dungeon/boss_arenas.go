package dungeon

import (
	p "dungeonforge/internal/protocol"
	"slices"
)

// The thematic names describe architecture, not the undiscovered boss's
// exact identity. The public role remains an ordinary hidden combat room;
// only physically discovered architecture and visited Boss state reveal it.
const (
	LichArenaName   = "Крипта душ"
	KnightArenaName = "Зал павших"
)

// On the authoritative side use the actual single-encounter plan. On an
// installed public map, use only its architectural name (or established
// testing-room names). No actor is created from this visual classification.
func BossArenaTheme(r *Room) p.EnemyKind {
	if r == nil {
		return ""
	}
	if len(r.Spawns) == 1 {
		switch r.Spawns[0].Kind {
		case p.Lich, p.Morgrave:
			return r.Spawns[0].Kind
		}
	}
	switch r.Name {
	case LichArenaName, "Лич":
		return p.Lich
	case KnightArenaName, "Моргрейв":
		return p.Morgrave
	}
	return ""
}

// The v12 map preserves every room center, neighbor, altar choice and
// deterministic topology. Only the final room expands to a standardized
// 24m arena; the knight's existing 24m room stays the same. Re-link the
// exact same edge list so physical doors/corridors meet the new walls.
func (l *Layout) styleBossArenas() {
	d := (*Dungeon)(l)
	if l.maze {
		changed := false
		for _, r := range l.Rooms {
			switch BossArenaTheme(r) {
			case p.Lich:
				r.Name = LichArenaName
				center := r.Bounds.Center()
				half := p.Vec2{X: 12, Y: 12}
				if r.Bounds.Max.Sub(r.Bounds.Min) != (p.Vec2{X: 24, Y: 24}) {
					r.Bounds = Rect{Min: center.Sub(half), Max: center.Add(half)}
					changed = true
				}
			case p.Morgrave:
				r.Name = KnightArenaName
			}
		}
		if changed {
			edges := slices.Clone(l.Transitions)
			l.Transitions = nil
			l.Corridors = nil
			clear(l.Doors)
			for _, r := range l.Rooms {
				r.DoorIDs = nil
			}
			for _, e := range edges {
				l.link(d.Room(e.From), d.Room(e.To))
			}
		}
	}
	for _, r := range l.Rooms {
		kind := BossArenaTheme(r)
		if kind == "" {
			continue
		}
		// No solid props in the center, sweep lanes, safe cross or
		// approach apron. All architecture lives against the perimeter;
		// its collision footprint is ordinary authoritative Prop data.
		l.Props = slices.DeleteFunc(l.Props, func(q Prop) bool { return r.Bounds.Contains(q.Position) })
		c := r.Bounds.Center()
		half := r.Bounds.Max.Sub(c)
		for _, x := range [...]float32{-1, 1} {
			for _, y := range [...]float32{-1, 1} {
				pos := c.Add(p.Vec2{X: x * (half.X - 1.6), Y: y * (half.Y - 1.6)})
				prop := SoulObelisk
				if kind == p.Morgrave {
					prop = KnightMemorial
				}
				// The ceremonial front faces the empty fighting floor.
				yaw := float32(0)
				if y > 0 {
					yaw = 3.1415927
				}
				l.Props = append(l.Props, Prop{Kind: prop, Position: pos, Radius: .53, Yaw: yaw})
			}
		}
		// Light the four lateral approaches while leaving every doorway's
		// central 4m passage free, even the two-ended knight arena.
		for _, x := range [...]float32{-1, 1} {
			for _, y := range [...]float32{-1, 1} {
				pos := c.Add(p.Vec2{X: x * (half.X - .75), Y: y * (half.Y * .45)})
				l.Props = append(l.Props, Prop{Kind: Brazier, Position: pos, Radius: .35})
			}
		}
	}
}

// DoorTheme only decorates the gate on the actual boss chamber side. Map
// fog still determines visibility. The other end remains an ordinary
// approach door, not a second fake boss trigger.
func (d *Dungeon) DoorTheme(id string) p.EnemyKind {
	for _, r := range d.Rooms {
		kind := BossArenaTheme(r)
		if kind != "" && slices.Contains(r.DoorIDs, id) {
			return kind
		}
	}
	return ""
}
