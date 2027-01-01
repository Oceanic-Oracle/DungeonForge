package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"sort"
)

// Values are captured at cast time, never read from a subsequently swapped skill.
// All child effects live in the authoritative world, expire with their single cast,
// and cannot heal a dead/disconnected hero or carry into a new training session.
type cleric46State struct {
	a             config.Ability
	owner         *Player
	stage, caught int
	nextBeat      uint64
	touched       map[*Player]bool
	marked        map[p.EntityID]bool
}

func init() {
	for _, id := range []p.SkillID{p.SunNeedle, p.CenserSweep, p.PilgrimOil, p.JudgmentBell, p.VotiveThread, p.SeraphDescent} {
		id := id
		expandedSkills[id] = expandedSkill{cast: cleric46Cast, validate: func(w *World, h *Player, dir, point p.Vec2, a config.Ability) error {
			switch id {
			case p.PilgrimOil, p.JudgmentBell, p.VotiveThread, p.SeraphDescent:
				reach := float32(9)
				if id == p.VotiveThread {
					reach = a.Radius
				}
				if point.Distance(h.Position) > reach || !w.Dungeon.CanOccupy(point, .1) || !w.Dungeon.LineClear(h.Position, point) {
					return fmt.Errorf("target out of reach")
				}
				if id == p.VotiveThread && point.Distance(h.Position) < .75 {
					return fmt.Errorf("target out of reach")
				}
			}
			return nil
		}, tick: cleric46Tick}
	}
}
func c46Enemies(w *World) []*Enemy {
	es := make([]*Enemy, 0, len(w.Enemies))
	for _, e := range w.Enemies {
		if e.targetable() {
			es = append(es, e)
		}
	}
	sort.Slice(es, func(i, j int) bool { return es[i].ID < es[j].ID })
	return es
}
func c46SegDist(q, a, b p.Vec2) float32 {
	axis := b.Sub(a)
	if axis.Dot(axis) < .00001 {
		return q.Distance(a)
	}
	along := max(float32(0), min(float32(1), q.Sub(a).Dot(axis)/axis.Dot(axis)))
	return q.Distance(a.Add(axis.Mul(along)))
}
func c46ClearEnd(w *World, at, dir p.Vec2, length float32) p.Vec2 {
	end := at.Add(dir.Mul(length))
	if w.Dungeon.LineClear(at, end) {
		return end
	}
	lo, hi := float32(0), length
	for range 13 {
		m := (lo + hi) / 2
		if w.Dungeon.LineClear(at, at.Add(dir.Mul(m))) {
			lo = m
		} else {
			hi = m
		}
	}
	return at.Add(dir.Mul(lo))
}
func c46Visible(w *World, at, pos p.Vec2, r float32) bool {
	return at.Distance(pos) <= r && w.Dungeon.LineClear(at, pos)
}
func c46Push(w *World, e *Enemy, from p.Vec2, n float32) {
	if !e.immovable() {
		e.Position = w.moveEnemy(e, e.Position.Sub(from).Normalize().Mul(n))
	}
}
func cleric46Cast(w *World, h *Player, id p.SkillID, dir, point p.Vec2, a config.Ability) {
	center := point
	st := &cleric46State{a: a, owner: h}
	span := float32(.45)
	z := zone{Area: p.Area{Skill: id, Owner: h.ID, CastTick: w.Tick, Direction: dir, Center: center, Radius: a.Radius, StrongFinal: a.Legendary}, owner: h.ID, cleric46: st}
	switch id {
	case p.SunNeedle:
		z.Center = h.Position
		end := c46ClearEnd(w, h.Position, dir, a.Radius)
		z.Path = []p.Vec2{end}
		es := c46Enemies(w)
		sort.SliceStable(es, func(i, j int) bool {
			return es[i].Position.Sub(h.Position).Dot(dir) < es[j].Position.Sub(h.Position).Dot(dir)
		})
		for _, e := range es {
			if len(z.Path) > a.Count {
				break
			}
			v := e.Position.Sub(h.Position)
			if v.Dot(dir) < 0 || v.Dot(dir) > end.Distance(h.Position) || c46SegDist(e.Position, h.Position, end) > .22+e.Radius || !w.Dungeon.LineClear(h.Position, e.Position) {
				continue
			}
			before := e.HP
			hit := a.Damage + float32(len(z.Path)-1)*a.BonusDamage
			if w.knightParry(e, dir.Mul(-1), hit) {
				z.Path = append(z.Path, e.Position)
				z.Path[0] = e.Position
				break
			}
			w.dealDirectionalHit(e, hit, h.ID, id, h, dir.Mul(-1), false)
			if e.HP < before {
				z.Path = append(z.Path, e.Position)
				if a.Healing > 0 && !h.Dead {
					w.healWith(h, h, a.Healing, id)
				}
			}
		}
		if len(z.Path) > a.Count {
			z.Path[0] = h.Position.Add(dir.Mul(z.Path[len(z.Path)-1].Sub(h.Position).Dot(dir)))
		}
		for i := range w.Areas {
			oil := &w.Areas[i]
			if oil.Skill == p.PilgrimOil && c46SegDist(oil.Center, h.Position, z.Path[0]) <= oil.Radius && w.Dungeon.LineClear(h.Position, oil.Center) {
				igniteOil46(w, oil)
			}
		}
	case p.CenserSweep:
		z.Center = h.Position
		span = a.Duration
		for _, e := range c46Enemies(w) {
			if c46Visible(w, h.Position, e.Position, a.Radius) {
				w.skillDamage(e, a.Damage, h.ID, id)
				if !e.Dead {
					c46Push(w, e, h.Position, 1.5)
				}
			}
		}
		c46Catch(w, &z)
	case p.PilgrimOil:
		span = a.Duration
		z.Path = []p.Vec2{h.Position}
		st.touched = make(map[*Player]bool)
	case p.JudgmentBell:
		span = .97
		if a.Count == 2 {
			span += .65
		}
		st.nextBeat = w.Tick + 16
	case p.VotiveThread:
		span = float32(a.Count)*.7 + .35
		z.Center = h.Position
		z.Path = []p.Vec2{point}
		st.nextBeat = w.Tick + 21
	case p.SeraphDescent:
		span = 2
		st.nextBeat = w.Tick + 12
		st.marked = make(map[p.EntityID]bool)
	}
	z.Until = w.Time + span
	if id == p.PilgrimOil {
		c46Anoint(w, &z)
	}
	w.Areas = append(w.Areas, z)
}
func cleric46Tick(w *World, z *zone, dt float32) bool {
	st := z.cleric46
	if st == nil || w.Time+.00001 >= z.Until || st.owner == nil || st.owner.Dead || w.Players[st.owner.ID] != st.owner || w.Defeat || w.Victory {
		return false
	}
	h := st.owner
	a := st.a
	switch z.Skill {
	case p.CenserSweep:
		z.Center = h.Position
		c46Catch(w, z)
	case p.PilgrimOil:
		c46Anoint(w, z)
	case p.JudgmentBell:
		if st.stage >= a.Count || w.Tick < st.nextBeat {
			break
		}
		base := a.Damage
		if st.stage > 0 {
			base *= .5
		}
		z.Path = nil
		for _, e := range c46Enemies(w) {
			if !c46Visible(w, z.Center, e.Position, a.Radius) {
				continue
			}
			dmg := base
			if st.stage == 0 && e.Position.Distance(z.Center) <= config.BellCoreRadius {
				dmg += a.BonusDamage
			}
			if st.stage == 0 && (e.State == "stunned" || e.RootUntil > w.Time) {
				dmg += a.SplashDamage
			}
			w.skillDamage(e, dmg, h.ID, z.Skill)
			if !e.Dead && !e.immovable() && st.stage == 0 {
				e.interrupt(w.Tick)
				e.State = "stunned"
				e.StateLeft = max(e.StateLeft, a.Stun)
			}
			if len(z.Path) < 6 {
				z.Path = append(z.Path, e.Position)
			}
		}
		st.stage++
		z.VolleyCount = st.stage
		st.nextBeat += 20
	case p.VotiveThread:
		anchor := z.Path[0]
		z.Center = h.Position
		if !c46Visible(w, z.Center, anchor, a.Radius+1.5) {
			return false
		}
		if st.stage >= a.Count || w.Tick < st.nextBeat {
			break
		}
		st.stage++
		st.nextBeat += 21
		z.VolleyCount = st.stage
		z.Path = []p.Vec2{anchor}
		damage := a.Damage
		if h.Position.Distance(anchor) >= config.TautThreadLength {
			damage += a.BonusDamage
		}
		for _, e := range c46Enemies(w) {
			if c46SegDist(e.Position, h.Position, anchor) <= e.Radius+.4 && w.Dungeon.LineClear(h.Position, e.Position) {
				w.skillDamage(e, damage, h.ID, z.Skill)
				if len(z.Path) < 6 {
					z.Path = append(z.Path, e.Position)
				}
			}
		}
		for _, ally := range w.sortedPlayers() {
			if !ally.Dead && c46SegDist(ally.Position, h.Position, anchor) <= .85 && w.Dungeon.LineClear(h.Position, ally.Position) {
				heal := a.Healing
				if a.Cleanse && st.stage == a.Count {
					heal *= 2
					w.cleanse(ally)
				}
				w.healWith(h, ally, heal, z.Skill)
			}
		}
	case p.SeraphDescent:
		if st.stage >= 3 || w.Tick < st.nextBeat {
			break
		}
		st.stage++
		st.nextBeat += 12
		z.VolleyCount = st.stage
		z.Path = nil
		side := float32(-1)
		if st.stage == 2 {
			side = 1
		}
		start := z.Center.Add(z.Direction.Perp().Mul(.5 * side))
		tip := z.Center.Add(z.Direction.Perp().Mul(a.Radius * side)).Sub(z.Direction.Mul(1.7))
		for _, e := range c46Enemies(w) {
			if !w.Dungeon.LineClear(z.Center, e.Position) {
				continue
			}
			dist := e.Position.Distance(z.Center)
			dmg := a.Damage
			if st.stage == 3 {
				if dist <= 2.1+e.Radius {
					dmg = a.LastDamage
				} else if a.SplashDamage > 0 && st.marked[e.ID] && dist <= 5 {
					dmg = a.SplashDamage
				} else {
					continue
				}
			} else if c46SegDist(e.Position, start, tip) > .68+e.Radius {
				continue
			}
			before := e.HP
			w.skillDamage(e, dmg, h.ID, z.Skill)
			if e.HP < before {
				if len(z.Path) < 7 {
					z.Path = append(z.Path, e.Position)
				}
				if st.stage < 3 {
					st.marked[e.ID] = true
					if !e.Dead && !e.immovable() && dist > .1 {
						e.Position = w.moveEnemy(e, z.Center.Sub(e.Position).Normalize().Mul(min(dist-.1, float32(1.5))))
					}
				}
			}
		}
		if st.stage == 3 {
			for _, ally := range w.sortedPlayers() {
				if !ally.Dead && c46Visible(w, z.Center, ally.Position, 2.1+config.PlayerRadius) {
					w.healWith(h, ally, a.Healing, z.Skill)
				}
			}
		}
	}
	return true
}

// A flash is instantaneous. Keep the movement aura's original expiry.
func igniteOil46(w *World, z *zone) {
	st := z.cleric46
	if st == nil || z.VolleyCount != 0 || w.Time >= z.Until || st.owner.Dead || w.Players[z.owner] != st.owner {
		return
	}
	z.VolleyCount = 1
	z.CastTick = w.Tick
	z.Path = nil
	for _, e := range c46Enemies(w) {
		if w.insideArea(z.Area, e.Position) {
			w.skillDamage(e, st.a.Damage, z.owner, z.Skill)
		}
	}
}

func c46Anoint(w *World, z *zone) {
	st := z.cleric46
	a := st.a
	for _, e := range w.Enemies {
		if !e.targetable() || !w.insideArea(z.Area, e.Position) {
			continue
		}
		if e.BurnRemaining > 0 && z.VolleyCount == 0 {
			igniteOil46(w, z)
		}
		if !e.Dead && !e.immovable() {
			e.SlowUntil = max(e.SlowUntil, w.Time+a.SlowDuration)
		}
	}
	for _, h := range w.Players {
		if !h.Dead && c46Visible(w, z.Center, h.Position, a.Radius) {
			h.HasteUntil = max(h.HasteUntil, w.Time+a.SlowDuration)
			if a.Cleanse && !st.touched[h] {
				w.removeCondition(h, p.Slow)
				w.removeCondition(h, p.Root)
				st.touched[h] = true
			}
		}
	}
}
func c46Catch(w *World, z *zone) {
	c46CatchAfter(w, z, 0)
}

// A nonzero cutoff restricts the second, post-enemy pass to new projectiles.
// Casting and ordinary pre-enemy ticks retain the original all-projectile pass.
func c46CatchAfter(w *World, z *zone, after p.EntityID) {
	st := z.cleric46
	a := st.a
	if st.caught >= a.Count {
		return
	}
	var hits []*Projectile
	for _, q := range w.Projectiles {
		if (after == 0 || q.ID > after) && q.Hostile && (q.Kind == p.Arrow || q.Kind == p.Bolt || q.Kind == p.SoulSickle || q.Kind == p.Net) && c46Visible(w, z.Center, q.Position, a.Radius) {
			hits = append(hits, q)
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		di, dj := hits[i].Position.Distance(z.Center), hits[j].Position.Distance(z.Center)
		return di < dj || di == dj && hits[i].ID < hits[j].ID
	})
	for _, q := range hits {
		if st.caught >= a.Count {
			break
		}
		st.caught++
		z.VolleyCount = st.caught
		delete(w.Projectiles, q.ID)
		z.Path = append(append([]p.Vec2(nil), z.Path...), q.Position)
		if a.SplashDamage > 0 {
			var best *Enemy
			distance := float32(5)
			for _, e := range c46Enemies(w) {
				d := e.Position.Distance(q.Position)
				if d <= 5 && (best == nil || d < distance) && w.Dungeon.LineClear(q.Position, e.Position) {
					distance, best = d, e
				}
			}
			if best != nil {
				w.skillDamage(best, a.SplashDamage, st.owner.ID, z.Skill)
			}
		}
	}
}
