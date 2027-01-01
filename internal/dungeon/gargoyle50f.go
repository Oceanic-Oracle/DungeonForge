package dungeon

import (
	p "dungeonforge/internal/protocol"
)

// CampaignGargoyleColumns uses exclusively public geometry. No private spawn list,
// wave state, hero, PRNG or room visit is consulted. It selects a symmetric
// architectural set even in a room that never contains a living gargoyle.
func (d *Dungeon) CampaignGargoyleColumns(r *Room) []Prop {
	if r == nil || r.Region != Catacombs && r.Region != Chapel || r.Role != RoleCombat {
		return nil
	}
	b := r.Bounds
	if min(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y) < 16 {
		return nil
	}
	cols := make([]Prop, 0, 4)
	for _, c := range d.Props {
		if c.Kind != Column || c.Radius != .72 || !b.Contains(c.Position) {
			continue
		}
		safe := true
		for _, door := range d.RoomDoors(r) {
			if door.Position.Distance(c.Position) < 4.2 {
				safe = false
				break
			}
		}
		if safe {
			cols = append(cols, c)
		}
	}
	if len(cols) < 2 {
		return nil
	}
	return cols[max(0, len(cols)-2):]
}
func (d *Dungeon) CampaignGargoyleColumn(c Prop) bool {
	if c.Kind != Column {
		return false
	}
	r := d.Room(d.FindRoom(c.Position))
	for _, a := range d.CampaignGargoyleColumns(r) {
		if a.Position == c.Position {
			return true
		}
	}
	return false
}

// Candidate seats are geometry-only. The ordinary floor relief is put on these
// spots even if the private encounter contains only conventional enemies.
func (d *Dungeon) CampaignGargoyleSeats(r *Room) []p.Vec2 {
	if r == nil {
		return nil
	}
	var points []p.Vec2
	b := r.Bounds
	for _, c := range d.CampaignGargoyleColumns(r) {
		toward := b.Center().Sub(c.Position).Normalize()
		for _, dist := range []float32{2.2, 2.8} {
			q := c.Position.Add(toward.Mul(dist))
			if min(q.X-b.Min.X, b.Max.X-q.X, q.Y-b.Min.Y, b.Max.Y-q.Y) < 4 || !d.CanOccupy(q, .72) {
				continue
			}
			safe := true
			for _, gate := range d.RoomDoors(r) {
				if gate.Position.Distance(q) < 4.2 {
					safe = false
					break
				}
			}
			if r.Portal != 0 && d.PortalPosition(r).Distance(q) < 3.0 {
				safe = false
			}
			if safe {
				points = append(points, q)
				break
			}
		}
	}
	return points
}
