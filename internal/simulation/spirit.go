package simulation

import (
	"math"
	"sort"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func (e *Enemy) targetable() bool {
	return !e.Dead && e.State != p.Emerging && !(e.Kind == p.Spirit && e.State == "veil")
}

// Even in the veil, slide along scenery and stay inside the arena.
// This also applies to knockback and crowd separation at open doors.
func (w *World) moveEnemy(e *Enemy, delta p.Vec2) p.Vec2 {
	if e.spiderFixed() {
		return e.Position
	}
	next := w.Dungeon.Move(e.Position, delta, e.Radius)
	if e.Kind == p.CaveSpider {
		r := w.Dungeon.Room(e.RoomID)
		if r == nil || !r.Bounds.Contains(next) {
			return e.Position
		}
	}
	if e.gargoyleSleeping {
		return e.Position
	}
	if e.Kind == p.Gargoyle {
		r := w.Dungeon.Room(e.RoomID)
		if r == nil || !w.gargoyleSite(r, next, e.Radius) {
			return e.Position
		}
	}
	if e.Kind == p.Spirit {
		r := w.Dungeon.Room(e.RoomID)
		// A lethal knockback must not displace the cold wave's origin.
		if e.Dead || r == nil || !r.Bounds.Contains(next) {
			return e.Position
		}
	}
	return next
}

func (w *World) updateSpirit(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	if w.Tick < e.SwarmReadyTick {
		return
	}
	e.Aim = h.Position
	offset := h.Position.Sub(e.Position)
	dir := offset.Normalize()
	if dir == (p.Vec2{}) {
		dir.Y = 1
	}
	side := dir.Perp()
	if (uint64(e.ID)+w.Tick/75)%2 == 1 {
		side = side.Mul(-1)
	}
	d := offset.Length()
	visible := w.Dungeon.LineClear(e.Position, h.Position)
	begin := func(state string, ticks uint64) {
		e.State, e.PhaseTick, e.ImpactTick = state, w.Tick, w.Tick+ticks
		e.StrikeDirection = dir
	}
	speed := config.Monsters[e.Kind].Speed
	switch {
	case e.State == "veil" || e.DodgeCooldown <= 0 && e.RootUntil <= w.Time:
		if e.State != "veil" {
			e.State, e.PhaseTick = "veil", w.Tick
			e.DodgeCooldown = 7
			if visible && h.Velocity.Length() > 1.4 && d > 2.2 {
				// Phase toward the forward shoulder of a moving hero. Lock
				// the vector on entry: changing course beats the cutoff.
				if side.Dot(h.Velocity) < 0 {
					side = side.Mul(-1)
				}
				e.StrikeDirection = side.Add(dir.Mul(min(.7, max(-.35, (d-3.5)*.24)))).Normalize()
				if w.flightEnd(e, e.StrikeDirection.Mul(2)).Distance(e.Position) < 1 {
					e.StrikeDirection = side.Mul(-1)
				}
			} else {
				e.StrikeDirection = side.Sub(dir.Mul(.45)).Normalize()
			}
		}
		dir = e.StrikeDirection
		speed *= 1.6
	case visible && d <= config.SpiritScreamRadius && e.StunCooldown <= 0 && !w.meleeLaneBusy(e, h):
		begin("scream", config.SpiritScreamWindup)
		e.StunCooldown = 9
		return
	case visible && d <= 1.55 && e.AttackCooldown <= 0:
		begin("touch", config.SpiritTouchWindup)
		e.AttackCooldown = 2
		return
	case visible && d <= 10 && d > 1.55 && e.AttackCooldown <= 0:
		begin("cast_orb", config.SpiritOrbWindup)
		e.AttackCooldown = 2.8
		return
	default:
		e.State = "drift"
		if visible {
			dir = side.Add(dir.Mul(max(-1, min(1, (d-3.6)*.55)))).Normalize()
		}
	}
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	w.advanceMelee(e, dir, speed, dt)
}

// End before player attacks and damage over time, even without a target.
// The path already fits the spirit. Avoid materializing on top of actors.
func (w *World) endSpiritVeils() {
	var ready []*Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.Spirit && e.State == "veil" && w.Tick >= e.PhaseTick+config.SpiritVeilTicks {
			ready = append(ready, e)
		}
	}
	if len(ready) == 0 {
		return
	}
	// Earlier IDs claim their space first, regardless of map iteration order.
	sort.Slice(ready, func(i, j int) bool { return ready[i].ID < ready[j].ID })
	targets := w.targets()
	for _, e := range ready {
		e.State, e.PhaseTick, e.SwarmReadyTick = "veil_end", w.Tick, w.Tick+config.SpiritVeilRecovery
		e.Velocity = p.Vec2{}
		free := func(q p.Vec2) bool {
			for _, other := range w.Enemies {
				if other != e && other.targetable() && other.Position.Distance(q) < e.Radius+other.Radius {
					return false
				}
			}
			for _, h := range targets {
				if !h.Dead && h.Position.Distance(q) < e.Radius+config.PlayerRadius {
					return false
				}
			}
			return true
		}
		if free(e.Position) {
			continue
		}
		for i := 0; i < 24; i++ {
			q := w.moveEnemy(e, combat.Rotate(p.Vec2{X: 1.1 + float32(i/12)}, float32(i)*math.Pi/6))
			if free(q) {
				e.Position = q
				break
			}
		}
	}
}

func (w *World) resolveSpirits() {
	for _, e := range w.Enemies {
		if e.Kind != p.Spirit {
			continue
		}
		if e.Dead {
			w.spiritCold(e)
			continue
		}
		if e.ImpactTick == 0 || w.Tick < e.ImpactTick {
			continue
		}
		switch e.State {
		case "scream":
			for _, h := range w.Players {
				if h.RoomID == e.RoomID && h.InvulnerableUntil <= w.Time && h.Position.Distance(e.Position) <= config.SpiritScreamRadius && w.Dungeon.LineClear(e.Position, h.Position) {
					w.applyCondition(h, p.Fear, e.ID, config.SpiritFearTicks)
				}
			}
		case "cast_orb", "touch":
			h := w.undeadTarget(e.TargetID)
			if h != nil && !h.Dead && w.Dungeon.LineClear(e.Position, h.Position) {
				if e.State == "cast_orb" {
					orb := w.spawnProjectile(p.SpiritOrb, e.ID, true, e.Position, e.StrikeDirection, 4.2, e.Damage, .23, 3)
					orb.guidedTarget, orb.Height = h, 1.1
				} else if h.InvulnerableUntil <= w.Time && h.Position.Distance(e.Position) <= 1.85 && h.Position.Sub(e.Position).Dot(e.StrikeDirection) >= 0 {
					w.enemyHit(e.ID, h, e.Damage)
					if h.Owner == 0 {
						w.applyCondition(h, p.Slow, e.ID, 60)
					}
				}
			}
		}
		// Preserve the actual contact pose for the return to idle.
		e.State, e.PhaseTick, e.ImpactTick, e.SwarmReadyTick = e.State+"_end", w.Tick, 0, w.Tick+config.SpiritRecovery
	}
}

func (w *World) guideSpiritOrb(orb *Projectile) {
	h := orb.guidedTarget
	if h == nil {
		return
	}
	// Follow the original target throughout flight. Breaking line of sight
	// permanently breaks the lock, so the orb cannot follow around corners.
	if h.Dead || (w.Players[h.ID] != h && w.Ghosts[h.ID] != h) || !w.Dungeon.LineClear(orb.Position, h.Position) {
		orb.guidedTarget = nil
		return
	}
	dir := h.Position.Sub(orb.Position)
	v := orb.Velocity
	angle := float32(math.Atan2(float64(v.X*dir.Y-v.Y*dir.X), float64(v.Dot(dir))))
	const turn = 120 * math.Pi / (180 * p.TickRate)
	orb.Velocity = combat.Rotate(v, max(-turn, min(turn, angle)))
}

// A single passing front. Both its strength and its visibility decay with distance.
func (w *World) spiritCold(e *Enemy) {
	age := w.Tick - e.PhaseTick
	if age > config.SpiritColdTicks {
		e.coldHit = nil
		return
	}
	t := float32(age) / config.SpiritColdTicks
	radius := config.SpiritColdRadius * t
	for _, h := range w.Players {
		if h.RoomID != e.RoomID || h.Dead || e.coldHit[h] {
			continue
		}
		d := h.Position.Distance(e.Position)
		if d > radius+config.PlayerRadius || d < radius-config.PlayerRadius || !w.Dungeon.LineClear(e.Position, h.Position) {
			continue
		}
		if e.coldHit == nil {
			e.coldHit = make(map[*Player]bool)
		}
		e.coldHit[h] = true
		if h.InvulnerableUntil <= w.Time {
			w.applyCondition(h, p.Slow, e.ID, 60-uint64(t*45))
		}
	}
}
