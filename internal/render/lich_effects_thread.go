package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// A real thread is a taut physical cutting cable, visually unlike the
// curved turquoise protection, green healing and lavender drain tethers.
// A dark slack-looking strand is visible during preparation; it becomes
// vivid red-magenta only during the true damage window, traces the actual
// straight anchor→caster chord as the caster glides, and vanishes on
// destroyed anchor / cancellation. No additional particles or markers.
func (g *lichSpellMesh) soulThread(s p.Snapshot, boss p.EnemyState, core point3, now float64) {
	if s.Lich == nil || s.Lich.Thread == nil {
		return
	}
	k := s.Lich.Thread
	if now < float64(k.Start) || now >= float64(k.End) {
		return
	}
	var anchor p.EnemyState
	valid := false
	active := false
	for _, e := range s.Enemies {
		if e.ID != k.Anchor || e.Kind != p.LichAnchor || e.RoomID != boss.RoomID {
			continue
		}
		if e.Position.Distance(k.Position) > .25 {
			return
		}
		if thread, live := lichAnchorLive(s, e, now); thread != nil {
			anchor, valid, active = e, true, live
		}
		break
	}
	if !valid {
		return
	}
	delta := boss.Position.Sub(anchor.Position)
	distance := delta.Length()
	if distance < .12 {
		return
	}
	dir := delta.Normalize()
	// The simulation cancels an obstructed live chord. This exact
	// geometry safeguard also handles fractional interpolation through
	// a corner or a packet at the cancellation seam, rather than
	// showing a dangerous-looking thread through an actual stone wall.
	if g.dungeon != nil && g.room != "" {
		if g.dungeon.GroundReach(g.room, anchor.Position, dir, distance)+.025 < distance {
			return
		}
	}
	side := dir.Perp()
	a := worldPosition(anchor.Position, lichAnchorGemHeight)
	b := worldPosition(boss.Position, max(.35, core.Y))
	width := float32(config.LichThreadHalfWidth)
	alpha := float32(.97)
	outer, inner, edge := uint32(0xbc2875), uint32(0xf55cae), uint32(0xffdfed)
	if !active {
		progress := lichFraction(now, k.Start, k.Active)
		alpha = .28 + .22*swingEase(progress)
		width *= .28 + .18*swingEase(progress)
		outer, inner, edge = 0x613658, 0x965174, 0xb789a3
	}
	time := float32(now / p.TickRate)
	// The narrow bright spine is dead straight in XZ; only its luminous
	// intensity flows down the cable. The feathered lateral fringe is
	// exactly the server half-width, never a misleading wider lane.
	const segments = 10
	var prev [5]wakeVertex
	for i := 0; i <= segments; i++ {
		u := float32(i) / segments
		center := lichMix3(a, b, u)
		pulse := float32(1)
		if active {
			pulse = .86 + .14*kingSin(time*13-u*22)
		}
		at := func(w float32) point3 { return v3(center.X+side.X*w, center.Y, center.Z+side.Y*w) }
		row := [5]wakeVertex{lichV(at(-width), outer, 0), lichV(at(-width*.33), inner, alpha*.67*pulse), lichV(center, edge, alpha*pulse), lichV(at(width*.33), inner, alpha*.67*pulse), lichV(at(width), outer, 0)}
		if i > 0 {
			for j := 0; j < 4; j++ {
				g.quad(prev[j], prev[j+1], row[j+1], row[j])
			}
		}
		prev = row
	}
	// A second, very thin vertical edge keeps the thread visible from
	// the near horizon. Both strips refer to the same contact segment.
	vertical := [3][3]wakeVertex{}
	for i := 0; i < 3; i++ {
		q := lichMix3(a, b, float32(i)*.5)
		h := width * .40
		vertical[i] = [3]wakeVertex{lichV(v3(q.X, q.Y-h, q.Z), outer, 0), lichV(q, edge, alpha*.84), lichV(v3(q.X, q.Y+h, q.Z), outer, 0)}
		if i > 0 {
			for j := 0; j < 2; j++ {
				g.quad(vertical[i-1][j], vertical[i-1][j+1], vertical[i][j+1], vertical[i][j])
			}
		}
	}
	// Exact anchored gem and actual mage chest finish the connection;
	// there is no remote staff offset along the damaging cable itself.
	path := [2]point3{b, core}
	g.stroke(path[:], width*.32, alpha*.72, inner, false)
	if active {
		g.glow(a, .22, .29, .45, inner)
		g.glow(core, .21, .29, .34, inner)
	}
}
