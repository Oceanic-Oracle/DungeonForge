package dungeon

import p "dungeonforge/internal/protocol"

// Real architecture, not actors. Each effigy has the same stone plinth as the live one.
// The low relief that remains after the creature leaves is walkable.
const (
	GargoyleEffigy PropKind = Column + 1
	GargoyleDais   PropKind = Column + 2
)

func styleGargoyleCourt(l *Layout, r *Room) {
	c := r.Bounds.Center()
	for _, v := range []p.Vec2{{X: -4.7, Y: -4.2}, {X: 4.7, Y: -4.2}, {X: 4.7, Y: 4.2}, {X: -4.7, Y: 4.2}} {
		k := GargoyleEffigy
		if v.X > 0 && v.Y < 0 {
			k = GargoyleDais
			r.Spawns[0].Position = c.Add(v)
		}
		l.Props = append(l.Props, Prop{Kind: k, Position: c.Add(v), Radius: .82})
	}
}
