package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
)

type stormHits struct {
	last           uint64
	small          int
	protectedUntil uint64
}

type walkHistory struct {
	last    protocol.Vec2
	room    protocol.RoomID
	samples [3]protocol.Vec2
	n       int
}

// Only ordinary displacement measured by updatePlayers enters the median.
func (h *walkHistory) sample(p *Player) protocol.Vec2 {
	v := p.Velocity
	if v.Length() > config.PlayerSpeed*1.31 {
		v = protocol.Vec2{}
	}
	if h.room != p.RoomID || h.last.Distance(p.Position) > .3 {
		h.n = 0
	}
	h.last, h.room = p.Position, p.RoomID
	h.samples[h.n%3] = v
	h.n++
	if h.n < 3 {
		return v
	}
	a, b, c := h.samples[0], h.samples[1], h.samples[2]
	median := func(x, y, z float32) float32 { return max(min(x, y), min(max(x, y), z)) }
	return protocol.Vec2{X: median(a.X, b.X, c.X), Y: median(a.Y, b.Y, c.Y)}
}

func (e *Enemy) cancelMark() {
	if len(e.areas) > 0 && !e.areas[0].Active {
		e.areas = nil
		e.markTarget = nil
		e.markWalk = walkHistory{}
		e.markHit = nil
	}
}

func (w *World) groundClear(from, to protocol.Vec2) bool {
	if !w.Dungeon.LineClear(from, to) {
		return false
	}
	delta := to.Sub(from)
	n := max(1, int(math.Ceil(float64(delta.Length())/.05)))
	for _, prop := range w.Dungeon.Props {
		for i := 0; i <= n; i++ {
			if prop.Overlaps(from.Add(delta.Mul(float32(i)/float32(n))), .025) {
				return false
			}
		}
	}
	return true
}

func (w *World) resolveThunder(e *Enemy) {
	if e.State == "stunned" {
		e.cancelMark()
	}
	if len(e.areas) > 0 {
		a := &e.areas[0]
		if !a.Locked && !w.trackMark(e, a) {
			e.cancelMark()
			return
		}
		if w.Tick < a.Until {
			return
		}
		age := w.Tick - a.Until
		if age >= config.StormDuration+config.StormTrace {
			e.areas = nil
			e.markHit = nil
			return
		}
		if !a.Active {
			a.Active = true
			if age == 0 {
				w.stormDamage(e, a.Position, true)
			}
		}
		// Keep impacts in snapshots through their entire afterglow, including
		// the interpolation delay, even when a datagram is lost.
		for len(a.Strikes) > 0 && w.Tick >= a.Strikes[0].Hit+config.StormTrace+4 {
			a.Strikes = a.Strikes[1:]
		}
		if age%config.StormInterval == 0 && age/config.StormInterval < config.StormGroups {
			w.stormGroup(a, age/config.StormInterval)
		}
		for _, b := range a.Strikes {
			if b.Hit == w.Tick {
				w.stormDamage(e, b.Position, false)
			}
		}
		return
	}
	if w.Tick < e.nextMark || e.State == "stunned" {
		return
	}
	for _, shot := range w.Projectiles {
		if shot.Kind == protocol.Net && shot.OwnerID == e.ID {
			return
		}
	}
	var best *Player
	for _, p := range w.targets() {
		if p.Dead || !w.Dungeon.LineClear(e.Position, p.Position) {
			continue
		}
		if best == nil || p.ID < best.ID {
			best = p
		}
		if p.ID == e.TargetID {
			best = p
			break
		}
	}

	if best == nil || !w.markExit(best, []dangerDisk{{best.Position, config.ThunderRadius, w.Tick + config.MarkTicks - config.MarkAim}}) {
		return
	}
	e.markTarget = best
	e.markWalk = walkHistory{}
	e.areas = []protocol.TraitArea{{Source: e.ID, CastID: w.newID(), Target: best.ID, Kind: e.trait, Start: w.Tick, Until: w.Tick + config.MarkTicks}}
	w.trackMark(e, &e.areas[0])
	e.nextMark = w.Tick + config.MarkTicks + config.StormDuration + config.MarkCooldown
}

func (w *World) trackMark(e *Enemy, a *protocol.TraitArea) bool {
	p := e.markTarget
	if p == nil || p.Dead || (w.Players[p.ID] != p && w.Ghosts[p.ID] != p) || !w.Dungeon.LineClear(e.Position, p.Position) {
		return false
	}
	a.Target = p.ID
	a.Position = p.Position
	velocity := e.markWalk.sample(p)
	lead := velocity.Mul(config.MarkLead)
	n := max(1, int(math.Ceil(float64(lead.Length())/.08)))
	for i := 1; i <= n; i++ {
		point := p.Position.Add(lead.Mul(float32(i) / float32(n)))
		if !w.Dungeon.CanOccupy(point, config.PlayerRadius) || !w.Dungeon.LineClear(e.Position, point) {
			break
		}
		a.Position = point
	}
	e.Aim = a.Position
	if w.Tick < a.Start+config.MarkAim {
		return true
	}

	for _, hero := range w.sortedPlayers() {
		if !hero.Dead && !w.markExit(hero, []dangerDisk{{a.Position, config.ThunderRadius, a.Until}}) {
			return false
		}
	}
	a.Locked = true
	if e.State == "shoot" {
		e.State = "release"
	}
	e.markTarget = nil
	e.markHit = make(map[*Player]stormHits)
	return true
}

func (w *World) stormDamage(e *Enemy, at protocol.Vec2, central bool) {
	radius, damage := float32(config.StormSmallRadius), float32(config.StormSmallDamage)
	if central {
		radius, damage = config.ThunderRadius, config.ThunderCenterDamage
	}
	for _, p := range w.targets() {
		hits := e.markHit[p]
		if p.Dead || p.InvulnerableUntil > w.Time || w.Tick <= hits.protectedUntil || hits.last != 0 && w.Tick-hits.last < config.StormHitGap || !central && hits.small >= config.StormHitLimit {
			continue
		}
		if p.Position.Distance(e.areas[0].Position) > config.StormRadius || p.Position.Distance(at) > radius || !w.groundClear(at, p.Position) {
			continue
		}
		hits.last = w.Tick
		if !central {
			hits.small++
		}
		e.markHit[p] = hits
		w.enemyHitAlong(e.ID, p, damage, p.Position.Sub(at))
	}
}

type dangerDisk struct {
	at     protocol.Vec2
	radius float32
	hit    uint64
}

func (w *World) exposed(pos protocol.Vec2, d dangerDisk) bool {
	return pos.Distance(d.at) <= d.radius+.04 && w.groundClear(d.at, pos)
}

// Try standing still, then 24 walking directions. Reserve five ticks for
// interpolation and reaction. Check each pending circle at its own deadline.
func (w *World) markExit(p *Player, disks []dangerDisk) bool {
	var last uint64
	safe := true
	for _, d := range disks {
		last = max(last, d.hit)
		if w.exposed(p.Position, d) {
			safe = false
		}
	}
	if safe {
		return true
	}
directions:
	for i := range 24 {
		dir := combat.Rotate(protocol.Vec2{X: 1}, float32(i)*math.Pi/12)
		pos := p.Position
		for tick := w.Tick; tick <= last; tick++ {
			now := w.Time + float32(tick-w.Tick)*config.FixedDelta
			if tick > w.Tick+5 && max(p.RootedUntil, p.StunnedUntil) <= now {
				speed := float32(config.PlayerSpeed)
				if p.SlowUntil > now {
					speed *= .45
				}
				pos = w.moveHero(pos, dir.Mul(speed*config.FixedDelta))
			}
			for _, d := range disks {
				if tick == d.hit && w.exposed(pos, d) {
					continue directions
				}
			}
		}
		return true
	}
	return false
}

func (w *World) pendingStorm(a *protocol.TraitArea) []dangerDisk {
	var out []dangerDisk
	if !a.Active && a.Until >= w.Tick {
		out = append(out, dangerDisk{a.Position, config.ThunderRadius, a.Until})
	}
	for _, b := range a.Strikes {
		if b.Hit >= w.Tick {
			out = append(out, dangerDisk{b.Position, config.StormSmallRadius, b.Hit})
		}
	}
	return out
}

// Another archer can land a net after a warning has already been published.
// Keep that warning fixed for everyone else.
func (w *World) protectNet(p *Player) {
	for _, e := range w.Enemies {
		if e.trait != protocol.ThunderMark || len(e.areas) == 0 || !e.areas[0].Locked {
			continue
		}
		for _, d := range w.pendingStorm(&e.areas[0]) {
			if !w.markExit(p, []dangerDisk{d}) {
				h := e.markHit[p]
				h.protectedUntil = max(h.protectedUntil, d.hit)
				e.markHit[p] = h
			}
		}
	}
}

func (w *World) stormGroup(a *protocol.TraitArea, group uint64) {
	heroes := w.sortedPlayers()
	var inside []*Player
	for _, p := range heroes {
		if !p.Dead && p.Position.Distance(a.Position) <= config.StormRadius && w.groundClear(a.Position, p.Position) {
			inside = append(inside, p)
		}
	}
	const reach = config.StormRadius - config.StormSmallRadius
	angle := float32(uint64(a.CastID)%360)*math.Pi/180 + float32(group)*2.39996
	axis := combat.Rotate(protocol.Vec2{X: 1}, angle)
	var preferred [2]protocol.Vec2
	if len(inside) > 0 {
		hero := inside[int(group)%len(inside)]
		offset := hero.Position.Sub(a.Position)
		v := hero.Velocity
		if v.Length() > config.PlayerSpeed*1.31 {
			v = protocol.Vec2{}
		}
		dir := v.Normalize()
		if v.Length() < .1 {
			dir = offset.Normalize()
			if offset.Length() < .1 {
				dir = axis
			}
		}
		preferred[0] = offset.Add(v.Mul(config.MarkLead))
		preferred[1] = offset.Add(dir.Mul(4.1))
		// At the rim reserve room for the exit circle by shortening the lead.
		if preferred[1].Length() > reach {
			preferred[1] = preferred[1].Normalize().Mul(reach - .001)
			if preferred[0].Distance(preferred[1]) < 2.45 && offset.Distance(preferred[1]) >= 2.45 {
				preferred[0] = preferred[1].Add(offset.Sub(preferred[1]).Normalize().Mul(2.45))
			}
		}
	}
	pending := w.pendingStorm(a)
	// A player may already have waited too long to dodge an older warning.
	// Keep its spacing but don't require a new route to undo that choice.
	routes := make(map[*Player][]dangerDisk)
	for _, p := range heroes {
		if !p.Dead && w.markExit(p, pending) {
			routes[p] = append([]dangerDisk(nil), pending...)
		}
	}
	for slot := range 3 {
		warn := w.Tick + uint64(slot)
		hit := warn + config.StormWarning
		// Golden-angle fallback covers the disk even after the party leaves.
	candidates:
		for attempt := range 48 {
			delta := combat.Rotate(axis, float32(attempt+slot*17)*2.39996).Mul(5.1 - .94*float32(attempt%6))
			if attempt == 0 && slot < 2 && len(inside) > 0 {
				delta = preferred[slot]
			}
			if delta.Length() > reach {
				delta = delta.Normalize().Mul(reach - .001)
			}
			point := a.Position.Add(delta)
			for _, d := range pending {
				if point.Distance(d.at) < 2*config.StormSmallRadius+.03 {
					continue candidates
				}
			}
			if !w.Dungeon.CanOccupy(point, config.StormSmallRadius) || !w.groundClear(a.Position, point) {
				continue
			}
			disk := dangerDisk{point, config.StormSmallRadius, hit}
			for _, p := range heroes {
				if !p.Dead && !w.markExit(p, append(routes[p], disk)) {
					continue candidates
				}
			}
			for _, p := range heroes {
				routes[p] = append(routes[p], disk)
			}
			pending = append(pending, disk)
			a.Strikes = append(a.Strikes, protocol.StormStrike{Position: point, Warn: warn, Hit: hit})
			break
		}
	}
}
