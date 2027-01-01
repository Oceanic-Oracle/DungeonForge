package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
)

// All destinations are fixed before the telegraph, not extrapolated by the client.
type caveSpider struct {
	pose                                  p.SpiderPose
	from, goal, entry, end, land, tangent p.Vec2
	ready, wallReady                      uint64
	silkNext                              bool
}

func (e *Enemy) spiderFixed() bool {
	if e.Kind != p.CaveSpider {
		return false
	}
	switch e.State {
	case p.SpiderLeap, p.SpiderClimb, p.SpiderTraverse, p.SpiderDescend:
		return true
	}
	return false
}
func (e *Enemy) spiderPose() *p.SpiderPose {
	var pose p.SpiderPose
	if e.spider != nil {
		pose = e.spider.pose
	}
	if e.Dead || e.State == "stunned" {
		pose.Grip, pose.Lift = 0, 0
	}
	return &pose
}
func spiderPhase(e *Enemy, state string, tick uint64) {
	e.State, e.PhaseTick = state, tick
	e.Velocity = p.Vec2{}
}
func spiderWallLift(u float32) float32          { return .64*u + .28*float32(math.Sin(math.Pi*float64(u))) }
func smoothSpider(u float32) float32            { u = max(0, min(1, u)); return u * u * (3 - 2*u) }
func spiderBlend(a, b p.Vec2, t float32) p.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
func (w *World) spiderClear(e *Enemy, a, b p.Vec2) bool {
	r := w.Dungeon.Room(e.RoomID)
	if r == nil || !r.Bounds.Contains(a) || !r.Bounds.Contains(b) || !w.Dungeon.LineClear(a, b) {
		return false
	}
	n := max(1, int(math.Ceil(float64(a.Distance(b))/.12)))
	for i := 0; i <= n; i++ {
		if !w.Dungeon.CanOccupy(spiderBlend(a, b, float32(i)/float32(n)), e.Radius) {
			return false
		}
	}
	return true
}
func (w *World) spiderToward(e *Enemy, to p.Vec2, step, dt float32) bool {
	d := to.Sub(e.Position)
	old := e.Position
	next := old.Add(d.Normalize().Mul(min(d.Length(), step)))
	if !w.spiderClear(e, old, next) {
		e.Velocity = p.Vec2{}
		return false
	}
	e.Position = next
	e.Velocity = next.Sub(old).Mul(1 / max(dt, .00001))
	return true
}

// Four inner surfaces, both tangent directions. Reserve margins at corners and
// door apertures for the entire leg span, not just the body's collision circle.
func (w *World) spiderWall(e *Enemy) bool {
	sp := e.spider
	room := w.Dungeon.Room(e.RoomID)
	bounds := room.Bounds
	best := float32(12)
	for _, n := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		wall := bounds.Center()
		if n.X > 0 {
			wall.X = bounds.Min.X
		} else if n.X < 0 {
			wall.X = bounds.Max.X
		} else if n.Y > 0 {
			wall.Y = bounds.Min.Y
		} else {
			wall.Y = bounds.Max.Y
		}
		half := (bounds.Max.X - bounds.Min.X) * .5
		if n.X != 0 {
			half = (bounds.Max.Y - bounds.Min.Y) * .5
		}
		if half < 3.6 {
			continue
		}
		for _, sign := range []float32{1, -1} {
			tan := n.Perp().Mul(sign)
			for _, offset := range []float32{0, -2.8, 2.8} {
				t := max(-half+1.55, min(half-1.55-3.0, e.Position.Sub(wall).Dot(tan)+offset))
				entry := wall.Add(n.Mul(.565)).Add(tan.Mul(t))
				end := entry.Add(tan.Mul(3))
				land := end.Add(n.Mul(1.75))
				distance := e.Position.Distance(entry)
				if distance >= best || !w.spiderClear(e, e.Position, entry) || !w.spiderClear(e, entry, end) || !w.spiderClear(e, end, land) {
					continue
				}
				doorway := false
				for _, id := range room.DoorIDs {
					door := w.Dungeon.Doors[id]
					if door == nil || math.Abs(float64(door.Position.Sub(wall).Dot(n))) > .8 {
						continue
					}
					x := door.Position.Sub(entry).Dot(tan)
					margin := door.Width*.5 + 1.05
					if x >= -margin && x <= 3+margin {
						doorway = true
						break
					}
				}
				if doorway {
					continue
				}
				best = distance
				sp.entry, sp.end, sp.land, sp.tangent, sp.pose.Normal = entry, end, land, tan, n
			}
		}
	}
	return best < 12
}
func (w *World) updateCaveSpider(e *Enemy, h *Player, dt float32) {
	if e.spider == nil {
		e.spider = &caveSpider{ready: w.Tick + 18, wallReady: w.Tick + 121}
	}
	sp := e.spider
	age := w.Tick - e.PhaseTick
	old := e.Position
	defer func() {
		if e.State != p.SpiderLeap {
			sp.pose.Gait += e.Position.Distance(old)
		}
	}()
	floor := func(state string) { sp.pose.Grip, sp.pose.Lift = 0, 0; spiderPhase(e, state, w.Tick) }
	if e.RootUntil > w.Time {
		if e.State != p.SpiderRest {
			floor(p.SpiderRest)
			sp.wallReady = w.Tick + 100
		}
		return
	}
	// A disconnected or downed target cannot leave an actor hanging mid-flight.
	switch e.State {
	case p.SpiderApproach:
		if age > 96 || !w.spiderToward(e, sp.entry, 5.1*dt, dt) {
			floor(p.SpiderRest)
			return
		}
		e.Aim = e.Position.Add(sp.entry.Sub(old).Normalize())
		if e.Position.Distance(sp.entry) < .035 {
			spiderPhase(e, p.SpiderClimb, w.Tick)
			e.Aim = e.Position.Add(sp.tangent)
		}
		return
	case p.SpiderClimb:
		u := smoothSpider(float32(age) / config.SpiderClimbTicks)
		sp.pose.Grip = u
		sp.pose.Lift = spiderWallLift(u)
		if age >= config.SpiderClimbTicks {
			spiderPhase(e, p.SpiderTraverse, w.Tick)
		}
		return
	case p.SpiderTraverse:
		u := min(1, float32(age)/config.SpiderTraverseTicks)
		to := spiderBlend(sp.entry, sp.end, u)
		if !w.spiderToward(e, to, .35, dt) {
			sp.from = e.Position
			sp.land = e.Position
			spiderPhase(e, p.SpiderDescend, w.Tick)
			return
		}
		e.Aim = e.Position.Add(sp.tangent)
		if age >= config.SpiderTraverseTicks {
			sp.from = e.Position
			spiderPhase(e, p.SpiderDescend, w.Tick)
		}
		return
	case p.SpiderDescend:
		u := smoothSpider(float32(age) / config.SpiderDescendTicks)
		w.spiderToward(e, spiderBlend(sp.from, sp.land, u), .4, dt)
		sp.pose.Lift = spiderWallLift(1 - u)
		sp.pose.Grip = 1 - u
		e.Aim = e.Position.Add(sp.tangent)
		if age >= config.SpiderDescendTicks {
			floor(p.SpiderRest)
		}
		return
	case p.SpiderRest, p.SpiderLand:
		limit := uint64(config.SpiderRestTicks)
		if e.State == p.SpiderLand {
			limit = config.SpiderLandingTicks
		}
		if age < limit {
			return
		}
		floor(p.SpiderCircle)
	case p.SpiderCrouch:
		if age >= config.SpiderCrouchTicks {
			sp.from = e.Position
			spiderPhase(e, p.SpiderLeap, w.Tick)
		}
		return
	case p.SpiderLeap:
		u := min(1, float32(age)/config.SpiderLeapTicks)
		// Recheck, since a door could close while airborne.
		clear := w.spiderToward(e, spiderBlend(sp.from, sp.goal, u), .65, dt)
		e.Aim = e.Position.Add(sp.goal.Sub(sp.from).Normalize())
		sp.pose.Lift = 3.45 * u * (1 - u)
		if !clear || u >= 1 {
			floor(p.SpiderLand)
			for _, hero := range w.targets() {
				if hero.RoomID == e.RoomID && !hero.Dead && hero.Position.Distance(e.Position) <= config.SpiderBiteReach && w.Dungeon.LineClear(e.Position, hero.Position) {
					w.enemyHit(e.ID, hero, e.Damage)
				}
			}
		}
		return
	case p.SpiderSpit:
		if age >= config.SpiderSpitTicks {
			delta := sp.goal.Sub(e.Position)
			origin := e.Position.Add(delta.Normalize().Mul(min(.53, delta.Length()*.50)))
			if !w.Dungeon.LineClear(e.Position, origin) {
				origin = e.Position
			}
			delta = sp.goal.Sub(origin)
			flight := max(.52, delta.Length()/8.3)
			wad := w.spawnProjectile(p.SilkWad, e.ID, true, origin, delta, delta.Length()/flight, 0, .18, flight)
			w.hasSpiderSilk = true
			wad.silkRoom, wad.NetFlight, wad.Height = e.RoomID, flight, .34
			floor(p.SpiderCircle)
			sp.ready = w.Tick + 41
		}
		return
	}
	sp.pose.Lift, sp.pose.Grip = 0, 0
	e.Velocity = p.Vec2{}
	if h == nil {
		return
	}
	dir := h.Position.Sub(e.Position)
	d := dir.Length()
	dir = dir.Normalize()
	if d < .01 {
		dir = p.Vec2{Y: 1}
	}
	e.Aim = e.Position.Add(dir)
	if w.Tick >= sp.wallReady {
		sp.wallReady = w.Tick + 222
		if w.spiderWall(e) {
			spiderPhase(e, p.SpiderApproach, w.Tick)
			return
		}
	}
	if w.Tick >= sp.ready {
		if (sp.silkNext || d > 4.2 && w.Tick >= sp.ready+30) && d < 8.5 && w.Dungeon.LineClear(e.Position, h.Position) {
			sp.goal = h.Position
			e.SwarmPoint = sp.goal
			sp.silkNext = false
			spiderPhase(e, p.SpiderSpit, w.Tick)
			return
		} else if !sp.silkNext && d <= 4.2 {
			goal := h.Position.Sub(dir.Mul(min(.55, d*.25)))
			if w.spiderClear(e, e.Position, goal) {
				sp.goal = goal
				e.SwarmPoint = goal
				sp.silkNext = true
				sp.ready = w.Tick + config.SpiderCrouchTicks + config.SpiderLeapTicks + config.SpiderLandingTicks + 6
				spiderPhase(e, p.SpiderCrouch, w.Tick)
				return
			}
		}
	}
	e.State = p.SpiderCircle
	sign := float32(1)
	if (uint64(e.ID)+w.Tick/97)%2 == 0 {
		sign = -1
	}
	chase := min(1, max(-.65, (d-2.85)*.7))
	speed := float32(config.Monsters[e.Kind].Speed)
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	if e.RoomID != w.curse.Room {
		switch w.Dungeon.Room(e.RoomID).GroundAt(old) {
		case dungeon.Cistern:
			speed *= .7
		case dungeon.Catacombs:
			speed *= .6
		}
	}
	for _, v := range []p.Vec2{dir.Mul(chase).Add(dir.Perp().Mul(sign * .72)), dir, dir.Perp().Mul(-sign)} {
		if w.spiderToward(e, old.Add(v.Normalize()), speed*dt, dt) {
			break
		}
	}
}
func (w *World) advanceSilk(o *Projectile, dt float32) {
	o.Life = max(0, o.Life-dt)
	if o.Kind == p.FloorWeb {
		if o.Life <= 0 {
			delete(w.Projectiles, o.ID)
		}
		return
	}
	u := 1 - o.Life/max(.001, o.NetFlight)
	next := o.SpawnPosition.Add(o.Velocity.Mul(o.NetFlight * u))
	if !w.Dungeon.LineClear(o.Position, next) || w.Dungeon.FindRoom(next) != o.silkRoom {
		delete(w.Projectiles, o.ID)
		return
	}
	o.Position = next
	o.Height = .34*(1-u) + .06*u + 2.35*u*(1-u)
	if o.Life <= 0 {
		o.SpawnPosition = o.Position // Never interpolate a newly observed floor patch from the mouth.
		o.Kind = p.FloorWeb
		o.Velocity = p.Vec2{}
		o.Height = .06
		o.Radius = config.SpiderWebRadius
		o.Life = config.SpiderWebSeconds
	}
}
func (w *World) inSpiderWeb(h *Player) bool {
	if !w.hasSpiderSilk {
		return false
	}
	for _, o := range w.Projectiles {
		if o.Kind == p.FloorWeb && o.Life > 0 && o.silkRoom == h.RoomID && o.Position.Distance(h.Position) <= o.Radius && w.Dungeon.LineClear(o.Position, h.Position) && (h.Position == o.Position || w.Dungeon.GroundReach(h.RoomID, o.Position, h.Position.Sub(o.Position), o.Radius)+.001 >= h.Position.Distance(o.Position)) {
			return true
		}
	}
	return false
}
