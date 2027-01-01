package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"sort"
)

// Authoritative state lives in its short-lived zone, never in the audiovisual
// projectile. A dead/disconnected caster cannot bank a delayed attack.
type rangerZone46 struct {
	owner           *Player
	a               config.Ability
	quarry          *Enemy
	afterHit        p.EntityID
	hit             map[p.EntityID]bool
	outbound        map[p.EntityID]bool
	ally            map[*Player]bool // Player identity survives reconnection with a new ID.
	legFrom, legTo  p.Vec2
	legTick, legEnd uint64
}

func init() {
	for _, id := range []p.SkillID{p.HareTurn, p.Flintskip, p.Wallpin, p.QuarryBell, p.FletchingWind, p.RoyalFalcon} {
		spec := expandedSkill{cast: rangerCast46, tick: rangerTick46}
		if id == p.HareTurn {
			spec.validate = func(w *World, h *Player, dir, point p.Vec2, a config.Ability) error {
				if h.RootedUntil > w.Time {
					return fmt.Errorf("you are rooted")
				}
				return nil
			}
		}
		if id == p.QuarryBell {
			spec.validate = func(w *World, h *Player, dir, point p.Vec2, a config.Ability) error {
				if len(rangerRay46(w, h.Position, dir, 14, .28)) == 0 {
					return fmt.Errorf("No quarry in sight")
				}
				return nil
			}
		}
		expandedSkills[id] = spec
	}
}

type rangerEntry46 struct {
	e *Enemy
	t float32
}

func rangerClip46(w *World, from, to p.Vec2) p.Vec2 {
	if w.Dungeon.LineClear(from, to) {
		return to
	}
	return w.clipSegment(from, to)
}
func rangerRay46(w *World, src, dir p.Vec2, length, pad float32) []rangerEntry46 {
	end := rangerClip46(w, src, src.Add(dir.Mul(length)))
	length = end.Distance(src)
	var out []rangerEntry46
	for _, e := range w.Enemies {
		if !e.targetable() {
			continue
		}
		d := e.Position.Sub(src)
		along := d.Dot(dir)
		side := d.Dot(dir.Perp())
		r := e.Radius + pad
		if side*side > r*r {
			continue
		}
		half := float32(math.Sqrt(float64(max(float32(0), r*r-side*side))))
		t := max(float32(0), along-half)
		if along+half < 0 || t > length || !w.Dungeon.LineClear(src, e.Position) {
			continue
		}
		out = append(out, rangerEntry46{e, t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].t < out[j].t || out[i].t == out[j].t && out[i].e.ID < out[j].e.ID })
	return out
}
func rangerOrdered46(w *World) []*Enemy {
	es := make([]*Enemy, 0, len(w.Enemies))
	for _, e := range w.Enemies {
		if e.targetable() {
			es = append(es, e)
		}
	}
	sort.Slice(es, func(i, j int) bool { return es[i].ID < es[j].ID })
	return es
}
func rangerRoot46(w *World, e *Enemy, secs float32) {
	if !e.Dead && !e.immovable() && secs > 0 {
		e.RootUntil = max(e.RootUntil, w.Time+secs)
	}
}
func rangerCast46(w *World, h *Player, id p.SkillID, dir, point p.Vec2, a config.Ability) {
	src := h.Position
	z := zone{Area: p.Area{Owner: h.ID, Skill: id, CastTick: w.Tick, Direction: dir, Center: src, Radius: a.Radius, Until: w.Time + .5}, owner: h.ID}
	switch id {
	case p.HareTurn, p.Flintskip, p.Wallpin:
		const reach = 14
		victims := rangerRay46(w, src, dir, reach, .18)
		z.Path = []p.Vec2{rangerClip46(w, src, src.Add(dir.Mul(reach)))}
		var e *Enemy
		if len(victims) > 0 {
			e = victims[0].e
			z.Path[0] = e.Position
			z.VolleyCount = 1
			if w.knightParry(e, dir.Mul(-1), a.Damage) {
				e = nil
				victims = nil
			} else {
				w.dealDirectionalHit(e, a.Damage, h.ID, id, h, dir.Mul(-1), false)
			}
		}
		switch id {
		case p.HareTurn:
			for _, pursuer := range w.Enemies {
				if pursuer.targetable() && src.Distance(pursuer.Position) <= config.HareSnareRadius && w.Dungeon.LineClear(src, pursuer.Position) {
					rangerRoot46(w, pursuer, a.RootDuration)
				}
			}
			// Use exactly the legal dash trajectory, but truncate it early. It respects
			// the party threshold even if the player is already squeezed into a gate.
			path := w.dashPath(src, dir.Mul(-1))
			legal := []p.Vec2{src}
			left := a.Radius
			for i := 1; i < len(path) && left > 0; i++ {
				d := path[i].Sub(path[i-1])
				n := d.Length()
				if n < .0001 {
					continue
				}
				part := min(left, n)
				legal = append(legal, path[i-1].Add(d.Mul(part/n)))
				left -= part
			}
			h.Position = legal[len(legal)-1]
			w.collectCryptKeyAlong(h, legal)
			h.RoomID = w.Dungeon.FindRoom(h.Position)
			if e != nil && !e.Dead && !e.anchored() && a.SlowDuration > 0 {
				e.SlowUntil = max(e.SlowUntil, w.Time+a.SlowDuration)
			}
			if a.Legendary && len(victims) > 1 {
				n := victims[1].e
				z.Path = append(z.Path, n.Position)
				z.VolleyCount = 2
				w.dealDirectionalHit(n, a.SplashDamage, h.ID, id, h, dir.Mul(-1), false)
			}
			z.Path = append(z.Path, h.Position)
		case p.Flintskip:
			if e != nil {
				seen := map[p.EntityID]bool{e.ID: true}
				from := e.Position
				es := rangerOrdered46(w)
				for i := 0; i < a.Count; i++ {
					var n *Enemy
					best := a.Radius
					for _, t := range es {
						d := t.Position.Distance(from)
						if seen[t.ID] || !t.targetable() || d > best || !w.Dungeon.LineClear(from, t.Position) {
							continue
						}
						if n == nil || d < best || d == best && t.ID < n.ID {
							n, best = t, d
						}
					}
					if n == nil {
						break
					}
					seen[n.ID] = true
					previous := from
					from = n.Position
					z.Path = append(z.Path, from)
					z.VolleyCount++
					w.dealDirectionalHit(n, a.SplashDamage+float32(i)*a.BonusDamage, h.ID, id, h, previous.Sub(n.Position), false)
				}
			}
			z.Until = w.Time + .65
		case p.Wallpin:
			if e != nil && !e.Dead && !e.immovable() {
				at := e.Position
				e.Position = w.moveEnemy(e, dir.Mul(a.Radius))
				blocked := e.Position.Sub(at).Dot(dir) < a.Radius-.12
				if blocked || a.Legendary && e.SlowUntil > w.Time {
					w.skillDamage(e, a.BonusDamage, h.ID, id)
					rangerRoot46(w, e, a.RootDuration)
					z.StrongFinal = true
				}
				z.Path = append(z.Path, e.Position)
			}
		}
	case p.QuarryBell:
		victims := rangerRay46(w, src, dir, 14, .28)
		if len(victims) == 0 {
			return
		}
		target := victims[0].e
		z.TargetID = target.ID
		z.Center = target.Position
		z.Until = w.Time + a.Duration
		z.Path = []p.Vec2{src}
		z.ranger46 = &rangerZone46{owner: h, a: a, quarry: target, afterHit: w.nextID}
	case p.FletchingWind:
		center := rangerClip46(w, src, src.Add(dir.Mul(2)))
		side := dir.Perp().Mul(a.Radius)
		z.Center = center
		z.Path = []p.Vec2{rangerClip46(w, center, center.Sub(side)), rangerClip46(w, center, center.Add(side))}
		z.Until = w.Time + a.Duration
		z.VolleyCount = a.Count
		z.ranger46 = &rangerZone46{owner: h, a: a, hit: make(map[p.EntityID]bool)}
	case p.RoyalFalcon:
		reach := min(a.Radius, src.Distance(point))
		if reach < .25 {
			reach = a.Radius
		}
		to := rangerClip46(w, src, src.Add(dir.Mul(reach)))
		duration := rangerFlightTicks46(src, to)
		z.Path = []p.Vec2{src, to}
		z.Until = w.Time + 2.6
		z.VolleyCount = 1
		z.Radius = .8
		z.ranger46 = &rangerZone46{owner: h, a: a, legFrom: src, legTo: to, legTick: w.Tick, legEnd: w.Tick + duration, hit: map[p.EntityID]bool{}, ally: map[*Player]bool{}}
	}
	w.Areas = append(w.Areas, z)
}
func rangerFlightTicks46(a, b p.Vec2) uint64 {
	return max(uint64(5), uint64(math.Ceil(float64(a.Distance(b)/16*p.TickRate))))
}
func rangerTick46(w *World, z *zone, dt float32) bool {
	if w.Time+.00001 >= z.Until {
		return false
	}
	v := z.ranger46
	if v == nil {
		return true
	}
	if v.owner.Dead || w.Players[v.owner.ID] != v.owner {
		return false
	}
	switch z.Skill {
	case p.QuarryBell:
		e := v.quarry
		if !e.Dead && (!e.targetable() || w.Enemies[e.ID] != e) {
			return false
		}
		z.Center = e.Position
		// Use a confirmed damage receipt, not net HP or the dead flag: a same-tick
		// heal must not cancel a hit, and a scripted despawn must not detonate.
		var wound float32
		for i := len(w.HitEffects) - 1; i >= 0; i-- {
			hit := w.HitEffects[i]
			if hit.ID <= v.afterHit {
				break
			}
			if hit.TargetID == e.ID && hit.Damage > 0 {
				wound = hit.Damage // Keep the earliest confirmed wound.
			}
		}
		if wound == 0 {
			v.afterHit = w.nextID
			return !e.Dead
		}
		// Consume the seal before dealing any bonus damage; it cannot re-arm.
		z.ranger46 = nil
		z.StrongFinal = true
		z.CastTick = w.Tick
		z.Until = w.Time + .42
		bonus := min(wound*.5, v.a.BonusDamage)
		z.Path = nil
		for _, t := range rangerOrdered46(w) {
			if t.Position.Distance(e.Position) > v.a.Radius || !w.Dungeon.LineClear(e.Position, t.Position) {
				continue
			}
			n := v.a.SplashDamage
			if t == e {
				n = v.a.Damage
			}
			if len(z.Path) < 8 {
				z.Path = append(z.Path, t.Position)
			}
			w.skillDamage(t, n+bonus, v.owner.ID, z.Skill)
			rangerRoot46(w, t, v.a.RootDuration)
		}
	case p.FletchingWind:
		l, r := z.Path[0], z.Path[1]
		for _, e := range rangerOrdered46(w) {
			if v.hit[e.ID] || !combat.SegmentCircle(l, r, e.Position, e.Radius+.18) || !w.Dungeon.LineClear(z.Center, e.Position) {
				continue
			}
			v.hit[e.ID] = true
			w.skillDamage(e, v.a.Damage, v.owner.ID, z.Skill)
			if !e.Dead && !e.immovable() {
				e.SlowUntil = max(e.SlowUntil, w.Time+v.a.SlowDuration)
			}
		}
		rangerIntercept46(w, z, dt, 0)
	case p.RoyalFalcon:
		if w.Tick < v.legTick {
			return true
		}
		old := z.Center
		progress := min(float32(1), float32(w.Tick-v.legTick)/float32(v.legEnd-v.legTick))
		want := v.legFrom.Add(v.legTo.Sub(v.legFrom).Mul(progress))
		z.Center = rangerClip46(w, old, want)
		for _, e := range rangerOrdered46(w) {
			if v.hit[e.ID] || !combat.SegmentCircle(old, z.Center, e.Position, z.Radius+e.Radius) || !w.Dungeon.LineClear(old, e.Position) {
				continue
			}
			v.hit[e.ID] = true
			d := v.a.Damage
			if z.VolleyCount == 2 {
				d = v.a.LastDamage
				if v.outbound[e.ID] {
					d += v.a.BonusDamage
					z.StrongFinal = true
				}
			}
			before := e.HP
			w.skillDamage(e, d, v.owner.ID, z.Skill)
			if e.HP == before {
				delete(v.hit, e.ID)
			}
		}
		if z.VolleyCount == 2 && v.a.Duration > 0 {
			for _, ally := range w.sortedPlayers() {
				if !ally.Dead && !v.ally[ally] && combat.SegmentCircle(old, z.Center, ally.Position, 1.15) && w.Dungeon.LineClear(old, ally.Position) {
					ally.HasteUntil = max(ally.HasteUntil, w.Time+v.a.Duration)
					v.ally[ally] = true
				}
			}
		}
		if w.Tick >= v.legEnd || z.Center.Distance(want) > .06 {
			if z.VolleyCount == 2 {
				return false
			}
			delta := v.owner.Position.Sub(z.Center)
			to := rangerClip46(w, z.Center, z.Center.Add(delta.Normalize().Mul(min(delta.Length(), v.a.Radius+4))))
			origin := v.legFrom
			v.legFrom, v.legTo = z.Center, to
			v.legTick = w.Tick + 4
			v.legEnd = v.legTick + rangerFlightTicks46(z.Center, to)
			z.VolleyCount = 2
			z.Path = []p.Vec2{v.legFrom, v.legTo, origin}
			z.Direction = to.Sub(z.Center).Normalize()
			z.CastTick = w.Tick
			v.outbound, v.hit = v.hit, make(map[p.EntityID]bool)
		}
	}
	return true
}
func rangerCross46(a, b, c, d p.Vec2, r float32) bool {
	cross := func(x, y p.Vec2) float32 { return x.X*y.Y - x.Y*y.X }
	x, y := b.Sub(a), d.Sub(c)
	det := cross(x, y)
	if det != 0 {
		n, m := cross(c.Sub(a), y)/det, cross(c.Sub(a), x)/det
		if n >= 0 && n <= 1 && m >= 0 && m <= 1 {
			return true
		}
	}
	return combat.SegmentCircle(a, b, c, r) || combat.SegmentCircle(a, b, d, r) || combat.SegmentCircle(c, d, a, r) || combat.SegmentCircle(c, d, b, r)
}

func rangerIntercept46(w *World, z *zone, dt float32, after p.EntityID) {
	v := z.ranger46
	l, r := z.Path[0], z.Path[1]
	var ids []p.EntityID
	for id, proj := range w.Projectiles {
		if id <= after || !proj.Hostile || (proj.Kind != p.Arrow && proj.Kind != p.Net && proj.Kind != p.SpiritOrb && proj.Kind != p.Bolt && proj.Kind != p.SoulSickle) {
			continue
		}
		next := proj.Position.Add(proj.Velocity.Mul(dt))
		if proj.Kind == p.SoulSickle {
			caster := w.Enemies[proj.OwnerID]
			if proj.sickle == nil || caster == nil || caster.Dead || proj.Life <= dt {
				continue
			}
			next, _, _ = w.sickleSegment(proj, caster, config.SickleSpeed*dt)
		}
		if rangerCross46(l, r, proj.Position, next, proj.Radius+.1) && w.Dungeon.LineClear(z.Center, proj.Position) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		proj := w.Projectiles[id]
		if proj == nil {
			continue
		}
		delete(w.Projectiles, id)
		z.VolleyCount--
		z.CastTick = w.Tick
		z.Path = []p.Vec2{l, r, proj.Position}
		if v.a.Legendary {
			if sender := w.Enemies[proj.OwnerID]; sender != nil && sender.targetable() && sender.Position.Distance(proj.Position) <= 14 && w.Dungeon.LineClear(proj.Position, sender.Position) {
				z.Path = append(z.Path, sender.Position)
				w.skillDamage(sender, v.a.SplashDamage, v.owner.ID, z.Skill)
			}
		}
		if z.VolleyCount <= 0 {
			z.ranger46 = nil
			z.Until = w.Time + .24
			break
		}
	}
}

func (w *World) interceptNewWardShots46(dt float32, after p.EntityID) {
	if w.nextID == after || len(w.Projectiles) == 0 {
		return
	}
	// Preserve updateSkills area order, even when both ward types overlap.
	// Each ward keeps its original candidate geometry and sorting, and only
	// the new IDs can spend remaining capacity before their first movement.
	startLen := len(w.Areas)
	for i := 0; i < startLen && i < len(w.Areas); i++ {
		z := &w.Areas[i]
		switch z.Skill {
		case p.FletchingWind:
			v := z.ranger46
			if v == nil || z.VolleyCount <= 0 || w.Time+.00001 >= z.Until || v.owner.Dead || w.Players[v.owner.ID] != v.owner {
				continue
			}
			rangerIntercept46(w, z, dt, after)
		case p.CenserSweep:
			st := z.cleric46
			if st == nil || w.Time+.00001 >= z.Until || st.owner == nil || st.owner.Dead || w.Players[st.owner.ID] != st.owner || w.Defeat || w.Victory || st.caught >= st.a.Count {
				continue
			}
			c46CatchAfter(w, z, after)
		}
	}
}
