package dungeon

import (
	"dungeonforge/internal/protocol"
	"math"
)

type PropKind uint8

const (
	Brazier PropKind = iota
	Cage
	Sarcophagus
	Throne
	Basin
	SoulObelisk
	KnightMemorial
	Column
)

// Props are shared by both renderers and the authoritative movement simulation.
// A zero half-extent denotes a round footprint.
type Prop struct {
	Kind     PropKind
	Position protocol.Vec2
	Radius   float32
	Half     protocol.Vec2
	Yaw      float32
}

func (p Prop) Overlaps(center protocol.Vec2, radius float32) bool {
	if p.Kind == GargoyleDais {
		return false
	}
	d := center.Sub(p.Position)
	if p.Radius > 0 {
		r := p.Radius + radius
		return d.Dot(d) < r*r
	}
	if p.Yaw != 0 {
		sn, cs := math.Sincos(float64(p.Yaw))
		d = protocol.Vec2{X: d.X*float32(cs) - d.Y*float32(sn), Y: d.Y*float32(cs) + d.X*float32(sn)}
	}
	dx := max(0, float32(math.Abs(float64(d.X)))-p.Half.X)
	dy := max(0, float32(math.Abs(float64(d.Y)))-p.Half.Y)
	return dx*dx+dy*dy <= radius*radius
}

func (d *Dungeon) placeProps() {
	round := func(kind PropKind, x, y, r float32) {
		d.Props = append(d.Props, Prop{Kind: kind, Position: protocol.Vec2{X: x, Y: y}, Radius: r})
	}
	tomb := func(x, y, yaw float32) {
		d.Props = append(d.Props, Prop{Kind: Sarcophagus, Position: protocol.Vec2{X: x, Y: y}, Half: protocol.Vec2{X: .74, Y: 1.28}, Yaw: yaw})
	}
	for _, room := range d.Rooms {
		b := room.Bounds
		if room.Role == RoleFinal {
			d.Props = append(d.Props, Prop{Kind: Throne, Position: protocol.Vec2{Y: b.Max.Y - 1.05}, Half: protocol.Vec2{X: 1.95, Y: 1.09}})
		}
		for _, side := range []float32{-1, 1} {
			if room.Role == RoleFinal {
				round(Brazier, side*2.45, b.Max.Y-2.37, .35)
			}
			for _, end := range []float32{-1, 1} {
				depth := end * (b.Max.Y - b.Min.Y)
				round(Brazier, side*(b.Max.X-.81), b.Center().Y+depth*.255, .35)
				if room.ID == "hall" || room.ID == "gallery" || room.Role == RoleFinal {
					round(Cage, side*(b.Max.X-1.2), b.Center().Y+depth*.413, .42)
				}
			}
			if room.ID == "crypt" {
				for j := 0; j < 3; j++ {
					tomb(side*(3.45+float32(j)*2.2), b.Max.Y-1.44, 0)
				}
			}
			if room.Role == RoleStart || room.ID == "crypt" || room.Role == RoleFinal {
				tomb(side*(b.Max.X-1.27), b.Center().Y, .09*side)
			}
		}
	}
	for _, f := range d.Fountains {
		round(Basin, f.Position.X, f.Position.Y, 1.28)
	}
}
