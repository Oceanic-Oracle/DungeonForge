package view

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

// Chart contains only discoveries from one snapshot. No room IDs, roles or
// references back to the full layout cross the drawing boundary.
type Chart struct {
	Chests  []protocol.Vec2
	Columns []protocol.Vec2
	Altars  []protocol.Vec2
	Bosses  []ChartBoss
	Rooms   []ChartRoom
	Links   []dungeon.Rect
	Exits   []ChartExit
	Doors   []ChartDoor
	Springs []ChartSpring
	Hero    protocol.Vec2
	Allies  []protocol.Vec2
}
type ChartBoss struct {
	Position protocol.Vec2
	Kind     protocol.EnemyKind
}
type ChartRoom struct {
	Portal   int
	Bounds   dungeon.Rect
	Fighting bool
	Region   dungeon.Region
}
type ChartExit struct {
	From, Tip protocol.Vec2
	Width     float32
}
type ChartDoor struct {
	A, B   protocol.Vec2
	Closed bool
}
type ChartSpring struct {
	Position protocol.Vec2
	Used     bool
}

func Discover(d *dungeon.Dungeon, s protocol.Snapshot, local protocol.EntityID) Chart {
	var c Chart
	var used map[string]bool
	claimed := map[protocol.RoomID]bool{}
	for _, p := range s.Players {
		if p.ID == local {
			c.Hero = p.Position
			used = p.Used
			if p.Relics != nil {
				for _, drop := range p.Relics.History {
					claimed[drop.Room] = true
				}
			}
		} else {
			c.Allies = append(c.Allies, p.Position)
		}
	}
	closed := make(map[string]bool, len(s.Doors))
	for _, g := range s.Doors {
		closed[g.ID] = g.Closed
	}
	seen := make(map[protocol.RoomID]bool)
	for _, r := range s.Rooms {
		if room := d.Room(r.ID); r.Visited && room != nil {
			seen[r.ID] = true
			if room.Role == dungeon.RoleAltar {
				c.Altars = append(c.Altars, room.Bounds.Center())
			}
			// Don't infer boss identity from stable room IDs or unseen layout data.
			if r.Boss == protocol.Morgrave || r.Boss == protocol.Lich {
				c.Bosses = append(c.Bosses, ChartBoss{room.Bounds.Center(), r.Boss})
			}
			c.Rooms = append(c.Rooms, ChartRoom{room.Portal, room.Bounds, r.State == dungeon.RoomActive, room.Region})
		}
	}
	for _, r := range s.Rooms {
		if !seen[r.ID] {
			continue
		}
		for _, e := range d.Neighbors(r.ID) {
			g := d.Opening(e)
			if locked, ok := closed[e.Exit]; ok && e.Exit != "" {
				t := g.Inward.Perp().Mul(g.Width / 2)
				c.Doors = append(c.Doors, ChartDoor{g.Position.Sub(t), g.Position.Add(t), locked})
			}
			if !seen[e.To] {
				// Fixed length even when the party stands at the distant threshold.
				c.Exits = append(c.Exits, ChartExit{g.Position, g.Position.Sub(g.Inward.Mul(3)), g.Width})
			} else if e.From < e.To {
				c.Links = append(c.Links, d.Corridors[e.Corridor])
			}
		}
	}
	for _, prop := range d.Props {
		if prop.Kind == dungeon.Column && seen[d.FindRoom(prop.Position)] {
			c.Columns = append(c.Columns, prop.Position)
		}
	}
	for _, f := range d.Fountains {
		if seen[d.FindRoom(f.Position)] {
			c.Springs = append(c.Springs, ChartSpring{f.Position, used[f.ID]})
		}
	}
	for _, ch := range s.Chests {
		if seen[ch.Room] && !claimed[ch.Room] && d.FindRoom(ch.Position) == ch.Room {
			c.Chests = append(c.Chests, ch.Position)
		}
	}
	return c
}
