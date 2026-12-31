package simulation

import (
	"math"
	"math/rand/v2"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func (w *World) kingApproach() {
	k, e := w.king, w.king.boss
	e.TargetCooldown -= config.FixedDelta
	h := w.selectTarget(e)
	if h == nil {
		e.Velocity = p.Vec2{}
		return
	}
	delta := h.Position.Sub(e.Position)
	d := delta.Length()
	dir := delta.Normalize()
	if d < .001 {
		dir = k.Direction
		if dir == (p.Vec2{}) {
			dir = p.Vec2{Y: 1}
		}
	}
	if k.Phase == 2 {
		w.kingRunToward(dir, d)
		return
	}
	k.Direction = dir
	e.Aim = e.Position.Add(dir)
	closeEnough := d <= config.KingSweepRadius+config.KingStepReach
	coneReady := k.blows%3 == 2 || k.blows == 0 && !closeEnough
	if w.Tick >= k.End && (closeEnough || coneReady && d <= config.KingHewReach) && w.kingBladeClear(e.Position, h.Position) {
		// In close combat, two contrasting backhands precede a heavy floor cut.
		// At range use the floor cut, not a sword hit well beyond the model.
		if d <= config.KingSweepRadius+config.KingStepReach && k.blows%3 < 2 {
			if w.kingBashReady(d) {
				k.stepBudget = min(config.KingBashStepReach, max(float32(0), d-config.KingStopRange))
				k.Length = config.KingBashReach
				k.set(p.KingBash, w.Tick, config.KingBashTicks)
			} else {
				k.SwingSide = 1
				if k.cuts%2 != 0 {
					k.SwingSide = -1
				}
				k.cuts++
				k.stepBudget = min(config.KingStepReach, max(float32(0), d-config.KingStopRange))
				k.Length = config.KingSweepRadius
				k.set(p.Sweep, w.Tick, config.KingSweepTicks)
			}
		} else {
			k.Length = config.KingHewReach
			k.set(p.KingHew, w.Tick, config.KingHewTicks)
		}
		k.blows++
		return
	}
	if d > config.KingStopRange {
		w.kingStep(dir, min(float32(config.KingSpeed), (d-config.KingStopRange)/config.FixedDelta))
	} else {
		e.Velocity = p.Vec2{}
	}
}

// Replace the occasional eligible close cut with a free-hand strike.
// Preserve the heavy-cut slot, introduce it only after the opening attack,
// and require at least two other attacks between bashes. The RNG is local
// to this decision so it cannot change the layout or later dash sequence.
// A pity counter keeps unlucky long melee fights from never seeing it.
func (w *World) kingBashReady(gap float32) bool {
	k := w.king
	if k.blows < 1 || gap > config.KingBashTrigger || (k.bashes > 0 && k.blows-k.lastBash < 3) {
		return false
	}
	k.bashChoices++
	rng := rand.New(rand.NewPCG(uint64(w.seed)^0x48616d6d65724669, uint64(k.blows)+1))
	if k.bashChoices < 4 && rng.Float32() >= .38 {
		return false
	}
	k.lastBash, k.bashChoices = k.blows, 0
	k.bashes++
	return true
}

// Commit to the initial target bearing and gap. A sidestep therefore works;
// the boss cannot home into the victim or step across them mid-animation.
func (w *World) kingWindupStep() {
	k, e := w.king, w.king.boss
	ticks, speed := uint64(config.KingStepTicks), float32(config.KingStepSpeed)
	if k.Action == p.KingBash {
		ticks, speed = config.KingBashStepTicks, config.KingBashStepSpeed
	}
	if w.Tick-k.Start > ticks || k.stepBudget <= .001 {
		e.Velocity = p.Vec2{}
		return
	}
	from := e.Position
	w.kingStep(k.Direction, min(speed, k.stepBudget/config.FixedDelta))
	k.stepBudget = max(float32(0), k.stepBudget-e.Position.Distance(from))
}

// Report actual movement to the animated feet/hand, including wall contact.
func (w *World) kingStep(dir p.Vec2, speed float32) bool {
	e := w.king.boss
	e.Velocity = p.Vec2{}
	if w.Time < e.RootUntil {
		return false
	}
	if w.Time < e.SlowUntil {
		speed *= config.KingSlowFactor
	}
	from := e.Position
	next := w.Dungeon.Move(from, dir.Mul(speed*config.FixedDelta), e.Radius)
	if w.Dungeon.FindRoom(next) != e.RoomID || next.Distance(from) < .001 {
		return false
	}
	e.Position = next
	e.Velocity = next.Sub(from).Mul(1 / config.FixedDelta)
	return true
}

func (w *World) kingBladeClear(from, to p.Vec2) bool {
	delta := to.Sub(from)
	distance := delta.Length()
	return w.Dungeon.GroundReach(w.king.boss.RoomID, from, delta, distance) >= distance
}

// Label only hits emitted by this exact damage call. Invulnerability or a
// fully blocked hit may append nothing; do not relabel an unrelated effect.
func (w *World) kingDamage(h *Player, damage float32, incoming, at p.Vec2, lead float32) {
	first := len(w.HitEffects)
	w.damagePlayerAlong(h, damage, incoming)
	for i := first; i < len(w.HitEffects); i++ {
		w.HitEffects[i].Boss = true
		action := w.king.Action
		if action == p.Recover && w.king.LastAction == p.Sweep {
			action = p.Sweep
		}
		w.HitEffects[i].BossAction = action
		w.HitEffects[i].BossLead = lead
		w.HitEffects[i].Position = at
	}
}

// The free-hand strike lands at the actual fist, not across the whole
// frontal sword sector. A successful contact gives a small physical shove
// and brief stun, respecting existing control immunity and solid geometry.
func (w *World) kingBashContact() {
	k, e := w.king, w.king.boss
	local := config.KingBashFist()
	fist := e.Position.Add(k.Direction.Mul(local.Y)).Sub(k.Direction.Perp().Mul(local.X))
	if !w.kingBladeClear(e.Position, fist) {
		return
	}
	for _, h := range w.targets() {
		if h.Dead || h.RoomID != e.RoomID || h.InvulnerableUntil > w.Time || h.Position.Distance(fist) > config.KingBashRadius+config.PlayerRadius || !w.kingBladeClear(e.Position, h.Position) || !w.kingBladeClear(fist, h.Position) {
			continue
		}
		first, at := len(w.HitEffects), h.Position
		w.kingDamage(h, config.KingBashDamage, k.Direction, at, 0)
		if len(w.HitEffects) > first && !h.Dead {
			next := w.Dungeon.Move(at, k.Direction.Mul(config.KingBashPush), config.PlayerRadius)
			// A shove still respects the encounter boundary, including
			// a doorway that was opened in the same tick.
			if w.Dungeon.FindRoom(next) == e.RoomID {
				h.Position = next
				for i := first; i < len(w.HitEffects); i++ {
					w.HitEffects[i].BossPush = next.Sub(at)
				}
			}
			// Only a real registered hit can apply control. The ordinary
			// condition system enforces immunity, avatar protection and
			// non-extension of an existing hard control.
			w.applyCondition(h, p.Stun, k.ID, config.KingBashStun)
		}
	}
}

// A fast melee slash is a moving blade, not an instantaneous cone.
// Sample intermediate blade poses and hero movement within each tick.
// The small subdivision keeps even a 120-degree active cut continuous
// relative to a .55m hero body radius without granting a giant hitbox.
func (w *World) kingSweepContact(starts map[*Player]p.Vec2, age float32) {
	k, e := w.king, w.king.boss
	if age <= config.KingSweepLoadTicks || age > config.KingSweepTicks+config.KingSweepFollowTicks {
		return
	}
	const samples = 12
	world := func(v p.Vec2) p.Vec2 { return e.Position.Add(k.Direction.Mul(v.Y)).Sub(k.Direction.Perp().Mul(v.X)) }
	for _, h := range w.targets() {
		start, ok := starts[h]
		if !ok || h.Dead || h.RoomID != e.RoomID || h.InvulnerableUntil > w.Time || k.struck[h] {
			continue
		}
		for i := 0; i <= samples; i++ {
			t := float32(i) / samples
			at := start.Add(h.Position.Sub(start).Mul(t))
			angle := config.KingSweepAngle(k.SwingSide, age-1+t)
			localA, localB := config.KingSweepBlade(angle)
			a, b := world(localA), world(localB)
			delta := b.Sub(a)
			length := delta.Length()
			if length < .001 {
				continue
			}
			// A prop or wall blocks the actual blade as well as the
			// ray from the attacking body to the target.
			clear := w.Dungeon.GroundReach(e.RoomID, a, delta, length)
			if clear <= .001 {
				continue
			}
			axis := delta.Mul(1 / length)
			along := max(float32(0), min(clear, at.Sub(a).Dot(axis)))
			if a.Add(axis.Mul(along)).Distance(at) > config.PlayerRadius+.05 || !w.kingBladeClear(e.Position, at) {
				continue
			}
			k.struck[h] = true
			w.kingDamage(h, config.KingSweepDamage, k.Direction, at, 1-t)
			break
		}
	}
}

func (w *World) kingSwordContact() {
	k, e := w.king, w.king.boss
	for _, h := range w.targets() {
		if h.Dead || h.RoomID != e.RoomID || !w.kingBladeClear(e.Position, h.Position) {
			continue
		}
		delta := h.Position.Sub(e.Position)
		// Angular width and radial distance use the same origin as the
		// fracture; each victim's ray was tested independently above.
		d := delta.Length()
		if d <= config.KingHewReach && delta.Dot(k.Direction)+.00001 >= d*float32(math.Cos(config.KingHewHalfAngle)) {
			w.kingDamage(h, config.KingHewDamage, k.Direction, h.Position, 0)
		}
	}
}

// Compute a wall-clipped and room-clipped path before showing the warning.
// Check intermediate positions as well, so thin props cannot be skipped.
func (w *World) kingClearRun(dir p.Vec2, want float32) float32 {
	e := w.king.boss
	length := float32(0)
	for length < want {
		next := min(length+.1, want)
		pos := e.Position.Add(dir.Mul(next))
		if w.Dungeon.FindRoom(pos) != e.RoomID || !w.Dungeon.CanOccupy(pos, e.Radius) {
			break
		}
		length = next
	}
	return length
}

// Independent per-leg randomness: training repeats, replays and reconnects
// do not perturb this sequence by consuming another combat subsystem's RNG.
// Choose a point to either side of the victim, not a homing path; the usual
// wall search operates relative to this randomized bearing.
func kingSpread(seed int64, pass uint32, bearing p.Vec2, distance float32) p.Vec2 {
	rng := rand.New(rand.NewPCG(uint64(seed)^0x4d6f726772617665, uint64(pass)+1))
	offset := (2*rng.Float32() - 1) * config.KingPounceSpread
	// A target pressed against a turnaround endpoint cannot make a
	// sideways offset become an approximately 90-degree turn.
	return bearing.Add(bearing.Perp().Mul(offset / max(float32(6), distance))).Normalize()
}

// A breathing window should be somewhere a melee hero can actually use
// it. Prefer a nearby living hero to a decoy or distant threat target;
// only choose the return's endpoint, never home on the hero mid-run.
func (w *World) kingReturnTarget() *Player {
	e := w.king.boss
	var chosen *Player
	best := float32(1e9)
	for _, h := range w.sortedPlayers() {
		if h.Dead || h.RoomID != e.RoomID {
			continue
		}
		score := h.Position.Distance(e.Position)
		if h.Class == p.Guardian {
			score -= 2.5
		}
		if !w.kingBladeClear(e.Position, h.Position) {
			score += 5
		}
		if score < best {
			best, chosen = score, h
		}
	}
	return chosen
}

func (w *World) kingReturnLane(toward p.Vec2, gap float32) (p.Vec2, float32) {
	k, e := w.king, w.king.boss
	target := e.Position.Add(toward.Mul(gap))
	if h := w.kingReturnTarget(); h != nil {
		target = h.Position
	}
	delta := target.Sub(e.Position)
	gap = delta.Length()
	if gap > .001 {
		toward = delta.Normalize()
	}
	best, bestScore, length := toward, float32(-1e9), float32(0)
	// Select a point to the side of the hero, rather than a straight
	// run aimed at the hero's chest that brakes two metres short.
	// Try both sides and nearby arcs in case one side is obstructed.
	// Randomize the preferred side per series without consuming other RNG.
	rng := rand.New(rand.NewPCG(uint64(w.seed)^0x7369646572657475, uint64(k.Pass)+1))
	sign := float64(1)
	if rng.IntN(2) == 0 {
		sign = -1
	}
	for _, angle := range [...]float64{math.Pi / 2, -math.Pi / 2, math.Pi / 3, -math.Pi / 3, 2 * math.Pi / 3, -2 * math.Pi / 3, math.Pi / 6, -math.Pi / 6, 5 * math.Pi / 6, -5 * math.Pi / 6, 0, math.Pi} {
		sn, cs := math.Sincos(angle * sign)
		offset := toward.Mul(float32(cs)).Add(toward.Perp().Mul(float32(sn))).Mul(config.KingRestGap)
		route := target.Add(offset).Sub(e.Position)
		want := route.Length()
		if want < .25 {
			continue
		}
		dir := route.Normalize()
		l := w.kingClearRun(dir, min(want, float32(config.KingPounceReach)))
		if l < .25 {
			continue
		}
		end := e.Position.Add(dir.Mul(l))
		delta := target.Sub(end)
		d := delta.Length()
		side := float32(math.Abs(float64(delta.Dot(dir.Perp()))))
		forward := delta.Dot(dir)
		// Prefer a reachable melee gap and lateral arrival. A point
		// directly ahead of the travel direction looks like an aborted
		// attack; penalize it even if its distance is otherwise right.
		score := -4*float32(math.Abs(float64(d-config.KingRestGap))) + 1.5*min(side, float32(config.KingRestGap)) - 2*max(float32(0), forward-.8) + .12*min(l, float32(config.KingPounceMinReach))
		if w.kingBladeClear(end, target) {
			score += 3
		}
		if score > bestScore {
			best, bestScore, length = dir, score, l
		}
	}

	if length < .25 {
		return k.Direction, 0
	}
	return best, length
}

func (w *World) kingExhausted() {
	k := w.king
	k.Length = 0
	duration := uint64(config.KingExposed)
	if k.boss.HP <= k.boss.MaxHP*config.KingLastStand {
		duration = config.KingLastExposed
	}
	k.set(p.Exposed, w.Tick, duration)
}

// Once per two bursts replace the committed target lane with a readable
// leap. Its ground endpoint is fixed during the crouch; a blocked/too-short
// line simply falls back to the ordinary run instead of jumping walls.
func (w *World) kingTryLeap(toward p.Vec2, gap float32) bool {
	k, e := w.king, w.king.boss
	if (k.Pass+1)%(2*config.KingPounceCount) != config.KingLeapSlot || gap < config.KingLeapMinReach {
		return false
	}
	length := w.kingClearRun(toward, min(gap, float32(config.KingLeapReach)))
	if length < config.KingLeapMinReach || gap-length > config.KingLeapRadius {
		return false
	}
	// Cut across a strafing target, but only when both the sidestep and
	// the entire new lane are open. Never adjust aim once the crouch begins.
	if h := w.undeadTarget(e.TargetID); h != nil && length == gap {
		side := toward.Perp()
		lead := h.Velocity.Dot(side) * config.KingLeapLeadSeconds
		lead = min(config.KingLeapMaxLead, max(-config.KingLeapMaxLead, lead))
		if math.Abs(float64(lead)) > .01 {
			goal := h.Position.Add(side.Mul(lead))
			delta := goal.Sub(e.Position)
			dir, reach := delta.Normalize(), delta.Length()
			if reach <= config.KingLeapReach && w.kingBladeClear(h.Position, goal) && w.kingClearRun(dir, reach) == reach {
				toward, length = dir, reach
			}
		}
	}
	k.Direction, k.RunOrigin, k.RunLength, k.Length = toward, e.Position, length, length
	k.Pass++
	k.struck = nil
	k.set(p.KingLeap, w.Tick, config.KingLeapWindup+config.KingLeapAir)
	e.Aim = e.Position.Add(toward)
	return true
}

func (w *World) kingLeap() {
	k, e := w.king, w.king.boss
	age := w.Tick - k.Start
	if age <= config.KingLeapWindup {
		e.Velocity = p.Vec2{}
		return
	}
	u := min(float32(1), float32(age-config.KingLeapWindup)/config.KingLeapAir)
	goal := k.RunOrigin.Add(k.Direction.Mul(k.RunLength * u))
	from := e.Position
	if k.Length > 0 {
		planned := max(float32(0), goal.Sub(e.Position).Dot(k.Direction))
		step := w.kingClearRun(k.Direction, planned)
		if step >= planned-.0001 && w.Dungeon.CanOccupy(goal, e.Radius) {
			e.Position = goal
			k.Length = max(float32(0), k.RunLength*(1-u))
		} else {
			e.Position = e.Position.Add(k.Direction.Mul(step))
			// A dynamically added obstruction stops horizontal travel.
			// Keep the original cue and fall here at the scheduled beat.
			k.Length = 0
		}
	}
	e.Aim = e.Position.Add(k.Direction)
	e.Velocity = e.Position.Sub(from).Mul(1 / config.FixedDelta)
	if w.Tick < k.End {
		return
	}
	// Landing damage is evaluated only here, after the heroes have moved
	// this tick. Its centre is the actual landing, never an old aim point.
	k.Length = 0
	k.LeapImpact = &p.KingImpact{Origin: e.Position, Direction: k.Direction, Contact: w.Tick}
	if k.hitUntil == nil {
		k.hitUntil = make(map[*Player]uint64)
	}
	for _, h := range w.targets() {
		if h.Dead || h.RoomID != e.RoomID || h.InvulnerableUntil > w.Time || k.hitUntil[h] > w.Tick || h.Position.Distance(e.Position) > config.KingLeapRadius || !w.kingBladeClear(e.Position, h.Position) {
			continue
		}
		dir := h.Position.Sub(e.Position).Normalize()
		if dir == (p.Vec2{}) {
			dir = k.Direction
		}
		k.hitUntil[h] = w.Tick + config.KingHitGrace
		w.kingDamage(h, config.KingLeapDamage, dir, h.Position, 0)
	}
	k.set(p.Recover, w.Tick, config.KingLeapRecovery)
}

// Only the final harmless return brakes this way. Position is an analytic
// distance curve, not a sequence of rounded accelerations. Velocity is
// the instantaneous derivative for body animation and ground trails.
func (w *World) kingBrake() {
	k, e := w.king, w.king.boss
	u := min(float32(1), float32(w.Tick-k.Start)/float32(k.End-k.Start))
	distance := k.RunLength * config.KingBrakeDistance(u)
	goal := k.RunOrigin.Add(k.Direction.Mul(distance))
	planned := max(float32(0), goal.Sub(e.Position).Dot(k.Direction))
	step := w.kingClearRun(k.Direction, planned)
	if planned-step > .0001 || !w.Dungeon.CanOccupy(goal, e.Radius) {
		// If a gate/prop changes unexpectedly, stop on the safe side
		// and begin the same harmless recovery, no overshoot or damage.
		e.Position = e.Position.Add(k.Direction.Mul(step))
		w.kingExhausted()
		return
	}
	e.Position = goal
	e.Aim = goal.Add(k.Direction)
	k.Length = max(float32(0), k.RunLength-distance)
	e.Velocity = k.Direction.Mul(k.runStep / config.FixedDelta * config.KingBrakeSpeed(u))
	if w.Tick >= k.End {
		w.kingExhausted()
	}
}

// A committed attacking dash must go past the target's original plane,
// not end a few centimetres before the hero. The spread remains a
// directional lock; the victim can still dodge before crossing.
func (w *World) kingAttackLane(ideal, toward p.Vec2, gap, want float32) (p.Vec2, float32) {
	for _, angle := range [...]float64{0, .10, -.10, .20, -.20, .35, -.35, .55, -.55, .75, -.75} {
		sn, cs := math.Sincos(angle)
		dir := ideal.Mul(float32(cs)).Add(ideal.Perp().Mul(float32(sn)))
		alignment := dir.Dot(toward)
		if alignment < .55 {
			continue
		}
		plane := gap / alignment
		lateral := plane * float32(math.Abs(float64(dir.Dot(toward.Perp()))))
		required := plane + config.KingPounceOverrun
		// A correction for a wall may deviate slightly further, but a
		// wildly sideways ray is a fallback reposition, not a charge.
		if lateral > config.KingPounceSpread+1.2 || required > config.KingPounceAttackReach {
			continue
		}
		desired := max(want, required)
		length := w.kingClearRun(dir, desired)
		if length >= required-.001 {
			return dir, length
		}
	}
	// The requested cross-target path is blocked or the player is on
	// the wall. Choose a full open reposition rather than a short
	// almost-hit that stops directly before the player.
	return w.kingOpenLane(ideal, toward, gap, config.KingPounceReach)
}

// Flanks and obstruction fallbacks prefer a clear medium lane, penalizing
// endpoints stranded in the target's immediate face. No steering later.
func (w *World) kingOpenLane(ideal, toward p.Vec2, gap, want float32) (p.Vec2, float32) {
	best, bestScore, length := ideal, float32(-1e9), float32(0)
	target := toward.Mul(gap)
	for _, angle := range [...]float64{0, .35, -.35, .7, -.7, 1.15, -1.15, 1.57, -1.57, 2.3, -2.3, math.Pi} {
		sn, cs := math.Sincos(angle)
		dir := ideal.Mul(float32(cs)).Add(ideal.Perp().Mul(float32(sn)))
		l := w.kingClearRun(dir, want)
		endGap := dir.Mul(l).Distance(target)
		if angle == 0 && l >= want-.05 && endGap >= 2.8 {
			return dir, l
		}
		score := 2*min(l, float32(config.KingPounceMinReach)) + .25*l + 2*dir.Dot(ideal) - 5*max(float32(0), 2.8-endGap)
		if score > bestScore {
			best, bestScore, length = dir, score, l
		}
	}
	return best, length
}

// The beast chains medium dashes in different directions, rather than a
// single full-room line. The first burst opens aggressively; subsequent
// bursts start with a harmless breakaway, then alternate targeted and
// oblique running before the safe return. All bearings lock at launch.
func (w *World) kingRunToward(toward p.Vec2, gap float32) {
	k, e := w.king, w.king.boss
	var best p.Vec2
	var length float32
	returning := (k.Pass+1)%config.KingPounceCount == 0
	opening := k.Action == p.Exposed
	if !returning && !opening && w.kingTryLeap(toward, gap) {
		return
	}
	if opening {
		// In melee range at the very end of a punish window, a fresh
		// 30m/s charge at the player's chest is effectively undodgeable.
		// Instead break away from the nearest real hero; this departure
		// is harmless even if walls force the lane close to someone.
		nearest := float32(1e9)
		for _, h := range w.sortedPlayers() {
			if h.Dead || h.RoomID != e.RoomID {
				continue
			}
			d := h.Position.Sub(e.Position)
			if distance := d.Length(); distance < nearest {
				nearest = distance
				gap = distance
				if nearest > .001 {
					toward = d.Normalize()
				}
			}
		}
	}
	if returning {
		best, length = w.kingReturnLane(toward, gap)
		if length < .25 {
			// No safe path is available; stay put rather than extending
			// the damaging streak. The harmless return is complete.
			k.Pass++
			k.RunOrigin, k.RunLength = e.Position, 0
			w.kingExhausted()
			return
		}
	} else {
		rng := rand.New(rand.NewPCG(uint64(w.seed)^0x476172676f796c65, uint64(k.Pass)+1))
		want := float32(config.KingPounceMinReach) + (config.KingPounceReach-config.KingPounceMinReach)*rng.Float32()
		ideal := toward
		attack := k.Pass%2 == 0
		if k.Pass >= config.KingPounceCount {
			attack = !attack
		}
		if attack && !opening {
			ideal = kingSpread(w.seed, k.Pass, toward, gap)
			best, length = w.kingAttackLane(ideal, toward, gap, want)
		} else {
			// If already far from the hero, angle somewhat inward while
			// flanking instead of running endlessly away to the perimeter.
			constrain := float64(1)
			if gap > 10 {
				constrain = .65
			}
			angle := (1.03 + .9*rng.Float64()) * constrain
			if opening {
				angle = 1.75 + .7*rng.Float64()
				want = min(want, float32(9.5))
			}
			if rng.IntN(2) == 0 {
				angle = -angle
			}
			sn, cs := math.Sincos(angle)
			ideal = toward.Mul(float32(cs)).Add(toward.Perp().Mul(float32(sn)))
			best, length = w.kingOpenLane(ideal, toward, gap, want)
		}
	}
	if length < 1 && !returning {
		// Truly trapped or no navigable space. Never attack through a wall.
		k.Length = 0
		if !opening {
			k.set(p.Approach, w.Tick, 1)
		}
		return
	}
	speed := float32(config.KingPounceSpeed)
	if e.HP <= e.MaxHP*config.KingLastStand {
		speed = config.KingLastRunSpeed
	}
	duration := uint64(math.Ceil(float64(length / (speed * config.FixedDelta))))
	if returning {
		duration = max(uint64(config.KingBrakeMinTicks), uint64(math.Ceil(float64(length/(speed*config.FixedDelta*config.KingBrakeAverage)))))
	}
	k.Direction, k.RunOrigin, k.Length, k.RunLength = best, e.Position, length, length
	k.runStep = length / float32(duration) // finish on an exact tick at full pace, no tiny last step
	k.Pass++
	k.struck = make(map[*Player]bool)
	if k.hitUntil == nil {
		k.hitUntil = make(map[*Player]uint64)
	}
	for h, tick := range k.hitUntil {
		if tick <= w.Tick {
			delete(k.hitUntil, h)
		}
	}
	k.set(p.Pounce, w.Tick, duration)
	e.Aim = e.Position.Add(best)
	e.Velocity = best.Mul(k.runStep / config.FixedDelta)
	if returning {
		e.Velocity = e.Velocity.Mul(config.KingBrakeSpeed(0))
	}
}

// The entry time of two linearly moving circles in the same interval.
// Both directions are relative, so even a fast crossing in between the
// server's two discrete positions is a real contact at the right moment.
func movingCircleEntry(a, b, c, d p.Vec2, radius float32) (float32, bool) {
	offset := a.Sub(c)
	v := b.Sub(a).Sub(d.Sub(c))
	cc := float64(offset.Dot(offset) - radius*radius)
	if cc <= 0 {
		return 0, true
	}
	aa := float64(v.Dot(v))
	bb := float64(offset.Dot(v))
	if aa <= 1e-10 || bb >= 0 {
		return 0, false
	}
	discriminant := bb*bb - aa*cc
	if discriminant < 0 {
		return 0, false
	}
	t := (-bb - math.Sqrt(discriminant)) / aa
	if t < 0 || t > 1 {
		return 0, false
	}
	return float32(t), true
}

func rushContact(a, b, start, end p.Vec2) (float32, bool) {
	return movingCircleEntry(a, b, start, end, config.KingPounceHalf)
}

// Compute this tick's actual movement endpoint without resolving the boss
// attack early. Friendly projectiles use the relative swept path before the
// authoritative boss step; a lethal contact still cancels boss damage in
// this tick. Only already-locked fast lanes need moving-target collision.
func (w *World) kingMotionNext() (p.Vec2, float32) {
	k, e := w.king, w.king.boss
	if k.End <= k.Start || w.Tick < k.Start {
		return e.Position, 0
	}
	if k.Action == p.Pounce && k.Pass%config.KingPounceCount != 0 {
		planned := min(k.runStep, k.Length)
		if k.runStep <= 0 || planned <= 0 {
			return e.Position, 0
		}
		step := w.kingClearRun(k.Direction, planned)
		return e.Position.Add(k.Direction.Mul(step)), min(float32(1), step/k.runStep)
	}
	var goal p.Vec2
	switch {
	case k.Action == p.Pounce && k.Pass%config.KingPounceCount == 0:
		u := min(float32(1), float32(w.Tick-k.Start)/float32(k.End-k.Start))
		goal = k.RunOrigin.Add(k.Direction.Mul(k.RunLength * config.KingBrakeDistance(u)))
	case k.Action == p.KingLeap:
		age := w.Tick - k.Start
		if age <= config.KingLeapWindup || k.Length <= 0 {
			return e.Position, 0
		}
		u := min(float32(1), float32(age-config.KingLeapWindup)/config.KingLeapAir)
		goal = k.RunOrigin.Add(k.Direction.Mul(k.RunLength * u))
	default:
		return e.Position, 0
	}
	planned := max(float32(0), goal.Sub(e.Position).Dot(k.Direction))
	if planned <= .0001 {
		return e.Position, 0
	}
	step := w.kingClearRun(k.Direction, planned)
	if planned-step <= .0001 && w.Dungeon.CanOccupy(goal, e.Radius) {
		return goal, 1
	}
	return e.Position.Add(k.Direction.Mul(step)), min(float32(1), step/planned)
}

func (w *World) kingPounce(starts map[*Player]p.Vec2) {
	k, e := w.king, w.king.boss
	if k.Pass%config.KingPounceCount == 0 {
		w.kingBrake()
		return
	}
	planned := min(k.runStep, k.Length)
	step := w.kingClearRun(k.Direction, planned)
	from := e.Position
	move := k.Direction.Mul(step)
	next := from.Add(move)
	e.Position = next
	e.Aim = next.Add(k.Direction)
	e.Velocity = move.Mul(1 / config.FixedDelta)
	for _, h := range w.targets() {
		start, ok := starts[h]
		if !ok || h.Dead || h.RoomID != e.RoomID || config.KingHarmlessRun(k.Pass, k.LastAction) || k.struck[h] || k.hitUntil[h] > w.Tick || h.InvulnerableUntil > w.Time {
			continue
		}
		// On the last or newly obstructed step, contact is possible only
		// through the fraction of the tick spent rushing.
		hmove := h.Position.Sub(start).Mul(step / k.runStep)
		t, hit := rushContact(from, next, start, start.Add(hmove))
		if !hit || step <= 0 {
			continue
		}
		at := start.Add(hmove.Mul(t))
		// Body contact is rounded at either end of the traversed
		// lane. Do not lose a real graze merely because the player's
		// centre is a little beyond the boss's launch/end plane.
		if !w.kingBladeClear(from.Add(move.Mul(t)), at) {
			continue
		}
		k.struck[h] = true
		k.hitUntil[h] = w.Tick + config.KingHitGrace
		w.kingDamage(h, config.KingPounceDamage, k.Direction, at, 1-t*step/k.runStep)
	}
	k.Length = max(float32(0), k.Length-step)
	if k.Length > .001 && planned-step < .001 && w.Tick < k.End {
		return
	}
	// Retarget only on the boundary. Publish the next run immediately; a
	// client seeing only every other server tick never needs to invent a turn.
	e.TargetCooldown = 0
	k.set(p.Approach, w.Tick, 0)
	w.kingApproach()
}
