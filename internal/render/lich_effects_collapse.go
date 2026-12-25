package render

import (
	"dungeonforge/internal/protocol"
)

// A final-stage tear is made of stepped fragments of the existing stone,
// not a flat purple marker. Cache-free deterministic tiles use the same
// opaque, lit, stone-textured VBO as Morgrave's floor geometry; the outer
// vertices stay inside the corresponding authoritative collapse footprint.
type lichCollapseTile struct {
	center protocol.Vec2
	points [5]protocol.Vec2
	lift   [5]float32
	shade  uint32
}
type lichCollapsePlan struct {
	tiles [25]lichCollapseTile
	count int
}

func lichCollapseLayout(z protocol.LichZone) (plan lichCollapsePlan) {
	radius := max(float32(.30), z.Radius)
	spacing := radius * .40
	seed := faultSeed(uint32(z.Impact) ^ uint32(z.Start*971) ^ 0xbe8341a3)
	for row := -2; row <= 2; row++ {
		for col := -2; col <= 2; col++ {
			offset := protocol.Vec2{X: (float32(col) + .23*float32(row%2) + (seed.next()-.5)*.24) * spacing, Y: (float32(row) + (seed.next()-.5)*.24) * spacing}
			if offset.Length() > radius*.83 {
				continue
			}
			tile := lichCollapseTile{center: z.Position.Add(offset), shade: uint32(seed.next() * 4)}
			angle := (seed.next() - .5) * .32
			sn, cs := kingSin(angle), kingCos(angle)
			high := .14 + .28*seed.next()
			low := .012 + .027*seed.next()
			size := .85 + .22*seed.next()
			for j, q := range [...]protocol.Vec2{{X: -.48, Y: -.42}, {X: .42, Y: -.50}, {X: .53, Y: .12}, {X: .17, Y: .48}, {X: -.49, Y: .35}} {
				q.X += (seed.next() - .5) * .13
				q.Y += (seed.next() - .5) * .14
				v := protocol.Vec2{X: q.X*cs - q.Y*sn, Y: q.X*sn + q.Y*cs}.Mul(spacing * size)
				pt := tile.center.Add(v)
				delta := pt.Sub(z.Position)
				if d := delta.Length(); d > radius*.96 {
					pt = z.Position.Add(delta.Mul(radius * .96 / d))
				}
				tile.points[j] = pt
				tile.lift[j] = low + high*(.17+.83*(.5+.5*kingSin(float32(j)*1.2566+float32(row*3+col)*1.71)))
			}
			plan.tiles[plan.count] = tile
			plan.count++
		}
	}
	return
}

func lichStoneFloor(mode Mode) float32 {
	if mode == ModeVoxel {
		return -.016
	}
	return .021
}

func (t lichCollapseTile) write(mesh *kingFractureFX, g *lichSpellMesh, mode Mode) {
	floor := lichStoneFloor(mode)
	base := uint32(0x514759)
	if mode == ModeVoxel {
		base = 0x554251
	}
	base += t.shade * 0x030304
	// Jagged shadow bed beneath this displaced fragment. The slightly
	// protruding bevel hides the old flagstone seams and reads as an
	// actual break, rather than a transparent colored pentagon.
	var top, bottom, bed [5]point3
	for i, q := range t.points {
		top[i] = g.point(worldPosition(q, floor+t.lift[i]))
		bottom[i] = g.point(worldPosition(q, floor-.018))
		bed[i] = g.point(worldPosition(q, floor+.003))
	}
	center := g.point(worldPosition(t.center, floor+(t.lift[0]+t.lift[2]+t.lift[4])/3))
	dark := g.point(worldPosition(t.center, floor+.003))
	for i := range top {
		j := (i + 1) % 5
		mesh.tri(dark, bed[i], bed[j], 0x211c29)
		mesh.tri(center, top[i], top[j], base+uint32((i+int(t.shade))%3)*0x040403)
		mesh.quad(top[i], bottom[i], bottom[j], top[j], 0x2a2530+uint32(i%3)*0x040405)
	}
}

// Batch all active broken floor patches, independently of the translucent
// glyphs, soul magic and projectiles. This only reuses existing resources
// and writes no persistent level state or collision data.
func (r *Renderer) drawLichCollapseStone(g *lichSpellMesh, s protocol.Snapshot, now float64) {
	mesh := &r.fracture
	mesh.count = 0
	for _, zone := range s.Lich.Zones {
		if zone.Kind != protocol.LichCollapse {
			continue
		}
		stage, ok := lichZoneClock(zone, now)
		if !ok || !stage.active {
			continue
		}
		mesh.storage()
		plan := lichCollapseLayout(zone)
		for _, tile := range plan.tiles[:plan.count] {
			if mesh.count+60 > fractureVerts {
				mesh.drawMesh(r)
				mesh.count = 0
			}
			tile.write(mesh, g, r.mode)
		}
	}
	if mesh.count > 0 {
		mesh.drawMesh(r)
	}
}

// Narrow branching seams always follow the same tile geometry: pre-impact
// the stone glows along its fracture; after activation it really lifts.
// A handful of cracks run across individual slabs rather than drawing a
// star or a circular edge across the whole threatened area.
func (g *lichSpellMesh) collapseSeams(z protocol.LichZone, t lichZoneTime, plan lichCollapsePlan, kick float32) {
	hue := uint32(0xcb82f6)
	alpha := .41 + .48*swingEase(t.progress)
	if t.active {
		alpha = .65 + .33*kick
	}
	for i, tile := range plan.tiles[:plan.count] {
		a, mid, b := tile.points[(i+1)%5], tile.center, tile.points[(i+3)%5]
		mid = mid.Add(lichAxis(float32(i) * 2.39996).Mul(z.Radius * .043))
		if t.active {
			var path [3]point3
			path[0] = worldPosition(a, .035+tile.lift[(i+1)%5])
			path[2] = worldPosition(b, .035+tile.lift[(i+3)%5])
			path[1] = worldPosition(mid, .043+(path[0].Y+path[2].Y)*.47)
			g.stroke(path[:], .065+.025*kick, alpha, hue, false)
		} else {
			g.floorStroke(a, mid, .073, .035, alpha, hue)
			g.floorStroke(mid, b, .055, .035, alpha*.82, hue)
		}
		// Another fragment at the lip (never a complete outline).
		j := (i + 2) % 5
		p0 := tile.points[j]
		p1 := tile.points[(j+1)%5]
		if t.active {
			g.floorStroke(p0, p1, .056, .034, .72, lichFXInk)
		} else {
			g.floorStroke(p0, p1, .045, .034, alpha*.75, hue)
		}
		if i%3 == 0 {
			at := worldPosition(mid, .13+.14*kingSin(t.time*3+float32(i)))
			if at.Y < .08 {
				at.Y = .08
			}
			g.glow(at, .31, .29, .39*alpha, lichFXAmethyst)
		}
	}
}
