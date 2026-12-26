package simulation

import (
	"math"
	"sort"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// A fast committed attack has no steering. Actual velocity is reported for
// the rig, and the same recorded root endpoints are used by contact tests.
func (w *World) updateSpear(e *Enemy, h *Player, dt float32) {
	e.spearMoveFrom, e.spearMoveTick = e.Position, w.Tick
	e.Velocity = p.Vec2{}
	wind, n := config.SpearTiming(e.State)
	age := int(w.Tick - e.PhaseTick)
	if n > 0 {
		if age < wind+n {
			if age >= wind && e.RootUntil <= w.Time {
				step := config.SpearAdvance(e.State, float32(age)) - config.SpearAdvance(e.State, float32(age-1))
				if e.SlowUntil > w.Time {
					step *= .5
				}
				w.spearStep(e, e.StrikeDirection.Mul(step), dt)
			}
			e.Aim = e.Position.Add(e.StrikeDirection)
			return
		}
		e.spearLast, e.spearRecoverTick = e.State, w.Tick
		e.AttackCooldown = float32(config.SpearRecovery(e.State)) / p.TickRate
		e.State = "recover"
		e.spearHit = nil
		e.Aim = e.Position.Add(e.StrikeDirection)
		return
	}

	if e.State == "recover" {
		recoverAge := w.Tick - e.spearRecoverTick
		if recoverAge <= config.SpearRecoveryHold {
			// Real stationary opening after the committed blow, never an
			// immediate evasive retreat right out of the follow-through.
			e.Aim = e.Position.Add(e.StrikeDirection)
			return
		}
		if e.spearLast == "sweep" && recoverAge <= config.SpearRecoveryHold+config.SpearBackstepTicks {
			e.Aim = e.Position.Add(e.StrikeDirection)
			if e.RootUntil <= w.Time {
				step := float32(config.SpearBackstepDistance) / config.SpearBackstepTicks
				if e.SlowUntil > w.Time {
					step *= .5
				}
				w.spearStep(e, e.StrikeDirection.Mul(-step), dt)
				e.Aim = e.Position.Add(e.StrikeDirection)
			}
			return
		}
		if e.AttackCooldown <= 0 {
			e.State = "move"
		}
	}

	delta := h.Position.Sub(e.Position)
	d, direction := delta.Length(), delta.Normalize()
	if direction == (p.Vec2{}) {
		direction = e.StrikeDirection
		if direction == (p.Vec2{}) {
			direction = p.Vec2{Y: 1}
		}
	}
	e.Aim = h.Position
	mate, busy := w.spearPartner(e, h)
	mixedBusy := false
	if !busy && e.AttackCooldown <= 0 && d <= 4.2 {
		mixedBusy = w.meleeLaneBusy(e, h)
	}
	if !busy && !mixedBusy && e.AttackCooldown <= 0 && d <= 4.2 && w.spearRayClear(e.Position, h.Position) {
		state := ""
		strike := direction
		switch {
		case d < 1.6:
			state = "sweep"
		case d >= 2.6 && d <= 3.7 && h.Velocity.Dot(direction) < -1.6:
			state = "brace"
		case d <= 2.8:
			state = "thrust"
		default:
			state = "spear_lunge"
		}
		if (state == "thrust" || state == "spear_lunge") && crossing(e, h) {
			// A planted attack into the route, not a homing javelin.
			// Use a short poke only if its actual geometry can reach.
			point := w.lanePoint(h, .38)
			if state == "spear_lunge" || point.Distance(e.Position) > 2.95 {
				state, point = "spear_lunge", w.lanePoint(h, .57)
			}
			if point.Distance(e.Position) > 4.5 || !w.spearRayClear(e.Position, point) {
				state = "" // reposition; a fake lunge here couldn't connect.
			} else if along := point.Sub(e.Position); along.Dot(direction) > .3 {
				strike = along.Normalize()
			}
		}
		if state != "" {
			e.State, e.PhaseTick, e.StrikeDirection = state, w.Tick, strike
			e.spearHit = make(map[*Player]bool)
			e.spearTarget = h
			e.Aim = e.Position.Add(strike)
			return
		}
	}

	// Control the reach, rather than stand still under a shield or run
	// straight back forever. During a partner's commitment, try to reach
	// a different bearing on the hero. An available spear attacks instead
	// of endlessly circling; slow/recovering spears remain approachable.
	side := direction.Perp()
	if (uint64(e.ID)+w.Tick/90)%2 != 0 {
		side = side.Mul(-1)
	}
	move := direction
	if busy && mate != nil && d < 6.5 {
		bearing := mate.Position.Sub(h.Position).Normalize()
		own := e.Position.Sub(h.Position).Normalize()
		if bearing == (p.Vec2{}) {
			bearing = direction.Mul(-1)
		}
		if e.spearFlankMate != mate.ID {
			e.spearFlankMate = mate.ID
			cross := bearing.X*own.Y - bearing.Y*own.X
			e.spearFlankSide = 1
			if cross < -.03 || (absSpear(cross) <= .03 && e.ID < mate.ID) {
				e.spearFlankSide = -1
			}
		}
		goal := h.Position.Add(combat.Rotate(bearing, e.spearFlankSide*1.24).Mul(2.7))
		desired := goal.Sub(e.Position)
		if desired.Length() > .35 {
			move = desired.Normalize()
		} else {
			move = own.Perp().Mul(e.spearFlankSide)
		}
	} else {
		e.spearFlankMate = 0
		if d >= 2.7 && h.Velocity.Length() > 2.4 {
			// Let a melee partner press from behind; hold the floor
			// ahead instead of joining its tail. If alone, cut a
			// shallower corner. The arm is still aimed only once.
			lead := float32(.73)
			if m := w.formationMate(e, h); m != nil && m.Kind != p.Spearman {
				lead = 1.0
			}
			move = w.lanePoint(h, lead).Sub(e.Position).Normalize()
		} else if d < 3.1 {
			// Travel tangentially while waiting for the next thrust; no
			// perpetual kiting unless the explicit post-sweep step occurs.
			move = side.Add(direction.Mul(.22)).Normalize()
		}
	}
	if mate != nil {
		gap := e.Position.Sub(mate.Position)
		if gap.Length() < 1.45 {
			away := gap.Normalize()
			if away == (p.Vec2{}) {
				away = side
			}
			move = move.Add(away.Mul(.85)).Normalize()
		}
	}
	if e.State != "recover" {
		e.State = "move"
	}
	if e.RootUntil > w.Time {
		return
	}
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	// Try the chosen direction first and slide around real obstacles.
	// A narrow passage may have no flanking route; it still has a direct
	// approach, and its attackers stay staggered.
	w.spearNavigate(e, move, direction, speed*dt, dt)
}

func (w *World) spearStep(e *Enemy, delta p.Vec2, dt float32) {
	if dt <= 0 || delta.Length() < .0001 {
		return
	}
	old := e.Position
	// A committed drive can stop at a wall, but never slides sideways
	// to find a different attack lane after the visible aim has locked.
	steps := max(1, int(math.Ceil(float64(delta.Length()/.06))))
	for i := 1; i <= steps; i++ {
		at := old.Add(delta.Mul(float32(i) / float32(steps)))
		if !w.Dungeon.CanOccupy(at, e.Radius) {
			break
		}
		e.Position = at
	}
	e.Velocity = e.Position.Sub(old).Mul(1 / dt)
}

func (w *World) spearNavigate(e *Enemy, desired, forward p.Vec2, step, dt float32) {
	if step <= 0 || dt <= 0 || desired == (p.Vec2{}) {
		return
	}
	old := e.Position
	best := old
	bestScore := float32(-1e9)
	for _, dir := range []p.Vec2{desired, combat.Rotate(desired, .5), combat.Rotate(desired, -.5), combat.Rotate(desired, 1), combat.Rotate(desired, -1), forward} {
		next := w.moveEnemy(e, dir.Mul(step))
		actual := next.Sub(old)
		if actual.Length() < step*.1 {
			continue
		}
		score := actual.Dot(desired) + .18*actual.Dot(forward) + .12*actual.Length()
		if score > bestScore {
			bestScore, best = score, next
		}
	}
	e.Position = best
	e.Velocity = best.Sub(old).Mul(1 / dt)
}

// Pair coordination is local to the same target, not a global lock on
// every spearman in the room. One active lane at a time, with a small
// committed recovery gap before its flank partner can take over.
func (w *World) spearPartner(e *Enemy, h *Player) (*Enemy, bool) {
	var nearest, busy *Enemy
	for _, m := range w.Enemies {
		if m == e || m.Dead || m.Kind != p.Spearman || m.RoomID != e.RoomID || m.Position.Distance(e.Position) > 8 {
			continue
		}
		if nearest == nil || m.Position.Distance(e.Position) < nearest.Position.Distance(e.Position) || (m.Position.Distance(e.Position) == nearest.Position.Distance(e.Position) && m.ID < nearest.ID) {
			nearest = m
		}
		_, n := config.SpearTiming(m.State)
		if n > 0 || m.State == "recover" && w.Tick-m.spearRecoverTick < config.SpearPairGap {
			if m.spearTarget != nil && m.spearTarget != h || m.spearTarget == nil && m.TargetID != 0 && m.TargetID != h.ID {
				continue
			}
			if busy == nil || m.Position.Distance(e.Position) < busy.Position.Distance(e.Position) || (m.Position.Distance(e.Position) == busy.Position.Distance(e.Position) && m.ID < busy.ID) {
				busy = m
			}
		}
	}
	if busy != nil {
		return busy, true
	}
	return nearest, false
}

// Keep open passages valid for ordinary enemies, while precisely clipping
// thin props and closed doors in addition to the navigation floor sample.
func (w *World) spearRayClear(a, b p.Vec2) bool {
	if !w.Dungeon.LineClear(a, b) {
		return false
	}
	delta := b.Sub(a)
	length := delta.Length()
	if length < .001 {
		return true
	}
	room := w.Dungeon.Room(w.Dungeon.FindRoom(a))
	if room != nil && room.Bounds.Contains(b) {
		return w.Dungeon.GroundReach(room.ID, a, delta, length)+.0001 >= length
	}
	bounds := dungeon.Rect{Min: p.Vec2{X: min(a.X, b.X) - 1, Y: min(a.Y, b.Y) - 1}, Max: p.Vec2{X: max(a.X, b.X) + 1, Y: max(a.Y, b.Y) + 1}}
	floor := dungeon.Dungeon{Rooms: []*dungeon.Room{{ID: "spear-clear", Bounds: bounds}}, Props: w.Dungeon.Props, Doors: w.Dungeon.Doors}
	return floor.GroundReach("spear-clear", a, delta, length)+.0001 >= length
}

// Same-time collision of the actual finite visible blade and a moving hero.
// A Lipschitz rejection prunes impossible intervals; every accepted contact
// samples the shared weapon curve with both real root trajectories at the
// SAME fractional tick. No union of positions from different times.
func spearBladeContact(state string, dir, root0, root1, h0, h1 p.Vec2, age0, age1, radius float32, clear func(root, blade, hero p.Vec2) bool) (float32, p.Vec2, p.Vec2, bool) {
	lerp := func(a, b p.Vec2, t float32) p.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
	// The fastest shared tip is the sweep (1.65m ×2.44rad / 7 ticks <.58m/tick).
	speed := root0.Distance(root1) + h0.Distance(h1) + .65*absSpear(age1-age0)
	eval := func(t float32) (dist float32, root, blade, hero p.Vec2) {
		root, hero = lerp(root0, root1, t), lerp(h0, h1, t)
		tip := config.SpearTip(state, dir, age0+(age1-age0)*t)
		a, b := root.Add(config.SpearBladeBase(state, tip)), root.Add(tip)
		v := b.Sub(a)
		den := v.Dot(v)
		f := float32(0)
		if den > 1e-8 {
			f = min(1, max(0, hero.Sub(a).Dot(v)/den))
		}
		blade = a.Add(v.Mul(f))
		dist = hero.Distance(blade)
		return
	}
	check := func(t float32) (p.Vec2, p.Vec2, bool) {
		d, r, b, h := eval(t)
		return r, h, d <= radius && clear(r, b, h)
	}
	if root, h, ok := check(0); ok {
		return 0, root, h, true
	}
	if speed < 1e-6 {
		return 0, p.Vec2{}, p.Vec2{}, false
	}
	var search func(lo, hi float32, depth int) (float32, p.Vec2, p.Vec2, bool)
	search = func(lo, hi float32, depth int) (float32, p.Vec2, p.Vec2, bool) {
		mid := (lo + hi) * .5
		dist, _, _, _ := eval(mid)
		if dist > radius+speed*(hi-lo)*.5+.0001 {
			return 0, p.Vec2{}, p.Vec2{}, false
		}
		if depth >= 12 || speed*(hi-lo) <= .015 {
			if r, h, ok := check(mid); ok {
				return mid, r, h, true
			}
			if r, h, ok := check(hi); ok {
				return hi, r, h, true
			}
			return 0, p.Vec2{}, p.Vec2{}, false
		}
		if t, r, h, ok := search(lo, mid, depth+1); ok {
			return t, r, h, true
		}
		return search(mid, hi, depth+1)
	}
	return search(0, 1, 0)
}

func (w *World) resolveSpears(motion ...map[*Player]p.Vec2) {
	var before map[*Player]p.Vec2
	if len(motion) > 0 {
		before = motion[0]
	}
	var spears []*Enemy
	for _, e := range w.Enemies {
		if e.Kind != p.Spearman || e.Dead {
			continue
		}
		// Body separation may have moved the root past its AI step. Use
		// the actual resulting locomotion in the rendered skeleton.
		if e.spearMoveTick == w.Tick && e.State != "stunned" && e.RootUntil <= w.Time {
			e.Velocity = e.Position.Sub(e.spearMoveFrom).Mul(p.TickRate)
		}
		if e.spearHit != nil {
			spears = append(spears, e)
		}
	}
	sort.Slice(spears, func(i, j int) bool { return spears[i].ID < spears[j].ID })
	for _, e := range spears {
		wind, n := config.SpearTiming(e.State)
		age := int(w.Tick - e.PhaseTick)
		if n > 0 {
			e.Aim = e.Position.Add(e.StrikeDirection)
		}
		if n == 0 || age < wind || age >= wind+n {
			continue
		}
		root0 := e.Position
		if e.spearMoveTick == w.Tick && age > wind {
			root0 = e.spearMoveFrom
		}
		age0 := float32(max(wind, age-1))
		for _, h := range w.targets() {
			if h.Dead || e.spearHit[h] {
				continue
			}
			// Brace is an anti-charge threat, not a passive damaging wall.
			if e.State == "brace" && (h.Velocity.Dot(e.StrikeDirection) >= -.35 || h.Position.Sub(e.Position).Dot(e.StrikeDirection) < 1.4) {
				continue
			}
			from := h.Position
			if at, ok := before[h]; ok && age > wind {
				from = at
			}
			if min(h.Position.Distance(e.Position), from.Distance(root0)) > 4.5+root0.Distance(e.Position)+from.Distance(h.Position) {
				continue
			}
			t, root, hero, ok := spearBladeContact(e.State, e.StrikeDirection, root0, e.Position, from, h.Position, age0, float32(age), config.SpearWidth+config.PlayerRadius, func(root, blade, hero p.Vec2) bool {
				return w.spearRayClear(root, blade) && w.spearRayClear(blade, hero)
			})
			if !ok {
				continue
			}
			// A dash consumes this physical crossing too. No repeat hits upon
			// expiration of its brief invulnerability inside the same attack.
			e.spearHit[h] = true
			if h.InvulnerableUntil > w.Time {
				continue
			}
			first := len(w.HitEffects)
			incoming := hero.Sub(root)
			if incoming == (p.Vec2{}) {
				incoming = e.StrikeDirection
			}
			w.enemyHitAlong(e.ID, h, e.Damage, incoming)
			lead := 1 - t
			if age == wind {
				lead = 0
			}
			for i := first; i < len(w.HitEffects); i++ {
				if w.HitEffects[i].TargetID == h.ID {
					w.HitEffects[i].Boss = true
					w.HitEffects[i].BossLead = lead
					w.HitEffects[i].Position = hero
				}
			}
		}
	}
}

func absSpear(x float32) float32 { return float32(math.Abs(float64(x))) }
