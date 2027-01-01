package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"sort"
)

func (w *World) updateGolem(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	if w.Tick < e.SwarmReadyTick {
		return
	}
	delta := h.Position.Sub(e.Position)
	e.Aim = h.Position
	d := delta.Length()
	// Do not attack through our own ribs. If a hero runs inside the fist arc
	// during recovery, yield half a step rather than pinning or hurting them
	// with an invisible centre hit. A wall/corner may require a sideways step.
	if d < 1.22 && e.RootUntil <= w.Time {
		away := delta.Normalize().Mul(-1)
		if away == (p.Vec2{}) {
			away = e.StrikeDirection.Mul(-1)
			if away == (p.Vec2{}) {
				away = p.Vec2{Y: -1}
			}
		}
		best := e.Position
		var heading p.Vec2
		speed := float32(1.95)
		if e.SlowUntil > w.Time {
			speed *= .5
		}
		for _, dir := range []p.Vec2{away, away.Add(away.Perp()).Normalize(), away.Sub(away.Perp()).Normalize(), away.Perp(), away.Perp().Mul(-1)} {
			next := w.moveEnemy(e, dir.Mul(speed*dt))
			if next.Distance(h.Position) > best.Distance(h.Position) {
				best, heading = next, dir
			}
		}
		if best != e.Position {
			e.State = "move"
			e.Position = best
			e.Velocity = heading.Mul(speed)
			return
		}
	}

	if d <= 2.02 && e.AttackCooldown <= 0 && w.Dungeon.LineClear(e.Position, h.Position) {
		e.StrikeDirection = delta.Normalize()
		if e.StrikeDirection == (p.Vec2{}) {
			e.StrikeDirection = p.Vec2{Y: 1}
		}
		e.Aim = e.Position.Add(e.StrikeDirection)
		e.State, e.PhaseTick, e.ImpactTick = config.GolemSweep, w.Tick, w.Tick+config.GolemSweepTicks
		if e.LungeReadyAt == 0 {
			e.LungeReadyAt = w.Time + 3.1
		} else if w.Time >= e.LungeReadyAt {
			e.State, e.ImpactTick = config.GolemSlam, w.Tick+config.GolemSlamTicks
			e.LungeReadyAt = w.Time + 6.6
		}
		e.golemHurt = nil
		return
	}
	e.State = "move"
	if d < 1.38 && w.Dungeon.LineClear(e.Position, h.Position) {
		return
	}
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	w.advanceMelee(e, delta.Normalize(), speed, dt)
}

func golemWorld(e *Enemy, local p.Vec2) p.Vec2 {
	f := e.StrikeDirection
	return e.Position.Add(p.Vec2{X: f.Y*local.X + f.X*local.Y, Y: -f.X*local.X + f.Y*local.Y})
}
func golemSegment(a, b, q p.Vec2) float32 {
	d := b.Sub(a)
	t := float32(0)
	if den := d.Dot(d); den > 0 {
		t = max(0, min(1, q.Sub(a).Dot(d)/den))
	}
	return a.Add(d.Mul(t)).Distance(q)
}
func (w *World) resolveGolems() {
	var active []*Enemy
	for _, e := range w.Enemies {
		if !e.Dead && e.Kind == p.BoneGolem && e.ImpactTick > 0 && (e.State == config.GolemSweep && w.Tick+config.GolemSweepContactTicks >= e.ImpactTick || w.Tick >= e.ImpactTick) {
			active = append(active, e)
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].ID < active[j].ID })
	for _, e := range active {
		var a, b p.Vec2
		damage, radius := e.Damage, float32(config.GolemKnuckle)
		switch e.State {
		case config.GolemSweep:
			u := float32(int64(w.Tick)-int64(e.ImpactTick)+config.GolemSweepContactTicks) / config.GolemSweepContactTicks
			a, b = golemWorld(e, config.GolemFist(u-1./config.GolemSweepContactTicks)), golemWorld(e, config.GolemFist(u))
		case config.GolemSlam:
			a, b = golemWorld(e, config.GolemSlamFist(-1)), golemWorld(e, config.GolemSlamFist(1))
			damage *= 1.44
			radius = .53
		default:
			continue
		}
		for _, h := range w.targets() {
			if e.Dead || h.Dead || h.RoomID != e.RoomID || h.InvulnerableUntil > w.Time || e.golemHurt[h] || !w.Dungeon.LineClear(e.Position, h.Position) || golemSegment(a, b, h.Position) > radius+config.PlayerRadius {
				continue
			}
			if e.golemHurt == nil {
				e.golemHurt = map[*Player]bool{}
			}
			e.golemHurt[h] = true
			w.enemyHitAlong(e.ID, h, damage, h.Position.Sub(e.Position).Normalize())
		}
		if !e.Dead && e.ImpactTick > 0 && w.Tick >= e.ImpactTick {
			e.State += "_end"
			e.ImpactTick, e.PhaseTick = 0, w.Tick
			e.SwarmReadyTick = w.Tick + config.GolemRecover
			e.AttackCooldown = 1.48
			e.golemHurt = nil
		}
	}
}

// No queues: a lethal hit sheds its armour but raises nobody. A blocked or
// capped socket crumbles once and cannot spring to life after a heal/rejoin.
func (w *World) splitGolem(e *Enemy) {
	for i, percent := range []float32{65, 30} {
		bit := uint8(1 << i)
		if e.golemBreaks&bit != 0 || e.HP*100 > e.MaxHP*percent {
			continue
		}
		e.golemBreaks |= bit
		if i == 0 {
			e.golemMantleTick = w.Tick
		} else {
			e.golemBreastTick = w.Tick
		}
		if e.HP <= 0 {
			continue
		}
		room := w.Dungeon.Room(e.RoomID)
		if room == nil {
			continue
		}
		if q, ok := w.golemRelease(e, room, i); ok {
			m := w.spawnEnemy(room, dungeon.Spawn{Kind: p.SkeletonWarrior, Position: q})
			m.golemShard = true
			m.State, m.PhaseTick = p.Emerging, w.Tick
		}
	}
}
func (w *World) golemRelease(e *Enemy, room *dungeon.Room, side int) (p.Vec2, bool) {
	alive := 0
	for _, m := range w.Enemies {
		if m.RoomID == room.ID && !m.Dead {
			alive++
		}
	}
	party := w.roomParty[room.ID]
	if party == 0 {
		party = w.expeditionSize()
	}
	if alive >= config.MazeWaveLimit(max(1, min(3, party))) {
		return p.Vec2{}, false
	}
	radius := config.Monsters[p.SkeletonWarrior].Radius
	for _, reach := range []float32{1.8, 2.4, 3.05} {
		for i := range 16 {
			a := float64((i+side*8)%16) * math.Pi / 8
			q := e.Position.Add(p.Vec2{X: float32(math.Cos(a)) * reach, Y: float32(math.Sin(a)) * reach})
			if w.Dungeon.FindRoom(q) != room.ID || !w.Dungeon.CanOccupy(q, radius+.10) || !w.Dungeon.LineClear(e.Position, q) {
				continue
			}
			free := true
			for _, m := range w.Enemies {
				if !m.Dead && m.RoomID == room.ID && m.Position.Distance(q) < m.Radius+radius+.14 {
					free = false
					break
				}
			}
			if !free {
				continue
			}
			for _, h := range w.targets() {
				if !h.Dead && h.RoomID == room.ID && h.Position.Distance(q) < config.PlayerRadius+radius+.22 {
					free = false
					break
				}
			}
			if !free {
				continue
			}
			for _, id := range room.DoorIDs {
				if d := w.Dungeon.Doors[id]; d != nil && d.Position.Distance(q) < d.Width*.5+radius+1 {
					free = false
					break
				}
			}
			if free {
				return q, true
			}
		}
	}
	return p.Vec2{}, false
}
