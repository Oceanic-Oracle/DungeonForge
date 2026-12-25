package simulation

import (
	"math"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Transient state stays with the world, not a connection. A reconnect keeps
// the existing *Player and therefore the same contact ledger.
type lichUnique struct {
	handHit, threadHit map[*Player]bool
	anchor             *Enemy
	arcFrom            p.Vec2 // vector from fixed anchor to caster at cast start
	arcAngle           float32
}

// One local clearance shape for the moving body (or cable width). Inflate
// round props exactly and rectangular props conservatively in their local
// axes. Shrink the room, so even an open doorway cannot extend an attack
// into a different encounter. GroundReach then tests the entire path, not
// just a few isolated points. Floor geometry itself is never modified.
func (w *World) lichUniqueFloor(radius float32) dungeon.Dungeon {
	original := w.Dungeon.Room(w.lich.boss.RoomID)
	if original == nil {
		return dungeon.Dungeon{}
	}
	room := *original
	margin := p.Vec2{X: radius, Y: radius}
	room.Bounds.Min = room.Bounds.Min.Add(margin)
	room.Bounds.Max = room.Bounds.Max.Sub(margin)
	floor := dungeon.Dungeon{Rooms: []*dungeon.Room{&room}, Doors: map[string]*dungeon.Door{}}
	for _, prop := range w.Dungeon.Props {
		closest := p.Vec2{X: max(original.Bounds.Min.X, min(original.Bounds.Max.X, prop.Position.X)), Y: max(original.Bounds.Min.Y, min(original.Bounds.Max.Y, prop.Position.Y))}
		if prop.Position.Distance(closest) > max(prop.Radius, prop.Half.Length())+radius {
			continue
		}
		if prop.Radius > 0 {
			prop.Radius += radius
		} else {
			prop.Half = prop.Half.Add(margin)
		}
		floor.Props = append(floor.Props, prop)
	}
	for _, door := range w.Dungeon.RoomDoors(original) {
		floor.Doors[door.ID] = door
	}
	return floor
}

func uniqueClearLength(floor *dungeon.Dungeon, from, dir p.Vec2, want float32) float32 {
	if len(floor.Rooms) == 0 || !floor.CanOccupy(from, 0) {
		return 0
	}
	return min(want, floor.GroundReach(floor.Rooms[0].ID, from, dir, want))
}
func uniqueClearLine(floor *dungeon.Dungeon, a, b p.Vec2) bool {
	delta := b.Sub(a)
	dist := delta.Length()
	if dist < .0001 {
		return floor.CanOccupy(a, 0)
	}
	return uniqueClearLength(floor, a, delta, dist)+.0001 >= dist && floor.CanOccupy(b, 0)
}

// Emerge behind the selected hero, not at a tracked/predicted contact
// point. At a wall, try other behind/side bearings and shorten the path.
// If a full-radius hand has no legitimate lane at all, skip the cast.
func (w *World) lichPlanHand(h *Player) (origin, target p.Vec2, ok bool) {
	l := w.lich
	floor := w.lichUniqueFloor(config.LichGraspRadius + .015)
	if len(floor.Rooms) == 0 {
		return origin, target, false
	}
	bounds := floor.Rooms[0].Bounds
	at := p.Vec2{X: max(bounds.Min.X+.015, min(bounds.Max.X-.015, h.Position.X)), Y: max(bounds.Min.Y+.015, min(bounds.Max.Y-.015, h.Position.Y))}
	toward := at.Sub(l.boss.Position).Normalize()
	if toward == (p.Vec2{}) {
		toward = l.Direction
	}
	if toward == (p.Vec2{}) {
		toward = p.Vec2{Y: 1}
	}
	// Near a column, move the planned crossing onto adjacent free ground.
	// The small search is only at cast start; the resulting origin and end
	// do not follow the hero or bend around later obstacles.
	best := float32(-1e9)
	for _, offset := range []p.Vec2{{}, toward.Mul(.5), toward.Mul(-.5), toward.Perp().Mul(.5), toward.Perp().Mul(-.5)} {
		crossing := at.Add(offset)
		if !floor.CanOccupy(crossing, 0) {
			continue
		}
		for _, yaw := range []float32{0, .45, -.45, .9, -.9, 1.35, -1.35, 1.57, -1.57} {
			away := combat.Rotate(toward, yaw)
			rear := uniqueClearLength(&floor, crossing, away, config.LichGraspBehind)
			forward := uniqueClearLength(&floor, crossing, away.Mul(-1), config.LichGraspFollow)
			if rear < 1.6 || forward < 1.5 || rear+forward < 4.2 {
				continue
			}
			a, b := crossing.Add(away.Mul(rear)), crossing.Sub(away.Mul(forward))
			if !uniqueClearLine(&floor, a, b) {
				continue
			}
			score := rear + forward - 1.6*float32(math.Abs(float64(yaw))) - 2*offset.Length() - crossing.Distance(h.Position)
			if score > best {
				best, origin, target, ok = score, a, b, true
			}
		}
	}
	return
}

// Keep the primary path through the selected player, but surround it with
// real parallel flanks whose body-sized lanes have independent legal paths.
// A 3.4m lateral separation leaves a real sidestep gap between two 1.5m
// contact envelopes. A wall may shorten or remove a flank, never fake one.
func (w *World) lichPlanHands(h *Player) []p.LichHandState {
	a, b, ok := w.lichPlanHand(h)
	if !ok {
		return nil
	}
	out := []p.LichHandState{{Origin: a, Target: b}}
	dir := b.Sub(a).Normalize()
	cross := a.Add(dir.Mul(min(a.Distance(b), max(0, h.Position.Sub(a).Dot(dir)))))
	floor := w.lichUniqueFloor(config.LichGraspRadius + .015)
	side := dir.Perp()
	if (uint64(w.seed)+w.Tick)%2 != 0 {
		side = side.Mul(-1)
	}
	want := config.LichGraspCount(w.lich.Phase)
	for _, sign := range []float32{1, -1} {
		if len(out) >= want {
			break
		}
		for _, separation := range []float32{config.LichGraspLaneSpacing, 3.8, 4.2} {
			point := cross.Add(side.Mul(separation * sign))
			if !floor.CanOccupy(point, 0) {
				continue
			}
			rear := uniqueClearLength(&floor, point, dir.Mul(-1), config.LichGraspBehind)
			forward := uniqueClearLength(&floor, point, dir, config.LichGraspFollow)
			if rear < 1.6 || forward < 1.5 || rear+forward < 4.2 {
				continue
			}
			origin, target := point.Sub(dir.Mul(rear)), point.Add(dir.Mul(forward))
			if !uniqueClearLine(&floor, origin, target) {
				continue
			}
			out = append(out, p.LichHandState{Origin: origin, Target: target})
			break
		}
	}
	return out
}

// Select a real stationary anchor and a sane lateral arc of the caster.
// Every candidate is evaluated once at cast start. There is no random
// mid-cast retarget, teleport, diagonal wall-crossing or summoning loop.
func (w *World) lichPlanThread(h *Player) (anchor, from p.Vec2, angle float32, ok bool) {
	l := w.lich
	boss := l.boss.Position
	bodyFloor := w.lichUniqueFloor(l.boss.Radius + .015)
	beamFloor := w.lichUniqueFloor(config.LichThreadHalfWidth + .01)
	if !bodyFloor.CanOccupy(boss, 0) || !beamFloor.CanOccupy(boss, 0) {
		return anchor, from, angle, false
	}
	best := float32(-1e9)
	for _, q := range w.lichGrid() {
		v := boss.Sub(q)
		radius := v.Length()
		heroOffset := h.Position.Sub(q)
		heroRange := heroOffset.Length()
		if radius < config.LichThreadMinRange || radius > config.LichThreadMaxRange || heroRange < 2.1 || heroRange > 8.5 || !w.lichFree(q, config.LichAnchorRadius, true) || w.lichOnCollapse(q, config.LichAnchorRadius) || !uniqueClearLine(&beamFloor, q, boss) {
			continue
		}
		bearing := float32(math.Atan2(float64(v.X*heroOffset.Y-v.Y*heroOffset.X), float64(v.Dot(heroOffset))))
		for _, sign := range []float32{-1, 1} {
			extent := float32(0)
			prev := boss
			for extent < config.LichThreadMaxArc {
				nextAngle := min(float32(config.LichThreadMaxArc), extent+.06)
				next := q.Add(combat.Rotate(v, nextAngle*sign))
				if !uniqueClearLine(&bodyFloor, prev, next) || !uniqueClearLine(&beamFloor, q, next) {
					break
				}
				extent, prev = nextAngle, next
			}
			if extent < config.LichThreadMinArc || radius*extent < 3 {
				continue
			}
			// Favor a fully visible sweep across the target's current bearing.
			// Position in the open, close enough to break the anchor with melee.
			crosses := bearing*sign >= -.1 && bearing*sign <= extent+.1 && heroRange <= radius+.4
			score := extent*3 - absDistance(radius, 6.5)*.8 - absDistance(heroRange, 4)*.5
			if crosses {
				score += 5
			}
			if score > best {
				best, anchor, from, angle, ok = score, q, v, extent*sign, true
			}
		}
	}
	return
}

func (w *World) lichBeginUnique(action p.LichAction, h *Player) bool {
	l := w.lich
	if l == nil || !w.lichTargetAlive(h) {
		return false
	}
	switch action {
	case p.LichGrasp:
		hands := w.lichPlanHands(h)
		if len(hands) == 0 {
			return false
		}
		w.lichCancelUnique()
		windup := config.LichGraspWindupTicks(l.Phase)
		l.set(action, w.Tick, windup+config.LichGraspTravel, h.Position, h)
		for i := range hands {
			hands[i].Start, hands[i].Release, hands[i].Finish, hands[i].End = w.Tick, w.Tick+windup, l.End, l.End+config.LichGraspFade
		}
		l.Hands = hands
		primary := hands[0]
		l.Hand = &primary
		l.unique.handHit = map[*Player]bool{}
		return true
	case p.LichThread:
		// Do not mix the separate breakable tether objective with the
		// phase-two crystal shield's own destruction requirement.
		if w.lichShield() {
			return false
		}
		pos, from, sweep, ok := w.lichPlanThread(h)
		if !ok {
			return false
		}
		w.lichCancelUnique()
		windup := config.LichThreadWindupTicks(l.Phase)
		l.set(action, w.Tick, windup+config.LichThreadTravel, h.Position, h)
		e := w.spawnEnemy(w.Dungeon.Room(l.boss.RoomID), dungeon.Spawn{Kind: p.LichAnchor, Position: pos})
		e.State = "anchor"
		e.Aim = l.boss.Position
		e.PhaseTick = w.Tick
		l.Thread = &p.LichThreadState{Anchor: e.ID, Position: pos, Start: w.Tick, Active: w.Tick + windup, End: l.End}
		l.unique.anchor, l.unique.arcFrom, l.unique.arcAngle = e, from, sweep
		l.unique.threadHit = map[*Player]bool{}
		return true
	}
	return false
}

func (w *World) lichAnchorAlive() bool {
	l := w.lich
	if l == nil || l.Thread == nil {
		return false
	}
	e := l.unique.anchor
	return e != nil && !e.Dead && e.HP > 0 && e.ID == l.Thread.Anchor && e.Position == l.Thread.Position && w.Enemies[e.ID] == e
}

func (w *World) lichClearThread() {
	l := w.lich
	if l == nil {
		return
	}
	if e := l.unique.anchor; e != nil && w.Enemies[e.ID] == e {
		delete(w.Enemies, e.ID)
	}
	l.Thread = nil
	l.unique.anchor = nil
	l.unique.threadHit = nil
	l.unique.arcFrom = p.Vec2{}
	l.unique.arcAngle = 0
	l.boss.Velocity = p.Vec2{}
}
func (w *World) lichCancelUnique() {
	l := w.lich
	if l == nil {
		return
	}
	w.lichClearThread()
	l.Hand = nil
	l.Hands = nil
	l.unique.handHit = nil
}
func (w *World) lichUniqueOwns(e *Enemy) bool {
	return w.lich != nil && e != nil && e == w.lich.unique.anchor
}
func (w *World) lichUniqueImpact(action p.LichAction) (uint64, bool) {
	switch action {
	case p.LichGrasp:
		return config.LichGraspRecover, true // harmless Hand echo persists for rendering
	case p.LichThread:
		w.lichClearThread()
		return config.LichThreadRecover, true
	}
	return config.LichThreadRecover, false
}

// Pure prediction used by ordinary projectiles before unique motion is
// committed. The art, damage, and projectile target share the same actual
// wall-clipped chord endpoint. If anything invalidates that chord or cable,
// the cast ends instead of teleporting the boss through a prop.
func (w *World) lichUniqueMotionNext() (p.Vec2, bool) {
	l := w.lich
	if l == nil || l.Action != p.LichThread || !w.lichAnchorAlive() {
		return p.Vec2{}, false
	}
	s := l.Thread
	if w.Tick < s.Active || w.Tick > s.End {
		return l.boss.Position, false
	}
	t := float32(w.Tick-s.Active) / float32(config.LichThreadTravel)
	next := s.Position.Add(combat.Rotate(l.unique.arcFrom, l.unique.arcAngle*min(float32(1), t)))
	// Keep pose continuity at release even if physics changed the last
	// windup position by an imperceptible amount; never snap a large gap.
	if next.Distance(l.boss.Position) > .65 {
		return l.boss.Position, false
	}
	body := w.lichUniqueFloor(l.boss.Radius + .015)
	beam := w.lichUniqueFloor(config.LichThreadHalfWidth + .01)
	if !uniqueClearLine(&body, l.boss.Position, next) {
		return l.boss.Position, false
	}
	for i := 0; i <= 4; i++ {
		point := l.boss.Position.Add(next.Sub(l.boss.Position).Mul(float32(i) / 4))
		if !uniqueClearLine(&beam, s.Position, point) {
			return l.boss.Position, false
		}
	}
	return next, true
}

func lichLerp(a, b p.Vec2, t float32) p.Vec2 { return a.Add(b.Sub(a).Mul(t)) }

func (w *World) lichTickHand(before map[*Player]p.Vec2) {
	l := w.lich
	s := l.Hand
	if s == nil {
		return
	}
	if w.Tick >= s.End {
		l.Hand, l.Hands, l.unique.handHit = nil, nil, nil
		return
	}
	if l.Action != p.LichGrasp || w.Tick < s.Release || w.Tick > s.Finish {
		return
	}
	l.Contact = s.Release
	// All lanes are advertised before release and share one contact ledger.
	// If a new obstacle appears beneath any locked lane, cancel the cast
	// rather than teleporting a hand or leaving invisible damage behind.
	hands := l.Hands
	if len(hands) == 0 {
		hands = []p.LichHandState{*s}
	}
	type laneStep struct{ a, b p.Vec2 }
	steps := make([]laneStep, 0, len(hands))
	floor := w.lichUniqueFloor(config.LichGraspRadius + .015)
	for i := range hands {
		a, b := config.LichHandPosition(&hands[i], float64(w.Tick)-1), config.LichHandPosition(&hands[i], float64(w.Tick))
		if !uniqueClearLine(&floor, a, b) {
			l.Hand, l.Hands, l.unique.handHit = nil, nil, nil
			l.recover(w.Tick, config.LichGraspRecover, false)
			return
		}
		steps = append(steps, laneStep{a, b})
	}
	radius := float32(config.LichGraspRadius) + config.PlayerRadius
	for _, h := range w.targets() {
		if !w.lichTargetAlive(h) || l.unique.handHit[h] {
			continue
		}
		from := h.Position
		if q, exists := before[h]; exists && w.Tick > s.Release {
			from = q
		}
		best := float32(2)
		var hitHero, hitHand, hitDirection p.Vec2
		for _, lane := range steps {
			enter, ok := movingCircleEntry(from, h.Position, lane.a, lane.b, radius)
			if !ok || enter >= best {
				continue
			}
			reverse, _ := movingCircleEntry(h.Position, from, lane.b, lane.a, radius)
			exit := max(enter, 1-reverse)
			for i := 0; i <= 8; i++ {
				t := enter + (exit-enter)*float32(i)/8
				if t >= best {
					break
				}
				hand, hero := lichLerp(lane.a, lane.b, t), lichLerp(from, h.Position, t)
				if hero.Distance(hand) > radius+.0001 || !w.lichRayClear(hand, hero) {
					continue
				}
				best, hitHero, hitHand, hitDirection = t, hero, hand, lane.b.Sub(lane.a)
				break
			}
		}
		if best > 1 {
			continue
		}
		// Earliest actual crossing from any lane consumes the entire cast
		// for this hero, including a protected dash; no stacked hand damage.
		l.unique.handHit[h] = true
		lead := 1 - best
		if w.Tick == s.Release {
			lead = 0
		}
		incoming := hitHero.Sub(hitHand)
		if incoming == (p.Vec2{}) {
			incoming = hitDirection
		}
		w.lichTimedHit(h, config.LichGraspDamage, hitHero, incoming, lead)
	}
}

// Closest point on the moving, finite beam at the SAME tick fraction as
// the hero. Recursive Lipschitz rejection tests only physically possible
// intervals and samples them at <=2cm of relative travel; a hit is accepted
// only at a real overlap. This catches a crossing between snapshots without
// extending the cable into the whole area swept by either actor.
func movingThreadContact(anchor, b0, b1, h0, h1 p.Vec2, radius float32, clear func(t float32, closest, hero p.Vec2) bool) (float32, p.Vec2, bool) {
	speed := b1.Distance(b0) + h1.Distance(h0)
	eval := func(t float32) (dist float32, closest, hero p.Vec2) {
		hero = lichLerp(h0, h1, t)
		delta := lichLerp(b0, b1, t).Sub(anchor)
		den := delta.Dot(delta)
		along := float32(0)
		if den > 1e-8 {
			along = max(0, min(1, hero.Sub(anchor).Dot(delta)/den))
		}
		closest = anchor.Add(delta.Mul(along))
		dist = hero.Distance(closest)
		return
	}
	check := func(t float32) (p.Vec2, bool) { d, p, h := eval(t); return p, d <= radius && clear(t, p, h) }
	if at, ok := check(0); ok {
		return 0, at, true
	}
	if speed < 1e-6 {
		return 0, p.Vec2{}, false
	}
	var search func(lo, hi float32, depth int) (float32, p.Vec2, bool)
	search = func(lo, hi float32, depth int) (float32, p.Vec2, bool) {
		mid := (lo + hi) * .5
		distance, _, _ := eval(mid)
		if distance > radius+speed*(hi-lo)*.5+.0001 {
			return 0, p.Vec2{}, false
		}
		if depth >= 12 || speed*(hi-lo) <= .02 {
			if at, ok := check(mid); ok {
				return mid, at, true
			}
			if at, ok := check(hi); ok {
				return hi, at, true
			}
			return 0, p.Vec2{}, false
		}
		if t, at, ok := search(lo, mid, depth+1); ok {
			return t, at, true
		}
		return search(mid, hi, depth+1)
	}
	return search(0, 1, 0)
}

func (w *World) lichTickThread(before map[*Player]p.Vec2) {
	l := w.lich
	s := l.Thread
	if s == nil {
		return
	}
	if l.Action != p.LichThread {
		w.lichClearThread()
		return
	}
	if !w.lichAnchorAlive() {
		w.lichClearThread()
		l.recover(w.Tick, config.LichThreadBreakRecover, false)
		return
	}
	if w.Tick < s.Active {
		return
	}
	old := l.boss.Position
	next, ok := w.lichUniqueMotionNext()
	if !ok {
		w.lichClearThread()
		l.recover(w.Tick, config.LichThreadBreakRecover, false)
		return
	}
	l.boss.Position = next
	l.boss.Velocity = next.Sub(old).Mul(p.TickRate)
	l.Contact = s.Active
	if w.lichTargetAlive(l.target) {
		l.boss.Aim = l.target.Position
		direction := l.target.Position.Sub(next).Normalize()
		if direction != (p.Vec2{}) {
			l.Direction = direction
		}
	} else {
		l.boss.Aim = next.Add(l.Direction)
	}
	l.unique.anchor.Aim = next
	beam := w.lichUniqueFloor(config.LichThreadHalfWidth + .01)
	radius := float32(config.LichThreadHalfWidth) + config.PlayerRadius
	for _, h := range w.targets() {
		if !w.lichTargetAlive(h) || l.unique.threadHit[h] {
			continue
		}
		from := h.Position
		if q, exists := before[h]; exists && w.Tick > s.Active {
			from = q
		}
		tau, nearest, ok := movingThreadContact(s.Position, old, next, from, h.Position, radius, func(t float32, closest, hero p.Vec2) bool {
			return uniqueClearLine(&beam, s.Position, lichLerp(old, next, t)) && w.lichRayClear(closest, hero)
		})
		if !ok {
			continue
		}
		l.unique.threadHit[h] = true
		hero := lichLerp(from, h.Position, tau)
		lead := 1 - tau
		if w.Tick == s.Active {
			lead = 0
		}
		incoming := hero.Sub(nearest)
		if incoming == (p.Vec2{}) {
			incoming = h.Position.Sub(s.Position)
		}
		w.lichTimedHit(h, config.LichThreadDamage, hero, incoming, lead)
	}
}
func (w *World) lichTickUnique(before map[*Player]p.Vec2) {
	if w.lich == nil || w.lich.boss.Dead {
		return
	}
	w.lichTickHand(before)
	w.lichTickThread(before)
}
