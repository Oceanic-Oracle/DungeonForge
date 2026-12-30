package simulation

import (
	"sort"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Lich encounter data is entirely authoritative. References to affected
// heroes use their persistent *Player object, not their transient network ID.
type lichFight struct {
	p.LichState
	boss                               *Enemy
	target                             *Player
	nextCast, volleyLeft               int
	glideSerial                        int
	glideRetreated                     bool
	phase2ThreadShown                  bool
	lastThreadStart                    uint64
	unique                             lichUnique
	zones                              []lichZone
	castPositions, wardPositions       []p.Vec2
	raiseCorpse                        *Enemy
	crystals                           map[*Enemy]bool
	servants                           map[*Enemy]bool
	wardClerics                        map[*Enemy]float32
	prisons                            map[p.EntityID]lichPrison
	controlUntil                       map[*Player]uint64
	volleys                            map[uint64]map[*Player]bool
	summonsMade, raisesMade, collapsed int
	drainDamage, healLeft              float32
	party                              int
	soloCampaign                       bool
}
type lichZone struct {
	p.LichZone
	active    bool
	pulse     bool
	nextPulse uint64
	waveHit   map[*Player]bool
}
type lichPrison struct {
	entity  *Enemy
	captive *Player
	end     uint64
}

func (l *lichFight) snapshot() *p.LichState {
	s := l.LichState
	if l.Hand != nil {
		hand := *l.Hand
		s.Hand = &hand
	}
	s.Hands = append([]p.LichHandState(nil), l.Hands...)
	if l.Thread != nil {
		thread := *l.Thread
		s.Thread = &thread
	}
	if l.target != nil {
		s.TargetID = l.target.ID
	}
	s.Zones = make([]p.LichZone, 0, len(l.zones))
	for _, z := range l.zones {
		s.Zones = append(s.Zones, z.LichZone)
	}
	s.Summons = nil
	for e := range l.servants {
		if !e.Dead {
			s.Summons = append(s.Summons, e.ID)
		}
	}
	for e := range l.wardClerics {
		if !e.Dead {
			s.Summons = append(s.Summons, e.ID)
		}
	}
	sort.Slice(s.Summons, func(i, j int) bool { return s.Summons[i] < s.Summons[j] })
	return &s
}
func (l *lichFight) set(action p.LichAction, tick, duration uint64, at p.Vec2, target *Player) {
	l.Action, l.Start, l.End, l.Contact = action, tick, tick+duration, 0
	l.PrisonLock = 0
	if action != p.LichVolley {
		l.volleyLeft = 0
	}
	l.LastAction = ""
	l.Origin, l.Target = l.boss.Position, at
	l.Direction = at.Sub(l.Origin).Normalize()
	if l.Direction == (p.Vec2{}) {
		l.Direction = l.boss.Aim.Sub(l.Origin).Normalize()
	}
	if l.Direction == (p.Vec2{}) {
		l.Direction = p.Vec2{Y: 1}
	}
	l.boss.Aim = l.Origin.Add(l.Direction)
	l.boss.Velocity = p.Vec2{}
	l.target, l.TargetID = target, 0
	if target != nil {
		l.TargetID = target.ID
		l.boss.TargetID = target.ID
	}
	l.castPositions = nil
	l.wardPositions = nil
	l.raiseCorpse = nil
	l.drainDamage = 0
}
func (l *lichFight) recover(tick, duration uint64, success bool) {
	l.LastAction, l.Action = l.Action, p.LichRecover
	l.Start, l.End, l.Contact = tick, tick+duration, 0
	if success {
		l.Contact = tick
	}
	l.boss.Velocity = p.Vec2{}
}
func (l *lichFight) warning(kind p.LichAction, pos p.Vec2, radius float32, life uint64, pulse bool) {
	end := l.End + life
	if kind == p.LichCollapse {
		end = 0
	}
	l.zones = append(l.zones, lichZone{LichZone: p.LichZone{Kind: kind, Position: pos, Radius: radius, Start: l.Start, Impact: l.End, End: end}, pulse: pulse})
}
func (l *lichFight) cancelCue() {
	kept := l.zones[:0]
	for _, z := range l.zones {
		if z.active || z.Start != l.Start {
			kept = append(kept, z)
		}
	}
	l.zones = kept
}
func (w *World) startLich(room *dungeon.Room, e *Enemy) {
	n := 0
	for _, h := range w.sortedPlayers() {
		if !h.Dead {
			n++
		}
	}
	n = max(1, n)
	e.MaxHP = config.LichHP * (1 + float32(n-1)*config.LichExtra)
	if w.campaignProgression {
		e.MaxHP = float32(config.LichHP + (n-1)*config.MazeLichPerAlly)
	}
	e.HP = e.MaxHP
	l := &lichFight{boss: e, LichState: p.LichState{ID: e.ID, Phase: 1, PhaseStart: w.Tick}, party: n, healLeft: config.LichHealBudget, crystals: map[*Enemy]bool{}, servants: map[*Enemy]bool{}, wardClerics: map[*Enemy]float32{}, prisons: map[p.EntityID]lichPrison{}, controlUntil: map[*Player]uint64{}, volleys: map[uint64]map[*Player]bool{}}
	// A co-op expedition with one survivor is still a co-op expedition.
	// The initial occupied slots are locked for the whole run; training and
	// independent scenario fixtures retain their exact prior boss timings.
	l.soloCampaign = w.campaignProgression && w.practice == nil && w.expeditionSize() == 1 && len(w.Players) == 1
	w.lich = l
	if l.soloCampaign && !w.cryptPrepared && room.Role == dungeon.RoleFinal && room.Visited && room.State == dungeon.RoomActive && w.cryptKey != nil && w.cryptKey.Collected && w.Dungeon.CampaignBossReady(room) && !w.Defeat && !w.Victory {
		for _, h := range w.Players {
			if h.Dead || h.Resources.HP <= 0 || !w.participants[h] || h.RoomID != room.ID || !room.Bounds.Contains(h.Position) {
				continue
			}
			// Once on the legitimate crypt entrance, not a repeatable heal.
			w.cryptPrepared = true
			r := &h.Resources
			next := min(r.MaxHP*config.LichSoloPreparationCap, r.HP+r.MaxHP*config.LichSoloPreparation)
			if next > r.HP {
				r.HP = next
				w.emit(p.Event{Kind: p.EventInfo, PlayerID: h.ID, TargetID: h.ID, RoomID: room.ID, Text: h.Name + " catches breath before the Lich"})
			}
		}
	}
	// The room is already active and sealed, but the spectral body
	// cannot yet be hit, targeted, obstruct a projectile or attack.
	// The ordinary Emerging state is non-targetable for every weapon
	// and skill; Lich is anchored so the generic horde reveal never
	// advances this body on its own shorter timer.
	l.IntroStart, l.IntroEnd = w.Tick, w.Tick+config.LichIntroTicks
	// Materialize facing the real entrance party, not an arbitrary
	// compass direction from the spawn template. The anchor stays fixed.
	facing := e.Position
	for _, h := range w.sortedPlayers() {
		if !h.Dead && h.RoomID == room.ID {
			facing = h.Position
			break
		}
	}
	l.set(p.LichIntro, w.Tick, config.LichIntroTicks, facing, nil)
	e.State, e.PhaseTick = p.Emerging, w.Tick
	if w.practice != nil {
		switch w.practice.LichPhase {
		case 2:
			l.Phase = 2
			e.HP = e.MaxHP * (config.LichSecond - .001)
		case 3:
			l.Phase = 3
			e.HP = e.MaxHP * (config.LichThird - .001)
		}
	}
}

// Called before the first player attack or projectile of this server
// tick. An exact IntroEnd reveal is immediately targetable on all clients
// and the first cast cannot steal a tick during the materialization.
func (w *World) advanceLichIntro() {
	l := w.lich
	if l == nil || l.boss.Dead || l.Action != p.LichIntro || w.Tick < l.IntroEnd {
		return
	}
	l.boss.State, l.boss.PhaseTick = "", w.Tick
	l.set(p.LichIdle, w.Tick, config.LichRevealPause, l.boss.Position, nil)
	// Training chooses the requested phase/HP from the entrance, then
	// opens with exactly that phase's ordinary entry spell at reveal.
	// The real fight starts in its usual neutral first-phase stance.
	if l.Phase == 2 {
		w.lichBegin(p.LichCrystals)
	} else if l.Phase == 3 {
		w.lichBegin(p.LichCollapse)
	}
}

func (w *World) lichPhase() {
	l := w.lich
	if l == nil || l.boss.Dead || l.Action == p.LichIntro {
		return
	}
	next := 1
	if l.boss.HP <= l.boss.MaxHP*config.LichSecond {
		next = 2
	}
	if l.boss.HP <= l.boss.MaxHP*config.LichThird {
		next = 3
	}
	if next <= l.Phase {
		return
	}
	l.cancelCue()
	w.lichCancelUnique()
	l.Phase, l.nextCast, l.PhaseStart, l.volleyLeft = next, 0, w.Tick, 0
	if next == 2 {
		if w.lichBegin(p.LichCrystals) {
			return
		}
	} else {
		// A single large blow can cross both thresholds. Never leave skipped
		// (or previously defeated) crystals shielding the last phase.
		for e := range l.crystals {
			if !e.Dead {
				e.Dead = true
				e.HP = 0
				e.PhaseTick = w.Tick
				e.State = "dead"
			}
		}
		l.Immune = false
		if w.lichBegin(p.LichCollapse) {
			return
		}
	}
	l.set(p.LichIdle, w.Tick, config.LichTransitionRecover, l.boss.Position, nil)
}
func (w *World) lichShield() bool {
	l := w.lich
	if l == nil {
		return false
	}
	l.Immune = false
	for e := range l.crystals {
		if !e.Dead && w.Enemies[e.ID] == e {
			l.Immune = true
			break
		}
	}
	return l.Immune
}
func (w *World) lichDamageBoss(loss float32) {
	l := w.lich
	if l == nil || l.boss.Dead {
		return
	}
	w.lichPhase()
	if l.Action != p.LichDrain {
		return
	}
	l.drainDamage += loss
	need := float32(config.LichDrainInterruptDamage + (l.party-1)*config.LichDrainInterruptExtra)
	if l.drainDamage >= need {
		l.cancelCue()
		l.recover(w.Tick, config.LichDrainInterruptRecover, false)
	}
}
func (w *World) lichReleasePrison(id p.EntityID) {
	l := w.lich
	if l == nil {
		return
	}
	binding, ok := l.prisons[id]
	if !ok {
		return
	}
	h := binding.captive
	if h != nil && h.conditions[p.Root].Source == id {
		w.removeCondition(h, p.Root)
	}
	e := binding.entity
	if e != nil && !e.Dead {
		e.Dead = true
		e.HP = 0
		e.PhaseTick = w.Tick
		e.State = "dead"
	}
	delete(l.prisons, id)
}
func (w *World) lichPrune() {
	l := w.lich
	for id, b := range l.prisons {
		if b.entity.Dead || b.captive.Dead || w.Tick >= b.end || b.captive.conditions[p.Root].Source != id || !b.captive.conditions.Active(p.Root, w.Tick) {
			w.lichReleasePrison(id)
		}
	}
	for cast := range l.volleys {
		// Flight life is 2.4s; keep enough time for every shot in the fan.
		if w.Tick-cast > 150 {
			delete(l.volleys, cast)
		}
	}
	w.lichShield()
}
func (w *World) lichLivingMinions() int {
	n := 0
	for e := range w.lich.servants {
		if !e.Dead {
			n++
		}
	}
	return n
}
func (w *World) lichOwns(e *Enemy) bool {
	if w.lich == nil {
		return false
	}
	_, ward := w.lich.wardClerics[e]
	return ward || w.lich.servants[e] || w.lich.crystals[e] || w.lichUniqueOwns(e)
}
func (w *World) lichTargets() []*Player {
	l := w.lich
	var out []*Player
	for _, h := range w.sortedPlayers() {
		if !h.Dead && h.RoomID == l.boss.RoomID {
			out = append(out, h)
		}
	}
	return out
}
func (w *World) lichSelect(realOnly bool) *Player {
	l := w.lich
	l.boss.TargetCooldown = 0
	h := w.selectTarget(l.boss)
	if h != nil && (!realOnly || h.Owner == 0 && !h.Decoy) {
		return h
	}
	var best *Player
	distance := float32(1e9)
	for _, hero := range w.lichTargets() {
		if realOnly && (hero.Owner != 0 || hero.Decoy) {
			continue
		}
		if d := hero.Position.Distance(l.boss.Position); d < distance {
			distance, best = d, hero
		}
	}
	return best
}
func (w *World) lichNextCast() {
	l := w.lich
	patterns := [][]p.LichAction{
		{p.LichGlide, p.LichVolley, p.LichGrasp, p.LichCurse, p.LichGlide, p.LichVolley, p.LichTeleport},
		{p.LichGlide, p.LichThread, p.LichCurse, p.LichGrasp, p.LichSummon, p.LichVolley, p.LichTeleport, p.LichDrain, p.LichPrisonCast, p.LichRaise},
		// The final collapse entry is followed immediately by relocation,
		// not a whole stationary combo. Two displacement/reap sequences
		// per rotation prevent geared melee heroes from face-tanking a
		// static anchor through the entire short last stand.
		{p.LichTeleport, p.LichReap, p.LichVolley, p.LichGlide, p.LichGrasp, p.LichTeleport, p.LichThread, p.LichCollapse, p.LichReap, p.LichPrisonCast, p.LichCurse, p.LichDrain, p.LichVolley, p.LichRaise},
	}
	list := patterns[l.Phase-1]
	// Let the crystal/ward stage keep one visually distinct objective.
	// The first normal cast boundary after both wards fall introduces
	// the new severable tether, without interrupting an existing cue.
	if l.Phase == 2 && !l.phase2ThreadShown && !w.lichShield() {
		if w.lichBegin(p.LichThread) {
			if list[l.nextCast%len(list)] == p.LichThread {
				l.nextCast++
			}
			return
		}
	}
	for range len(list) {
		action := list[l.nextCast%len(list)]
		l.nextCast++
		if w.lichBegin(action) {
			return
		}
	}
	l.set(p.LichIdle, w.Tick, 10, l.boss.Position, nil)
}
func (w *World) resolveLich(before map[*Player]p.Vec2) {
	l := w.lich
	if l == nil || l.boss.Dead || l.Action == p.LichIntro {
		return
	}
	w.lichPhase()
	w.lichPrune()
	w.lichTrackPrison()
	w.lichTickZones(before)
	w.lichTickUnique(before)
	if l.Action == p.LichGlide {
		w.lichGlideStep()
	} else if l.Action == p.LichIdle || l.Action == p.LichRecover {
		w.lichLookAtTarget()
	}
	if w.Tick < l.End {
		return
	}
	switch l.Action {
	case p.LichGlide:
		// The planned path settles exactly at End; no extra idle wait.
		l.boss.Velocity = p.Vec2{}
		w.lichNextCast()
	case p.LichIdle, p.LichRecover:
		if l.Action == p.LichRecover && l.LastAction == p.LichVolley && l.volleyLeft > 0 {
			if h := w.lichVolleyTarget(); h != nil {
				w.lichLockVolley(h, true)
				return
			}
			l.volleyLeft = 0
		}
		if l.Action == p.LichRecover && l.soloCampaign {
			// Let the existing recovery animation end at its original
			// shared tick, then leave a brief neutral attack opportunity.
			var pause uint64
			switch l.LastAction {
			case p.LichCrystals:
				pause = config.LichSoloCrystalPause
			case p.LichTeleport, p.LichGrasp, p.LichThread, p.LichReap, p.LichDrain:
				if l.Contact != 0 {
					pause = config.LichSoloPause
				}
			}
			if pause != 0 {
				l.set(p.LichIdle, w.Tick, pause, l.boss.Position, nil)
				return
			}
		}
		w.lichNextCast()
	default:
		w.lichImpact()
	}
}
func (w *World) finishLich() {
	l := w.lich
	if l == nil {
		return
	}
	w.lichCancelUnique()
	for id := range l.prisons {
		w.lichReleasePrison(id)
	}
	// Remove all encounter-owned scenery creatures and minions. Retain the
	// dead Lich body only until the ordinary room/defeat cleanup, for visuals.
	for id, e := range w.Enemies {
		if e.RoomID == l.boss.RoomID && (e != l.boss || !e.Dead) {
			delete(w.Enemies, id)
		}
	}
	clear(w.Projectiles)
	clear(w.Traps)
	w.Areas = nil
	for _, h := range w.Players {
		for _, kind := range []p.Condition{p.Fear, p.Silence, p.Root} {
			if h.conditions[kind].Source == l.ID {
				w.removeCondition(h, kind)
			}
		}
	}
	for _, h := range w.saved {
		for _, kind := range []p.Condition{p.Fear, p.Silence, p.Root} {
			if h.conditions[kind].Source == l.ID {
				w.removeCondition(h, kind)
			}
		}
	}
	w.lich = nil
}
