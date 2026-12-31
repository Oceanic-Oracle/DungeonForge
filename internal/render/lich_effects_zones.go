package render

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// A server warning becomes an active area at Impact. Some final arena
// fractures have End=0 (persist until the encounter is cleaned up).
// Finite spell echoes must not survive cancellation or reconnect.
type lichZoneTime struct {
	age, progress, fade, time float32
	active                    bool
}

func lichZoneClock(z protocol.LichZone, now float64) (lichZoneTime, bool) {
	if now < float64(z.Start) || z.End != 0 && now >= float64(z.End) {
		return lichZoneTime{}, false
	}
	impact := max(z.Impact, z.Start)
	active := now >= float64(impact)
	progress := lichFraction(now, z.Start, impact)
	age := float32(now - float64(impact))
	fade := float32(1)
	if active && z.End != 0 {
		fade = swingEase(float32(float64(z.End)-now) / min(float32(10), max(float32(1), float32(z.End-impact))))
	}
	return lichZoneTime{age, progress, fade, float32(now / protocol.TickRate), active}, true
}

// A hazard begins dealing damage at Impact (and only persistent curse /
// collapse pulses again at Impact+n*period). Animate the actual pulse's
// own short burst, not an arbitrary periodically expanding effect.
func lichHazardPulseAge(z protocol.LichZone, t lichZoneTime) (float32, bool) {
	if !t.active || t.age < 0 {
		return 0, false
	}
	var period float32
	switch z.Kind {
	case protocol.LichCurse:
		if z.End == 0 || z.End-z.Impact > config.LichCastEcho {
			period = config.LichCursePulse
		}
	case protocol.LichCollapse:
		period = config.LichCollapsePulse
	default:
		return 0, false
	}
	age := t.age
	if period > 0 {
		age -= float32(math.Floor(float64(age/period))) * period
	}
	return age, age < 9
}

// Use a seeded constellation of broken sigils and rising curls that imply
// a real magical footprint, but never a perimeter circle or colored disc.
// A warning strengthens as its impact approaches, and then changes from
// a dormant inscription to turbulent violet spectral residue.
func (g *lichSpellMesh) curseZone(z protocol.LichZone, t lichZoneTime) {
	if z.Radius <= 0 {
		return
	}
	r := z.Radius
	// Sparse notches point to the true damage radius, even when the
	// middle of the inscription is hidden by a group of heroes.
	flank := z.Radius == config.LichCurseSideRadius
	power := (.56 + .44*swingEase(t.progress)) * t.fade
	for i := range 4 {
		a := float32(i)*math.Pi/2 + .20*(1-t.progress)
		tip := z.Position.Add(lichAxis(a).Mul(r))
		for _, sign := range [...]float32{-1, 1} {
			end := z.Position.Add(lichAxis(a + sign*min(.58, .76/r)).Mul(max(.62*r, r-.50)))
			g.floorStroke(tip, end, .095, .036, power, 0xfea0ff)
		}
		if flank {
			g.floorStroke(tip, z.Position.Add(lichAxis(a).Mul(.23)), .065, .035, .86*power, 0xc063ed)
		}
	}
	if flank {
		g.curseFlank(z, t, power)
		return
	}
	seed := float32(z.Impact%97) * .37
	hue, shade := uint32(0xe8a9ff), uint32(0x9d50dd)
	if z.End-z.Impact > 24 {
		hue, shade = 0xf0acfa, 0x963bca
	}
	strength := (.53 + .44*swingEase(t.progress)) * t.fade
	pulseAge, pulse := lichHazardPulseAge(z, t)
	kick := float32(0)
	if pulse {
		kick = 1 - swingEase(pulseAge/9)
	}
	if t.active {
		strength = (.68 + .31*kick) * t.fade
	}
	// Cracks and runes are irregular islands, not a tracing of the edge.
	for i := 0; i < 7; i++ {
		a := float32(i)*2.399963 + seed
		radius := r * (.32 + .42*(.5+.5*kingSin(float32(i)*1.47+seed)))
		p := z.Position.Add(lichAxis(a).Mul(radius))
		size := min(float32(.64), r*.22) * (.84 + .19*kingSin(float32(i)*2.19))
		g.glyph(p, size, a, strength, hue, i)
		// Dark and dense violet tongues rise from the same etched
		// flagstones. Their strongest vertical eruption is synced to
		// an actual damaging pulse and occupies the real curse area.
		height := .37 + .95*t.progress
		width := .18 + .19*t.progress
		if t.active {
			height = .46 + 1.50*kick + .13*kingSin(t.time*4+float32(i))
			width = .20 + .24*kick
		}
		g.flame(p, a, height, width, t.time+float32(i)*.13, strength, hue, shade)
	}
	center := z.Position
	for i := 0; i < 5; i++ {
		a := float32(i)*2.399963 + seed + .47
		len := r * (.61 + .28*kingSin(a*3+seed)*kingSin(a*3+seed))
		p0 := center.Add(lichAxis(a + .44*kingSin(float32(i)+seed)).Mul(.14 * r))
		p1 := center.Add(lichAxis(a + .19*kingSin(float32(i)*3+seed)).Mul(len * .47))
		p2 := center.Add(lichAxis(a + .13*kingSin(float32(i)*4+seed)).Mul(len))
		g.floorStroke(p0, p1, .075, .031, strength*.79, shade)
		g.floorStroke(p1, p2, .060, .031, strength*.84, hue)
	}
	if pulse {
		u := min(1, pulseAge/9)
		g.glow(worldPosition(center, .58+.44*u), min(1.05, r*.40), .63+.25*u, (1-u)*.69*t.fade, shade)
		g.flame(center, seed, 2.12*(1-u), .48*(1-u), t.time, (1-u)*t.fade, hue, shade)
		for i := 0; i < 6; i++ {
			a := float32(i)*2.399963 + seed
			at := lichOffset(center, a, r*(.27+.62*u), .57+1.10*kingSin(math.Pi*u))
			g.shard(at, v3(kingCos(a), .8, kingSin(a)), .12*(1-u), .42+.21*u, .86*(1-u)*t.fade, hue)
		}
	}
}

// The small seals have no residual fire. The suspended spike strikes
// once at Impact and breaks into splinters above the fading inscription.
func (g *lichSpellMesh) curseFlank(z protocol.LichZone, t lichZoneTime, power float32) {
	const tint = 0xfea0ff
	at := z.Position
	if !t.active {
		y := .52 + 1.46*(1-swingEase((t.progress-.64)/.36))
		q := worldPosition(at, y)
		g.shard(q, v3(0, -1, 0), .24, 1.06, power, tint)
		g.glow(q, .37, .82, .44*power, 0xd840ff)
		return
	}
	u := min(float32(1), t.age/10)
	g.glow(worldPosition(at, .32), .84, 1.40, power*(1-u), tint)
	for i := range 6 {
		a := float32(i) * math.Pi / 3
		q := lichOffset(at, a, z.Radius*(.15+.71*u), .21+1.24*kingSin(math.Pi*u))
		g.shard(q, v3(kingCos(a), 1-2*u, kingSin(a)), .14, .56, power*(1-u), tint)
	}
}

// Summoning and raising use ascending hand-written spectral glyphs and
// braided wisps at the authoritative emergence position. Wards and bone
// prison are physical models, not duplicates created by this pass.
func (g *lichSpellMesh) ritualZone(z protocol.LichZone, t lichZoneTime) {
	r := max(float32(.45), z.Radius)
	hue := lichActionTint(z.Kind)
	seed := float32(z.Impact%337) * .13
	strength := (.35 + .48*swingEase(t.progress)) * t.fade
	if t.active {
		strength *= .85
	}
	switch z.Kind {
	case protocol.LichTeleport:
		// Both actual teleport curtains come from the cast state; here
		// only leave a small enchanted destination inscription.
		g.glyph(z.Position, .32, seed, strength*.76, lichFXTeal, 1)
		g.glow(worldPosition(z.Position, .55), .20, .32, strength*.34, lichFXViolet)
		return

	}
	h := .40 + 1.50*t.progress
	rad := min(float32(.74), r*.66)
	if t.active {
		h *= t.fade
		rad += .12 * kingSin(t.age*.27)
	}
	for i := 0; i < 3; i++ {
		g.helix(z.Position, rad, h, t.time*3+seed, strength*.77, hue, i)
	}
	g.glyph(z.Position, min(.42, r*.45), seed, strength*.84, hue, 0)
	p := worldPosition(z.Position, .23+.32*t.progress)
	g.glow(p, .28+.15*t.progress, .25+.21*t.progress, strength*.46, hue)
	if z.Kind == protocol.LichCrystals {
		g.shard(worldPosition(z.Position, .35+.60*t.progress), v3(0, 1, 0), .09+.04*t.progress, .30+.27*t.progress, strength*.9, lichFXMint)
	}
}

// The last phase slowly wrecks the floor. Before activation, jagged
// spectral fissures light the threatened flagstones; afterwards dark
// fractured slabs and a low violet seep remain only at the server's
// exact collapse positions. The safe cross is never painted over by an
// oversized decorative radius, and there is no invented collision.
func (g *lichSpellMesh) collapseZone(z protocol.LichZone, t lichZoneTime) {
	r := max(.35, z.Radius)
	hue := uint32(0xe6a8ff)
	alpha := .46 + .50*swingEase(t.progress)
	if t.active {
		alpha = .83
	}
	pulseAge, pulse := lichHazardPulseAge(z, t)
	kick := float32(0)
	if pulse {
		kick = 1 - swingEase(pulseAge/9)
	}
	plan := lichCollapseLayout(z)
	g.collapseSeams(z, t, plan, kick)
	// Vents and torn violet fire erupt from actual fractured ground
	// only on damage pulses; between pulses, the open fissures simmer.
	for i := 0; i < 5; i++ {
		a := float32(i)*2.399963 + float32(z.Start%17)*.21
		radius := r * (.27 + .44*(.5+.5*kingSin(a*3.1)))
		at := z.Position.Add(lichAxis(a).Mul(radius))
		if t.active {
			if pulse {
				g.flame(at, a, .44+1.47*kick, .19+.25*kick, t.time, .55+.42*kick, hue, 0x963bcb)
				u := (pulseAge + .3) / 9
				pos := lichOffset(z.Position, a, radius+.16*u, .24+4*u*(1-u)*1.0)
				g.shard(pos, v3(kingCos(a), .65, kingSin(a)), .10*(1-u), .35, .84*(1-u), hue)
			} else {
				g.glow(worldPosition(at, .18), .36, .34, .42, 0x9e4bd8)
			}
		} else {
			g.flame(at, a, .22+.66*t.progress, .15+.15*t.progress, t.time, alpha*.82, hue, 0x9d51ce)
		}
	}
}

func (g *lichSpellMesh) zone(z protocol.LichZone, now float64, prisonLock ...uint64) {
	t, ok := lichZoneClock(z, now)
	if !ok {
		return
	}
	// Clear invalid/cancelled events rather than materializing a zero
	// radius at the wrong room. Ritual destinations intentionally use a
	// tiny default as their visual halo; only known action kinds draw.
	switch z.Kind {
	case protocol.LichCurse:
		g.curseZone(z, t)
	case protocol.LichTeleport, protocol.LichSummon, protocol.LichCrystals, protocol.LichRaise:
		g.ritualZone(z, t)
	case protocol.LichPrisonCast:
		locked := len(prisonLock) == 0 || prisonLock[0] != 0 && now >= float64(prisonLock[0])
		lockProgress := t.progress
		if locked && len(prisonLock) > 0 && prisonLock[0] != 0 {
			lockProgress = lichFraction(now, prisonLock[0], z.Impact)
		}
		g.prisonCue(z, t, locked, lockProgress)
	case protocol.LichReap:
		g.reapZone(z, t)
	case protocol.LichCollapse:
		g.collapseZone(z, t)
	}
}
