package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// A very small architectural effect, not an encounter cue. Only render
// it at an already visible, real Lich-themed gateway. The actor and HUD
// are still exclusively driven by the authoritative encounter snapshot.
type lichThresholdMist struct {
	gate                             dungeon.Door
	corridor                         dungeon.Rect
	length, halfWidth, pull, opacity float32
}

func lichThresholdMists(d *dungeon.Dungeon, explored *exploration, s p.Snapshot, viewer p.Vec2) []lichThresholdMist {
	if d == nil || explored == nil || s.Victory || s.Defeat {
		return nil
	}
	var introRoom p.RoomID
	var pull float32
	if k := s.Lich; k != nil {
		if k.IntroEnd <= k.IntroStart || lichNow(s) >= float64(k.IntroEnd) {
			return nil
		}
		u := lichFraction(lichNow(s), k.IntroStart, k.IntroEnd)
		pull = easeKing((u - .10) / .40)
		if pull >= 1 {
			return nil
		}
		for _, e := range s.Enemies {
			if e.ID == k.ID && e.Kind == p.Lich && !e.Dead {
				introRoom = e.RoomID
				break
			}
		}
		if introRoom == "" {
			return nil
		}
	}
	out := make([]lichThresholdMist, 0, 1)
	appendGate := func(e dungeon.Transition) {
		// Check visibility *before* consulting the public decorative
		// theme. No use of private spawn/route or undiscovered room art.
		if e.Exit == "" || !explored.gates[e.Exit] || e.Corridor < 0 || e.Corridor >= len(d.Corridors) || e.Corridor >= len(explored.passages) || !explored.passages[e.Corridor] {
			return
		}
		approach := d.Room(e.To)
		if approach == nil || !approach.Visited {
			return
		}
		gate := d.Doors[e.Exit]
		if gate == nil || gate.Position.Distance(viewer) > 38 || d.DoorTheme(gate.ID) != p.Lich {
			return
		}
		var state p.RoomState
		for _, r := range s.Rooms {
			if r.ID == e.From {
				state = r
				break
			}
		}
		if state.ID == "" || (introRoom == "" && state.State != dungeon.RoomIdle) || (introRoom != "" && (introRoom != e.From || state.State != dungeon.RoomActive)) {
			return
		}
		// Match the gate which the normal world renderer actually draws
		// this frame. Open and closed leaves both allow floor-level mist.
		disclosed := false
		for _, ds := range s.Doors {
			if ds.ID == gate.ID {
				disclosed = true
				break
			}
		}
		if !disclosed {
			return
		}
		c := d.Corridors[e.Corridor]
		if gate.Inward.Length() < .99 || !c.Contains(gate.Position) || !c.Contains(gate.Position.Sub(gate.Inward.Mul(.25))) {
			return
		}
		// Limit the effect to 1–3m of real corridor floor (even for
		// a very short passage). No particles can touch solid walls.
		length := min(float32(2.85), 2*abs32(c.Center().Sub(gate.Position).Dot(gate.Inward)))
		halfWidth := min(gate.Width*.5, abs32(c.Max.Sub(c.Min).Dot(gate.Inward.Perp()))*.5) - .27
		if length < .45 || halfWidth < .14 {
			return
		}
		out = append(out, lichThresholdMist{*gate, c, length, halfWidth, pull, 1 - pull})
	}
	for _, e := range d.Transitions {
		appendGate(e)
		e.From, e.To, e.Exit, e.Entry = e.To, e.From, e.Entry, e.Exit
		appendGate(e)
	}
	return out
}

// Low streams emerge from the very base of the gate and disperse into
// the short apron. Once gathering begins the same currents retreat
// toward the threshold and dissolve, rather than teleporting away.
func lichThresholdCurrent(m lichThresholdMist, i int, time, u float32) arrivalSmoke {
	seed := arrivalRoomSeed(p.RoomID(m.gate.ID)) + uint32(i)*7919
	h := func(q uint32) float32 { return arrivalHash(seed + q*2777) }
	lateral := m.halfWidth * (float32(i-2)*.31 + .12*kingSin(time*1.35+h(1)*6.28+u*5.2))
	lateral += m.halfWidth * .15 * u * kingSin(time*.84+h(2)*6.28+u*8.6)
	// Use a soft-tapered current; all geometry stays within the actual
	// entry even when curled broadwise by this small amount.
	length := mixKing(m.length*.79, m.length*.16, m.pull)
	dist := .095 + u*length*(.78+.22*h(3))
	dist += .09 * u * kingSin(time*1.27+h(4)*6.28+u*7.5) * (1 - m.pull)
	pos := m.gate.Position.Sub(m.gate.Inward.Mul(dist)).Add(m.gate.Inward.Perp().Mul(lateral))
	height := .16 + .19*u + .10*h(5)*kingSin(time*1.2+u*6.6+h(6)*6.28)
	// Advection is outward while ambient, then reverses as the room
	// pulls the magic back. Continuous even across packet gaps.
	wave := .76 + .24*kingSin(u*12-time*2.1+6*m.pull+h(7)*6.28)
	alpha := m.opacity * (.30 + .13*h(8)) * wave * (1 - easeKing((u-.25)/.75))
	width := (.18 + .32*u + .08*h(9)) * (1 - .65*m.pull)
	return arrivalSmoke{worldPosition(pos, max(.08, height)), width, alpha}
}

func (g *lichSpellMesh) lichThresholdCloud(m lichThresholdMist, time float32) {
	// Clip the soft lobes to only the corridor-side slice of the real
	// opening. In particular do not render through undiscovered walls.
	a := m.gate.Position.Sub(m.gate.Inward.Mul(m.length))
	b := m.gate.Position
	side := m.gate.Inward.Perp().Mul(m.halfWidth)
	g.bounded = true
	g.bounds = dungeon.Rect{Min: p.Vec2{X: max(m.corridor.Min.X, min(a.X, b.X)-abs32(side.X)), Y: max(m.corridor.Min.Y, min(a.Y, b.Y)-abs32(side.Y))}, Max: p.Vec2{X: min(m.corridor.Max.X, max(a.X, b.X)+abs32(side.X)), Y: min(m.corridor.Max.Y, max(a.Y, b.Y)+abs32(side.Y))}}
	seed := arrivalRoomSeed(p.RoomID(m.gate.ID))
	for i := 0; i < 5; i++ {
		var path [12]arrivalSmoke
		for j := range path {
			path[j] = lichThresholdCurrent(m, i, time, float32(j)/float32(len(path)-1))
		}
		g.arrivalRibbon(path[:], seed+uint32(i)*113, time, arrivalTint(0x9b69cf, 0xc6a0ed, arrivalHash(seed+uint32(i)*239)))
	}
}

func (r *Renderer) drawLichThresholdMist(s p.Snapshot) {
	at := p.Vec2{X: r.cameraTarget.X, Y: r.cameraTarget.Z}
	for _, mist := range lichThresholdMists(r.dungeon, r.exploration, s, at) {
		g := newLichSpellMesh(&r.kingWake, r.camera, nil, "", mist.gate.Position, true)
		g.lichThresholdCloud(mist, float32(lichNow(s)/p.TickRate))
		g.flush()
	}
}
