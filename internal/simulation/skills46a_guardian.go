package simulation

import (
	"fmt"
	"math"
	"sort"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Each rope keeps its own confirmed target. A miss or an immune boss must
// never reel the next thing that happens to enter the same line.
type guardian46Hook struct {
	target   p.EntityID
	limit    float32
	attached bool
}
type guardian46State struct {
	a        config.Ability
	hit      map[p.EntityID]bool
	hooks    []guardian46Hook
	lastTick uint64
}

// All six skills use normal server action validation, costs and per-skill
// cooldowns. Area paths contain actual floor contacts, not client hit claims.
func init() {
	for _, id := range []p.SkillID{p.ShieldBash, p.IronStep, p.Riposte, p.ChainGrasp, p.Earthsplitter, p.LastBastion} {
		spec := expandedSkill{cast: guardian46aCast, tick: guardian46aTick}
		switch id {
		case p.ChainGrasp:
			spec.validate = func(w *World, h *Player, d, pt p.Vec2, a config.Ability) error {
				if len(w.guardian46aTargets(h, h.Position, d, a.Radius, 1, false)) == 0 {
					return fmt.Errorf("target out of reach")
				}
				return nil
			}
		case p.IronStep:
			spec.validate = func(w *World, h *Player, d, pt p.Vec2, a config.Ability) error {
				if h.SlowUntil > w.Time || h.RootedUntil > w.Time {
					return fmt.Errorf("cannot dash while slowed, rooted or stunned")
				}
				if h.Position.Distance(w.guardian46aRush(h, d, a.Radius)) < .32 {
					return fmt.Errorf("dash blocked")
				}
				return nil
			}
		case p.Earthsplitter:
			spec.validate = func(w *World, h *Player, d, pt p.Vec2, a config.Ability) error {
				if w.Dungeon.GroundReach(w.Dungeon.FindRoom(h.Position), h.Position, d, 1) < .7 {
					return fmt.Errorf("target out of reach")
				}
				return nil
			}
		}
		expandedSkills[id] = spec
	}
}

// Stable distance order gives ties to lower entity IDs. A sector is measured
// from the cast, not the camera. Crowd-control never interrupts boss scripts.
func (w *World) guardian46aTargets(h *Player, center, dir p.Vec2, reach, width float32, sector bool) []*Enemy {
	var found []*Enemy
	for _, e := range w.Enemies {
		if !e.targetable() || (e.RoomID != "" && h.RoomID != "" && e.RoomID != h.RoomID) || !w.Dungeon.LineClear(center, e.Position) {
			continue
		}
		v := e.Position.Sub(center)
		dot := v.Dot(dir)
		if sector {
			if v.Length() > reach+e.Radius || dot < v.Length()*width {
				continue
			}
		} else {
			if dot < 0 || dot > reach+e.Radius || float32(math.Abs(float64(v.Dot(dir.Perp())))) > width+e.Radius {
				continue
			}
		}
		found = append(found, e)
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i].Position.Distance(center), found[j].Position.Distance(center)
		if a == b {
			return found[i].ID < found[j].ID
		}
		return a < b
	})
	return found
}

func (w *World) guardian46aRush(h *Player, d p.Vec2, reach float32) p.Vec2 {
	pos := h.Position
	for travel := float32(0); travel < reach; {
		step := min(float32(.12), reach-travel)
		want := pos.Add(d.Mul(step))
		next := w.moveHero(pos, d.Mul(step))
		if next.Distance(want) > .0001 || !w.Dungeon.LineClear(pos, next) {
			break
		}
		if room := w.Dungeon.Room(w.Dungeon.FindRoom(next)); room != nil && room.State == dungeon.RoomIdle && !w.clearOfDoors(pos, room) && w.clearOfDoors(next, room) {
			return next
		}
		pos = next
		travel += step
	}
	return pos
}

func guardian46aCast(w *World, h *Player, id p.SkillID, d, pt p.Vec2, a config.Ability) {
	pos := h.Position
	z := zone{Area: p.Area{Skill: id, Owner: h.ID, CastTick: w.Tick, Center: pos, Direction: d, Radius: a.Radius, Until: w.Time + .55}, owner: h.ID}
	z.guardian46 = &guardian46State{a: a}
	switch id {
	case p.ShieldBash:
		list := w.guardian46aTargets(h, pos, d, a.Radius, .28, true)
		for _, e := range list[:min(len(list), a.Count)] {
			z.Path = append(z.Path, e.Position)
			damage := a.Damage
			if e.AttackPending && !e.immovable() {
				damage += a.BonusDamage
				z.StrongFinal = true
			}
			if w.knightParry(e, h.Position.Sub(e.Position), damage) {
				continue
			}
			w.dealDirectionalHit(e, damage, h.ID, id, h, pos.Sub(e.Position), false)
			if e.Dead || e.immovable() {
				continue
			}
			e.interrupt(w.Tick)
			e.State = "stunned"
			e.StateLeft = max(e.StateLeft, a.Stun)
			if a.ProjectileSpeed > 0 {
				e.Position = w.moveEnemy(e, d.Mul(a.ProjectileSpeed))
			}
		}
	case p.IronStep:
		end := w.guardian46aRush(h, d, a.Radius)
		distance := end.Distance(pos)
		z.Path = []p.Vec2{end}
		z.Radius = distance
		for _, e := range w.guardian46aTargets(h, pos, d, distance, .72, false) {
			z.Path = append(z.Path, e.Position)
			w.skillDamage(e, a.Damage, h.ID, id)
		}
		h.Position = end
		h.RoomID = w.Dungeon.FindRoom(end)
		w.collectCryptKeyAlong(h, []p.Vec2{pos, end})
		if len(z.Path) > 1 && a.Duration > 0 {
			h.HasteUntil = max(h.HasteUntil, w.Time+a.Duration)
		}
		z.StrongFinal = a.Legendary
		z.nextVolley = w.Tick + 6
		z.remaining = 2
		z.Until = w.Time + .68
	case p.Riposte:
		z.Until = w.Time + a.Duration
		z.remaining = a.Count
		z.VolleyCount = a.Count
	case p.ChainGrasp:
		list := w.guardian46aTargets(h, pos, d, a.Radius, 1, false)
		for _, e := range list[:min(len(list), a.Count)] {
			z.guardian46.hooks = append(z.guardian46.hooks, guardian46Hook{target: e.ID})
			// Path pairs contain the current point of contact and the live reel tip.
			z.Path = append(z.Path, e.Position, e.Position)
		}
		z.Until = w.Time + .63
	case p.Earthsplitter:
		reach := w.Dungeon.GroundReach(w.Dungeon.FindRoom(pos), pos, d, 1.15+1.85*float32(a.Count-1))
		for i := 0; i < a.Count; i++ {
			r := 1.15 + 1.85*float32(i)
			if r > reach+.02 {
				if len(z.Path) == 0 && reach >= .7 {
					z.Path = append(z.Path, pos.Add(d.Mul(reach)))
				}
				break
			}
			z.Path = append(z.Path, pos.Add(d.Mul(r)))
		}
		if len(z.Path) == 0 {
			return
		}
		z.StrongFinal = a.Legendary
		z.remaining = len(z.Path)
		z.guardian46.hit = make(map[p.EntityID]bool)
		if a.Legendary {
			z.remaining *= 2
		}
		z.nextVolley = w.Tick + config.EruptionDelay(0)
		z.VolleyCount = z.remaining
		z.Until = w.Time + float32(config.EruptionDelay(z.remaining-1))/p.TickRate + .43
	case p.LastBastion:
		z.Until = w.Time + a.Duration
		z.remaining = a.Count
		z.VolleyCount = a.Count
	}
	w.Areas = append(w.Areas, z)
}

// 4 ticks to launch, then a short ease-in/ease-out reel. Neither the damage
// nor displacement happens before the hook reaches the original target.
func (w *World) guardian46aReel(z *zone) {
	st := z.guardian46
	if st == nil || w.Tick <= z.CastTick || st.lastTick == w.Tick {
		return
	}
	age := w.Tick - z.CastTick
	if age > 10 {
		return
	}
	st.lastTick = w.Tick
	smooth := func(t float32) float32 { t = max(0, min(1, t)); return t * t * (3 - 2*t) }
	for i := range st.hooks {
		hook := &st.hooks[i]
		e := w.Enemies[hook.target]
		if e == nil || !e.targetable() || !w.Dungeon.LineClear(z.Center, e.Position) {
			hook.attached = false
			continue
		}
		// Hits follow the indicated lane, not a fleeing target through a wall
		// or across the room. Losing line of sight cannot arm an old hook.
		if age <= 4 {
			rel := e.Position.Sub(z.Center)
			if rel.Dot(z.Direction) < 0 || rel.Dot(z.Direction) > z.Radius+e.Radius || math.Abs(float64(rel.Dot(z.Direction.Perp()))) > float64(1+e.Radius) {
				continue
			}
			z.Path[2*i], z.Path[2*i+1] = e.Position, e.Position
			if age != 4 {
				continue
			}
			damage := st.a.Damage
			if e.anchored() {
				damage += st.a.BonusDamage
				z.StrongFinal = true
			}
			w.dealDirectionalHit(e, damage, z.owner, z.Skill, w.contributor(z.owner), z.Center.Sub(e.Position), false)
			if e.Dead || e.immovable() {
				continue
			}
			e.interrupt(w.Tick)
			hook.limit = min(float32(4.5), max(float32(0), rel.Length()-e.Radius-config.PlayerRadius-.13))
			hook.attached = true
		}
		if !hook.attached || e.immovable() {
			continue
		}
		if age > 4 {
			// Only the reel's distance delta is applied. AI pushes, wall
			// collision and other players' effects never cause a teleport.
			fac := smooth(float32(age-4)/6) - smooth(float32(age-5)/6)
			delta := z.Center.Sub(e.Position)
			step := min(hook.limit*fac, max(float32(0), delta.Length()-e.Radius-config.PlayerRadius-.13))
			e.Position = w.moveEnemy(e, delta.Normalize().Mul(step))
		}
		z.Path[2*i+1] = e.Position
		if age < 10 {
			e.RootUntil = max(e.RootUntil, w.Time+config.FixedDelta)
		} else {
			if z.Path[2*i].Distance(e.Position) >= 2 {
				w.skillDamage(e, st.a.BonusDamage, z.owner, z.Skill)
				z.StrongFinal = true
			}
			if !e.Dead && st.a.RootDuration > 0 {
				e.RootUntil = max(e.RootUntil, w.Time+st.a.RootDuration)
			}
		}
	}
}

func guardian46aTick(w *World, z *zone, dt float32) bool {
	if w.Time >= z.Until {
		return false
	}
	h := w.Players[z.owner]
	if h == nil || h.Dead || z.guardian46 == nil {
		return false
	}
	a := z.guardian46.a
	switch z.Skill {
	case p.ChainGrasp:
		w.guardian46aReel(z)
	case p.IronStep:
		if z.remaining == 2 && w.Tick >= z.nextVolley {
			z.remaining--
			if a.Legendary {
				end := z.Path[0]
				for _, e := range w.Enemies {
					if e.targetable() && e.Position.Distance(end) <= 1.75+e.Radius && w.Dungeon.LineClear(end, e.Position) {
						w.skillDamage(e, a.SplashDamage, z.owner, z.Skill)
					}
				}
			}
		}
		if z.remaining == 1 && w.Tick >= z.CastTick+config.IronEchoTicks {
			z.remaining = 0
			for _, e := range w.guardian46aTargets(h, z.Center, z.Direction, z.Radius, .72, false) {
				w.skillDamage(e, a.LastDamage, z.owner, z.Skill)
			}
		}
	case p.Riposte:
		if !z.StrongFinal {
			z.Center = h.Position
		}
	case p.Earthsplitter:
		if z.remaining > 0 && w.Tick >= z.nextVolley {
			index := z.VolleyCount - z.remaining
			damage := a.Damage
			if index >= len(z.Path) {
				if index == len(z.Path) {
					clear(z.guardian46.hit)
				}
				index = 2*len(z.Path) - 1 - index
				damage = a.LastDamage
			} else if index == len(z.Path)-1 {
				damage += a.BonusDamage
			}
			center := z.Path[index]
			z.remaining--
			z.nextVolley = z.CastTick + config.EruptionDelay(z.VolleyCount-z.remaining)
			for _, e := range w.Enemies {
				if !e.targetable() || e.Position.Distance(center) > z.Radius+e.Radius || !w.Dungeon.LineClear(center, e.Position) || !w.Dungeon.LineClear(z.Center, e.Position) {
					continue
				}
				hit := damage
				if z.guardian46.hit[e.ID] {
					hit *= .5
				}
				z.guardian46.hit[e.ID] = true
				w.skillDamage(e, hit, z.owner, z.Skill)
				if a.SlowDuration > 0 && !e.Dead && !e.immovable() {
					e.SlowUntil = max(e.SlowUntil, w.Time+a.SlowDuration)
				}
			}
		}
	}
	return true
}

// Only the first applicable ward reacts to a hit. Consume the use before
// retaliation (a foe's death can synchronously trigger another damage event).
func (w *World) guardian46aGuard(h *Player, damage float32, incoming p.Vec2) float32 {
	if damage <= 0 || h.Owner != 0 || h.Decoy {
		return damage
	}
	for i := range w.Areas {
		z := &w.Areas[i]
		if z.Skill != p.Riposte || z.owner != h.ID || z.remaining <= 0 || z.Until <= w.Time || incoming == (p.Vec2{}) || incoming.Normalize().Dot(z.Direction) > -.30 {
			continue
		}
		count := z.remaining
		perfect := w.Tick-z.CastTick < config.PerfectParryTicks
		z.remaining = 0
		z.StrongFinal = true
		z.Center = h.Position
		z.CastTick = w.Tick
		z.Until = w.Time + .42
		a := z.guardian46.a
		reduction, refund, base := a.DamagePercent*.01, a.Refund, a.Damage
		if perfect {
			reduction = 1
			base += a.BonusDamage
			z.VolleyCount = 0
		}
		foes := w.guardian46aTargets(h, h.Position, z.Direction, z.Radius, .16, true)
		foes = foes[:min(count, len(foes))]
		for _, e := range foes {
			z.Path = append(z.Path, e.Position)
		}
		h.Resources.Mana = min(h.Resources.MaxMana, h.Resources.Mana+refund)
		for _, e := range foes {
			w.dealDirectionalHit(e, base, h.ID, z.Skill, h, h.Position.Sub(e.Position), false)
		}
		h.credit(z.Skill, p.SkillStats{Blocked: damage * reduction})
		return damage * (1 - reduction)
	}
	for i := range w.Areas {
		z := &w.Areas[i]
		if z.Skill != p.LastBastion || z.remaining <= 0 || z.Until <= w.Time || !w.insideArea(z.Area, h.Position) {
			continue
		}
		caster := w.Players[z.owner]
		if caster == nil || caster.Dead {
			continue
		}
		z.remaining--
		z.VolleyCount = z.remaining
		a := z.guardian46.a
		caster.credit(z.Skill, p.SkillStats{Blocked: min(damage, a.TemporaryHP)})
		damage = max(0, damage-a.TemporaryHP)
		z.CastTick = w.Tick
		z.Path = []p.Vec2{h.Position}
		dmg := a.BonusDamage
		if z.remaining == 0 {
			z.StrongFinal = true
			z.Until = w.Time + .58
			dmg += a.Damage
		}
		area, heal := z.Area, a.Healing
		for _, e := range w.Enemies {
			if e.targetable() && w.insideArea(area, e.Position) {
				w.skillDamage(e, dmg, caster.ID, z.Skill)
			}
		}
		if area.StrongFinal && heal > 0 {
			for _, ally := range w.Players {
				if !ally.Dead && !ally.Decoy && ally.Owner == 0 && w.insideArea(area, ally.Position) {
					w.restoreHP(caster, ally, heal, z.Skill)
				}
			}
		}
		return damage
	}
	return damage
}
