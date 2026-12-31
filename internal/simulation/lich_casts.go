package simulation

import (
	"math"
	"sort"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Use the room's authoritative collision and exclude occupied positions.
// Warnings commit their coordinates; ordinary summon casts can be blocked
// at release. The one-time phase wards are scenery/creatures, not trap
// damage: they keep their locked positions even if a hero stands there.
func (w *World) lichFree(pos p.Vec2, radius float32, avoidHeroes bool) bool {
	l := w.lich
	if w.Dungeon.FindRoom(pos) != l.boss.RoomID || !w.Dungeon.CanOccupy(pos, radius) {
		return false
	}
	for _, e := range w.Enemies {
		if !e.Dead && e.RoomID == l.boss.RoomID && e.Position.Distance(pos) < e.Radius+radius+.12 {
			return false
		}
	}
	if avoidHeroes {
		for _, h := range w.lichTargets() {
			if h.Position.Distance(pos) < config.PlayerRadius+radius+.08 {
				return false
			}
		}
	}
	return true
}
func (w *World) lichOnCollapse(pos p.Vec2, radius float32) bool {
	for _, z := range w.lich.zones {
		if z.Kind == p.LichCollapse && z.active && pos.Distance(z.Position) < z.Radius+radius {
			return true
		}
	}
	return false
}
func (w *World) lichGrid() []p.Vec2 {
	l := w.lich
	b := w.Dungeon.Room(l.boss.RoomID).Bounds
	c := b.Center()
	half := b.Max.Sub(c)
	var pts []p.Vec2
	for i := -3; i <= 3; i++ {
		for j := -3; j <= 3; j++ {
			pts = append(pts, c.Add(p.Vec2{X: float32(i) * max(1, (half.X-1.6)/3), Y: float32(j) * max(1, (half.Y-1.6)/3)}))
		}
	}
	return pts
}
func (w *World) lichPlaces(count int, radius float32, near p.Vec2) []p.Vec2 {
	var out []p.Vec2
	for range count {
		best := float32(-1e9)
		var pos p.Vec2
		for _, q := range w.lichGrid() {
			if !w.lichFree(q, radius, true) || w.lichOnCollapse(q, radius) {
				continue
			}
			overlap := false
			for _, prev := range out {
				if prev.Distance(q) < max(float32(2.4), 2*radius+.2) {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			// Several open spots around the fight rather than a stack of
			// minions on one hero's exact feet.
			score := -float32(math.Abs(float64(q.Distance(near) - 3.4)))
			if score > best {
				best, pos = score, q
			}
		}
		if best <= -1e8 {
			break
		}
		out = append(out, pos)
	}
	return out
}

// Two far-separated wards force a choice of direction rather than letting
// one melee combo or area attack trivially remove every ward. Optimize the
// pair together; at the edge of a room the best legal pair can be asymmetric.
func (w *World) lichCrystalPlaces() []p.Vec2 {
	l := w.lich
	var points []p.Vec2
	for _, q := range w.lichGrid() {
		if w.lichFree(q, config.LichCrystalRadius, true) && !w.lichOnCollapse(q, config.LichCrystalRadius) {
			points = append(points, q)
		}
	}
	best := float32(-1e9)
	var out []p.Vec2
	for i, a := range points {
		for _, b := range points[i+1:] {
			sep := a.Distance(b)
			if sep < 2.4 {
				continue
			}
			da, db := a.Distance(l.boss.Position), b.Distance(l.boss.Position)
			score := -absDistance(da, config.LichCrystalDistance) - absDistance(db, config.LichCrystalDistance) - 2*max(float32(0), config.LichCrystalSeparation-sep)
			if score > best {
				best, out = score, []p.Vec2{a, b}
			}
		}
	}
	if len(out) == 0 && len(points) > 0 {
		return points[:1]
	}
	return out
}

func absDistance(a, b float32) float32 { return float32(math.Abs(float64(a - b))) }

func (w *World) lichWardPlaces(crystals []p.Vec2) []p.Vec2 {
	l := w.lich
	var out []p.Vec2
	for range config.LichWardClericCount {
		best := float32(-1e9)
		var pos p.Vec2
		for _, q := range w.lichGrid() {
			distance := q.Distance(l.boss.Position)
			if distance > config.LichWardHealRange || distance < 3 || !w.lichFree(q, config.Monsters[p.SkeletonCleric].Radius, true) || !w.Dungeon.LineClear(q, l.boss.Position) {
				continue
			}
			separation := float32(100)
			for _, other := range crystals {
				separation = min(separation, q.Distance(other))
			}
			for _, other := range out {
				separation = min(separation, q.Distance(other))
			}
			if separation < 2.4 {
				continue
			}
			score := -absDistance(distance, 5.5) + .3*min(float32(7), separation)
			if score > best {
				best, pos = score, q
			}
		}
		if best <= -1e8 {
			break
		}
		out = append(out, pos)
	}
	return out
}
func (w *World) lichTeleportPoint(h *Player) (p.Vec2, bool) {
	l := w.lich
	var best p.Vec2
	bestScore := float32(-1e9)
	for _, q := range w.lichGrid() {
		move := q.Distance(l.boss.Position)
		if move < 3 || !w.lichFree(q, l.boss.Radius, true) || w.lichOnCollapse(q, l.boss.Radius) {
			continue
		}
		// Long relocation, but no permanent maximum-distance kiting. A
		// nearest real hero can close 7.5m in ~1.4s without a dash, and
		// the next two offensive casts keep the boss in place.
		gap := q.Distance(h.Position)
		for _, hero := range w.lichTargets() {
			gap = min(gap, q.Distance(hero.Position))
		}
		if gap < 2.1 {
			continue
		}
		score := -absDistance(gap, config.LichTeleportHeroGap) - .65*absDistance(move, config.LichTeleportDistance) - 1.5*max(float32(0), 6-move)
		if score > bestScore {
			bestScore, best = score, q
		}
	}
	return best, bestScore > -1e8
}
func (w *World) lichCollapsePoint() (p.Vec2, float32, bool) {
	l := w.lich
	if l.collapsed >= config.LichCollapseMax {
		return p.Vec2{}, 0, false
	}
	b := w.Dungeon.Room(l.boss.RoomID).Bounds
	c := b.Center()
	half := b.Max.Sub(c)
	r := min(float32(config.LichCollapseRadius), (min(half.X, half.Y)-config.LichSafeCross-config.LichSafeOuter-.1)/2)
	if r < .75 {
		return p.Vec2{}, 0, false
	}
	// Each circle is wholly contained in a separate outer quadrant.
	// The central 4.3m-wide cross and the outer 1.25m bypass remain safe;
	// creation order alternates opposite quadrants, independent of targets.
	order := [4]p.Vec2{{X: -1, Y: -1}, {X: 1, Y: 1}, {X: 1, Y: -1}, {X: -1, Y: 1}}
	index := (l.collapsed + int(uint64(w.seed)%4)) % 4
	dir := order[index]
	return c.Add(dir.Mul(config.LichSafeCross + r + .1)), r, true
}
func (w *World) lichControlTarget() *Player {
	l := w.lich
	eligible := func(h *Player) bool {
		return h != nil && !h.Dead && w.Players[h.ID] == h && h.RoomID == l.boss.RoomID && h.InvulnerableUntil <= w.Time && h.AvatarUntil <= w.Time && !w.immune(h) && l.controlUntil[h] <= w.Tick && !h.conditions.Active(p.Root, w.Tick)
	}
	if h := w.lichSelect(true); eligible(h) {
		return h
	}
	for _, h := range w.lichTargets() {
		if eligible(h) {
			return h
		}
	}
	return nil
}

// Consecutive salvos are separately loaded, aimed and committed. In a party,
// spread the heat to another visible hero unless an active taunt directs it.
func (w *World) lichVolleyTarget() *Player {
	l := w.lich
	if l.boss.TauntUntil <= w.Time && l.target != nil && l.party > 1 {
		var best *Player
		for _, h := range w.lichTargets() {
			if h == l.target || !w.Dungeon.LineClear(l.boss.Position, h.Position) {
				continue
			}
			if best == nil || h.Position.Distance(l.boss.Position) < best.Position.Distance(l.boss.Position) {
				best = h
			}
		}
		if best != nil {
			return best
		}
	}
	return w.lichSelect(false)
}

func (w *World) lichLockVolley(h *Player, continuation bool) {
	l := w.lich
	ticks := uint64(config.LichVolleyTicks)
	if continuation {
		ticks = config.LichVolleyFollowTicks
	}
	// Use only current observed velocity at lock. No update during the
	// windup or flight, and the bounded partial prediction never hard-locks
	// a future dodge. Alternate a subtle spread offset between salvos.
	distance := h.Position.Distance(l.boss.Position)
	lead := h.Velocity.Mul(min(float32(.55), .28+.25*distance/config.LichVolleySpeed))
	if lead.Length() > config.LichVolleyLeadMax {
		lead = lead.Normalize().Mul(config.LichVolleyLeadMax)
	}
	at := h.Position.Add(lead)
	if continuation {
		angle := float32(config.LichVolleyOffset)
		if (config.LichVolleyBursts(l.Phase)-l.volleyLeft)%2 == 0 {
			angle = -angle
		}
		at = l.boss.Position.Add(combat.Rotate(at.Sub(l.boss.Position), angle))
	}
	l.set(p.LichVolley, w.Tick, config.LichTempo(l.Phase, ticks), at, h)
}

func (w *World) lichBegin(action p.LichAction) bool {
	l := w.lich
	if l == nil || l.boss.Dead || l.Action == p.LichIntro {
		return false
	}
	h := w.lichSelect(false)
	begin := func(duration int, pos p.Vec2, h *Player) {
		l.set(action, w.Tick, config.LichTempo(l.Phase, uint64(duration)), pos, h)
	}
	if h == nil && action != p.LichCrystals && action != p.LichCollapse {
		return false
	}
	switch action {
	case p.LichGlide:
		return w.lichBeginGlide(h)
	case p.LichGrasp, p.LichThread:
		if action == p.LichThread && (w.lichShield() || l.Phase == 2 && l.phase2ThreadShown && w.Tick < l.lastThreadStart+config.LichThreadRotationGap) {
			return false
		}
		ok := w.lichBeginUnique(action, h)
		if ok && action == p.LichThread && l.Phase == 2 {
			l.phase2ThreadShown, l.lastThreadStart = true, w.Tick
		}
		return ok
	case p.LichVolley:
		l.volleyLeft = config.LichVolleyBursts(l.Phase)
		w.lichLockVolley(h, false)
	case p.LichCurse:
		// Keep the full warning even at phase-three tempo. Clearing
		// the centre on foot at base speed takes about half a second.
		l.set(action, w.Tick, config.LichCurseTicks, h.Position, h)
		life := uint64(config.LichCastEcho)
		pulse := l.Phase >= 2
		if pulse {
			life = config.LichCurseLife
		}
		l.warning(action, h.Position, config.LichCurseRadius, life, pulse)
		if l.Phase == 3 {
			w.lichCurseFlanks()
		}
	case p.LichTeleport:
		point, ok := w.lichTeleportPoint(h)
		if !ok {
			return false
		}
		begin(config.LichTeleportTicks, point, nil)
		l.warning(action, point, 1, config.LichCastEcho, false)
	case p.LichCrystals:
		if l.Phase != 2 || len(l.crystals) > 0 {
			return false
		}
		spots := w.lichCrystalPlaces()
		if len(spots) == 0 {
			return false
		}
		begin(config.LichCrystalTicks, spots[0], nil)
		l.castPositions = spots
		for _, q := range spots {
			l.warning(action, q, config.LichCrystalRadius+.35, config.LichCastEcho, false)
		}
		l.wardPositions = w.lichWardPlaces(spots)
		for _, q := range l.wardPositions {
			l.warning(p.LichSummon, q, .9, config.LichCastEcho, false)
		}
	case p.LichSummon:
		// Ward priests already supply this stage's two adds. Delay the
		// ordinary warriors until the wards fall: a solo ranged hero must
		// first be able to interrupt the priests and destroy the crystals,
		// rather than tank four simultaneous adds for the entire shield.
		if w.lichShield() {
			return false
		}
		count := min(config.LichSummonLimit-l.summonsMade, config.LichSummonAlive-w.lichLivingMinions())
		if count <= 0 {
			return false
		}
		spots := w.lichPlaces(min(count, 2), config.Monsters[p.SkeletonWarrior].Radius, h.Position)
		if len(spots) == 0 {
			return false
		}
		begin(config.LichSummonTicks, spots[0], h)
		l.castPositions = spots
		for _, q := range spots {
			l.warning(action, q, .9, config.LichCastEcho, false)
		}
	case p.LichDrain:
		if w.lichShield() {
			return false
		}
		h = w.lichSelect(true)
		if h == nil || h.Position.Distance(l.boss.Position) > config.LichDrainRange || !w.Dungeon.LineClear(l.boss.Position, h.Position) {
			return false
		}
		begin(config.LichDrainTicks, h.Position, h)
	case p.LichPrisonCast:
		h = w.lichControlTarget()
		if h == nil || len(l.prisons) > 0 {
			return false
		}
		begin(config.LichPrisonTicks, h.Position, h)
		l.PrisonLock = l.End - config.LichPrisonLockAhead
		l.warning(action, h.Position, config.LichPrisonRadius, config.LichCastEcho, false)
	case p.LichRaise:
		if w.lichShield() {
			return false
		}
		if l.raisesMade >= config.LichRaiseLimit || w.lichLivingMinions() >= config.LichSummonAlive {
			return false
		}
		var dead []*Enemy
		for e := range l.servants {
			if e.Dead && !e.consumed && w.lichFree(e.Position, e.Radius, true) && !w.lichOnCollapse(e.Position, e.Radius) {
				dead = append(dead, e)
			}
		}
		if len(dead) == 0 {
			return false
		}
		sort.Slice(dead, func(i, j int) bool { return dead[i].ID < dead[j].ID })
		begin(config.LichRaiseTicks, dead[0].Position, nil)
		l.raiseCorpse = dead[0]
		l.warning(action, dead[0].Position, .9, config.LichCastEcho, false)
	case p.LichReap:
		// The expanding wave must leave a deliberate readable dodge cue,
		// even in the final tempo. Its front travels independently after release.
		l.set(action, w.Tick, config.LichReapTicks, l.boss.Position, h)
		l.warning(action, l.boss.Position, config.LichReapRadius, config.LichReapWaveTicks+config.LichReapWaveFade, false)
	case p.LichCollapse:
		q, r, ok := w.lichCollapsePoint()
		if !ok {
			return false
		}
		begin(config.LichCollapseTicks, q, nil)
		l.warning(action, q, r, 0, true)
	default:
		return false
	}
	return true
}

// The two small seals strike once. Keep a walkable exit along the cast
// axis and skip any seal that would land in a wall or a broken floor.
func (w *World) lichCurseFlanks() {
	l := w.lich
	floor := w.lichUniqueFloor(config.PlayerRadius)
	canEscape := func(exit p.Vec2) bool {
		if !uniqueClearLine(&floor, l.Target, exit) {
			return false
		}
		for _, z := range l.zones {
			if z.active && z.Kind == p.LichCollapse && combat.SegmentCircle(l.Target, exit, z.Position, z.Radius+config.PlayerRadius) {
				return false
			}
		}
		for _, e := range w.Enemies {
			if !e.Dead && e.RoomID == l.boss.RoomID && combat.SegmentCircle(l.Target, exit, e.Position, e.Radius+config.PlayerRadius) {
				return false
			}
		}
		return true
	}
	escape := false
	for _, sign := range []float32{-1, 1} {
		exit := l.Target.Add(l.Direction.Mul(sign * (config.LichCurseRadius + .4)))
		if canEscape(exit) {
			escape = true
			break
		}
	}
	if !escape {
		return
	}
	for _, sign := range []float32{-1, 1} {
		point := l.Target.Add(l.Direction.Perp().Mul(sign * config.LichCurseSideOffset))
		if !uniqueClearLine(&floor, l.Target, point) || !w.lichFree(point, config.LichCurseSideRadius, false) || w.lichOnCollapse(point, config.LichCurseSideRadius) {
			continue
		}
		l.warning(p.LichCurse, point, config.LichCurseSideRadius, config.LichCastEcho, false)
	}
}

func (w *World) lichTargetAlive(h *Player) bool {
	return h != nil && !h.Dead && h.RoomID == w.lich.boss.RoomID && (w.Players[h.ID] == h || w.Ghosts[h.ID] == h)
}
func (w *World) lichHurt(h *Player, damage float32, origin p.Vec2) bool {
	if !w.lichTargetAlive(h) || h.InvulnerableUntil > w.Time {
		return false
	}
	w.enemyHitAlong(w.lich.ID, h, damage, h.Position.Sub(origin))
	return true
}
func (w *World) lichControl(h *Player, kind p.Condition, source p.EntityID, ticks uint64) bool {
	l := w.lich
	if !w.lichTargetAlive(h) || h.InvulnerableUntil > w.Time || l.controlUntil[h] > w.Tick {
		return false
	}
	if !w.applyCondition(h, kind, source, ticks) {
		return false
	}
	l.controlUntil[h] = w.Tick + config.LichControlGap
	return true
}
func (w *World) lichHeal(amount float32) {
	l := w.lich
	heal := min(amount, l.healLeft, l.boss.MaxHP-l.boss.HP)
	if heal > 0 {
		l.healLeft -= heal
		l.boss.HP += heal
	}
}
func (w *World) lichSpawnServant(pos p.Vec2, revived bool) *Enemy {
	l := w.lich
	e := w.spawnEnemy(w.Dungeon.Room(l.boss.RoomID), dungeon.Spawn{Kind: p.SkeletonWarrior, Position: pos})
	hp := float32(config.LichSummonHP)
	if revived {
		hp *= .65
	}
	e.HP, e.MaxHP, e.Damage = hp, hp, config.LichSummonDamage
	// The boss owns control mechanics. Ordinary servant swings are
	// dangerous but do not add more repeatable stun or lunge combos.
	e.StunCooldown = 1e5
	e.LungeReadyAt = w.Time + 1e5
	e.State, e.PhaseTick = p.Emerging, w.Tick
	l.servants[e] = true
	return e
}
func (w *World) lichSpawnWardCleric(pos p.Vec2) *Enemy {
	l := w.lich
	e := w.spawnEnemy(w.Dungeon.Room(l.boss.RoomID), dungeon.Spawn{Kind: p.SkeletonCleric, Position: pos})
	e.HP, e.MaxHP, e.Damage = config.LichWardClericHP, config.LichWardClericHP, config.LichWardClericDamage
	e.HealCharges, e.HealCooldown = config.LichWardHealCount, 0
	if l.soloCampaign {
		e.HP, e.MaxHP, e.HealCharges = config.LichSoloWardClericHP, config.LichSoloWardClericHP, config.LichSoloWardHealCount
	}
	e.State, e.PhaseTick = p.Emerging, w.Tick
	l.wardClerics[e] = 0
	return e
}

// A real channel, not passive regeneration: interrupt one cast by enough
// damage, stun or death. The finite successful-cast budget never refreshes.
func (w *World) lichWardDamage(e *Enemy, loss float32) {
	l := w.lich
	amount, ward := l.wardClerics[e]
	if !ward || e.Dead || e.State != "heal" || loss <= 0 {
		return
	}
	amount += loss
	if amount >= config.LichWardHealInterrupt {
		e.interrupt(w.Tick)
		e.HealCooldown = config.LichWardHealCooldown
		amount = 0
	}
	l.wardClerics[e] = amount
}

// During the first portion of this cast the staff and actual ground cue
// follow the selected living hero. At the advertised lock tick they commit
// to the same legal, modestly led ground point. Subsequent switches of
// direction or dashes evade it; nothing tracks the player after lock.
func (w *World) lichTrackPrison() {
	l := w.lich
	if l == nil || l.Action != p.LichPrisonCast || l.PrisonLock == 0 || w.Tick > l.PrisonLock {
		return
	}
	h := l.target
	if !w.lichTargetAlive(h) || w.Players[h.ID] != h {
		return
	}
	point := h.Position
	if w.Tick == l.PrisonLock {
		lead := h.Velocity.Mul(float32(l.End-w.Tick) / p.TickRate)
		if lead.Length() > config.LichPrisonLeadMax {
			lead = lead.Normalize().Mul(config.LichPrisonLeadMax)
		}
		// Use the wall-clipped legal hero-size path, not a prediction
		// through a prop, door or across another room.
		point = w.Dungeon.Move(h.Position, lead, config.PlayerRadius)
		if w.Dungeon.FindRoom(point) != l.boss.RoomID || !w.Dungeon.CanOccupy(point, config.PlayerRadius) {
			point = h.Position
		}
	}
	l.Target = point
	if dir := point.Sub(l.Origin).Normalize(); dir != (p.Vec2{}) {
		l.Direction = dir
	}
	l.boss.Aim = l.boss.Position.Add(l.Direction)
	for i := range l.zones {
		z := &l.zones[i]
		if z.Kind == p.LichPrisonCast && z.Start == l.Start && !z.active {
			z.Position = point
		}
	}
}

func (w *World) lichPrisonImpact() bool {
	l := w.lich
	h := l.target
	if h == nil || w.Players[h.ID] != h || !w.lichTargetAlive(h) || h.Position.Distance(l.Target) > config.LichPrisonRadius || h.InvulnerableUntil > w.Time || h.AvatarUntil > w.Time || w.immune(h) || l.controlUntil[h] > w.Tick || h.conditions.Active(p.Root, w.Tick) {
		return false
	}
	dir := h.Aim.Normalize()
	if dir == (p.Vec2{}) {
		dir = l.boss.Position.Sub(h.Position).Normalize()
	}
	if dir == (p.Vec2{}) {
		dir = p.Vec2{X: 1}
	}
	// An attackable gate is within reach of all three classes even if
	// the hero stands alone. Aim and SwarmPoint identify the cage centre.
	for _, angle := range [...]float32{0, .39, -.39, .79, -.79, 1.18, -1.18, 1.57, -1.57, 1.96, -1.96, 2.36, -2.36, 2.75, -2.75, math.Pi} {
		axis := combat.Rotate(dir, angle)
		pos := h.Position.Add(axis.Mul(config.LichPrisonSocket))
		if !w.lichFree(pos, config.LichPrisonBody, true) || !w.lichRayClear(h.Position, pos) {
			continue
		}
		e := w.spawnEnemy(w.Dungeon.Room(l.boss.RoomID), dungeon.Spawn{Kind: p.LichPrison, Position: pos})
		e.Aim, e.SwarmPoint, e.PhaseTick = h.Position, h.Position, w.Tick
		if !w.lichControl(h, p.Root, e.ID, config.LichPrisonHold) {
			delete(w.Enemies, e.ID)
			return false
		}
		l.prisons[e.ID] = lichPrison{entity: e, captive: h, end: w.Tick + config.LichPrisonHold}
		return true
	}
	return false
}
func (w *World) lichZoneImpact(z *lichZone) {
	l := w.lich
	for _, h := range w.targets() {
		if !w.lichTargetAlive(h) || h.Position.Distance(z.Position) > z.Radius {
			continue
		}
		switch z.Kind {
		case p.LichCurse:
			if w.Dungeon.LineClear(z.Position, h.Position) && w.lichHurt(h, config.LichCurseDamage, z.Position) && !h.Dead {
				if l.Phase == 1 {
					w.lichControl(h, p.Fear, l.ID, config.LichCurseFear)
				} else {
					w.lichControl(h, p.Silence, l.ID, config.LichCurseSilence)
				}
			}
		case p.LichCollapse:
			w.lichHurt(h, config.LichCollapseDamage, z.Position)
		}
	}
}
func (w *World) lichTickZones(before map[*Player]p.Vec2) {
	l := w.lich
	kept := l.zones[:0]
	type pulseHit struct {
		damage float32
		origin p.Vec2
	}
	hits := map[*Player]pulseHit{}
	for _, z := range l.zones {
		if z.End != 0 && w.Tick >= z.End {
			continue
		}
		if z.active && z.Kind == p.LichReap {
			w.lichReapStep(&z, before)
		}
		if z.active && z.pulse && w.Tick >= z.nextPulse {
			dmg, period := float32(config.LichCursePulseDamage), uint64(config.LichCursePulse)
			if z.Kind == p.LichCollapse {
				dmg, period = config.LichCollapseDamage, config.LichCollapsePulse
			}
			z.nextPulse = w.Tick + period
			for _, h := range w.targets() {
				if w.lichTargetAlive(h) && h.Position.Distance(z.Position) <= z.Radius && (z.Kind == p.LichCollapse || w.Dungeon.LineClear(z.Position, h.Position)) && hits[h].damage < dmg {
					hits[h] = pulseHit{dmg, z.Position}
				}
			}
		}
		kept = append(kept, z)
	}
	l.zones = kept
	// Overlapping floor pulses are one hit, not a stacked burst from
	// several adjacent visual decorations.
	for _, h := range w.targets() {
		if hit, ok := hits[h]; ok {
			w.lichHurt(h, hit.damage, hit.origin)
		}
	}
}
func (w *World) lichImpact() {
	l := w.lich
	action := l.Action
	recover := config.LichVolleyRecover
	success := true
	switch action {
	case p.LichVolley:
		l.volleys[l.Start] = map[*Player]bool{}
		for i := 0; i < config.LichVolleyCount; i++ {
			origin, direction, speed := combat.LichVolleyRay(&l.LichState, w.Dungeon, l.boss.RoomID, i)
			bolt := w.spawnProjectile(p.LichBolt, l.ID, true, origin, direction, speed, config.LichVolleyDamage, config.LichVolleyRadius, 2.4)
			bolt.lichVolley = l.Start
			bolt.Height = 1.38
		}
		l.volleyLeft = max(0, l.volleyLeft-1)
	case p.LichCurse:
		recover = config.LichCurseRecover
	case p.LichTeleport:
		recover = config.LichTeleportRecover
		if w.lichFree(l.Target, l.boss.Radius, true) && !w.lichOnCollapse(l.Target, l.boss.Radius) {
			l.boss.Position = l.Target
			l.boss.Aim = l.Target.Add(l.Direction)
		} else {
			success = false
		}
	case p.LichCrystals:
		recover = config.LichCrystalRecover
		for _, q := range l.castPositions {
			if w.lichFree(q, config.LichCrystalRadius, false) {
				e := w.spawnEnemy(w.Dungeon.Room(l.boss.RoomID), dungeon.Spawn{Kind: p.LichCrystal, Position: q})
				l.crystals[e] = true
			}
		}
		w.lichShield()
		for _, q := range l.wardPositions {
			if w.lichFree(q, config.Monsters[p.SkeletonCleric].Radius, false) {
				w.lichSpawnWardCleric(q)
			}
		}
	case p.LichSummon:
		recover = config.LichSummonRecover
		for _, q := range l.castPositions {
			if l.summonsMade >= config.LichSummonLimit || w.lichLivingMinions() >= config.LichSummonAlive {
				break
			}
			l.summonsMade++ // even a blocked summon consumes a finite attempt
			if w.lichFree(q, config.Monsters[p.SkeletonWarrior].Radius, true) {
				w.lichSpawnServant(q, false)
			}
		}
	case p.LichDrain:
		recover = config.LichDrainRecover
		h := l.target
		if w.lichTargetAlive(h) && h.Position.Distance(l.boss.Position) <= config.LichDrainRange && w.Dungeon.LineClear(l.boss.Position, h.Position) && w.lichHurt(h, config.LichDrainDamage, l.boss.Position) {
			w.lichHeal(config.LichDrainHeal)
		} else {
			success = false
		}
	case p.LichPrisonCast:
		recover = config.LichPrisonRecover
		success = w.lichPrisonImpact()
	case p.LichRaise:
		recover = config.LichRaiseRecover
		l.raisesMade++
		if e := l.raiseCorpse; e != nil && e.Dead && !e.consumed && w.lichFree(e.Position, e.Radius, true) {
			e.consumed = true
			w.lichSpawnServant(e.Position, true)
		} else {
			success = false
		}
	case p.LichReap:
		recover = config.LichReapRecover
	case p.LichCollapse:
		recover = config.LichCollapseRecover
		l.collapsed++
	case p.LichGrasp, p.LichThread:
		ticks, ok := w.lichUniqueImpact(action)
		l.recover(w.Tick, ticks, ok)
		return
	}
	if success {
		for i := range l.zones {
			z := &l.zones[i]
			if z.Start != l.Start || (z.Kind != action && !(action == p.LichCrystals && z.Kind == p.LichSummon)) || z.active {
				continue
			}
			z.active = true
			if z.Kind == p.LichCollapse {
				z.nextPulse = w.Tick + config.LichCollapsePulse
			} else {
				z.nextPulse = w.Tick + config.LichCursePulse
			}
			if z.Kind == p.LichReap {
				// At launch the front is at the caster, not at full radius.
				z.waveHit = map[*Player]bool{}
				w.lichReapStep(z, nil)
			} else {
				w.lichZoneImpact(z)
			}
		}
	} else {
		l.cancelCue()
	}
	duration := config.LichTempo(l.Phase, uint64(recover))
	if action == p.LichVolley && l.volleyLeft > 0 {
		duration = config.LichVolleyBurstRecover(l.Phase)
	}
	l.recover(w.Tick, duration, success)
}
