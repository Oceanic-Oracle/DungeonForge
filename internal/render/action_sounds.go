package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Snapshot edges represent accepted actions, including remote players.
// The initial state is a baseline, never a backlog of sounds to replay.
type actionSounds struct {
	tick        uint64
	run, epoch  uint64
	areas       []p.Area
	players     []p.PlayerState
	projectiles []p.ProjectileState
	hits        []p.HitEffect
	ready       bool
}

func (a *actionSounds) join(s p.Snapshot) {
	a.run, a.epoch, a.areas = s.RunID, s.Training.Epoch, s.Areas
	a.tick, a.players, a.projectiles, a.ready = s.Tick, s.Players, s.Projectiles, true
	a.hits = s.Hits
}

type actionCue struct {
	id       cueID
	position p.Vec2
	level    float32
}

func (a *actionSounds) observe(s p.Snapshot, emit func(actionCue)) {
	if !a.ready || s.RunID != a.run || s.Training.Epoch != a.epoch {
		a.join(s)
		return
	}
	if s.Tick <= a.tick {
		return
	}
	defer a.join(s)
	if s.WaitingHost != 0 {
		return
	}
	if !s.Defeat && !s.Victory {
		a.areaSounds(s, emit)
	}
	for _, h := range s.Players {
		old, ok := soundPlayer(a.players, h.ID)
		if !ok || h.Dead {
			continue
		}
		for _, slot := range skillSlots {
			id := h.Skills[slot]
			if id == "" || h.Cooldowns[slot] <= 0 {
				continue
			}
			for _, prev := range skillSlots {
				if old.Skills[prev] == id && h.Cooldowns[slot] > old.Cooldowns[prev]+.001 {
					emit(actionCue{cueID(id), h.Position, .54})
					break
				}
			}
		}
		if h.DashCooldown > old.DashCooldown+.001 {
			emit(actionCue{dashCue, h.Position, .65})
		}
		// The ranger and cleric release at half the attack duration. A
		// point-blank projectile may already be gone from the next snapshot.
		if h.AttackPending && h.AttackDuration > 0 && (h.Class == p.Ranger || h.Class == p.Cleric) {
			elapsed := int64(math.Round(float64((h.AttackDuration - h.AttackStateLeft) * p.TickRate)))
			release := int64(s.Tick) - elapsed + int64(math.Ceil(float64(h.AttackDuration*p.TickRate*.5)-.0001))
			if release > int64(a.tick) && release <= int64(s.Tick) {
				id := bowCue
				if h.Class == p.Cleric {
					id = boltCue
				}
				emit(actionCue{id, h.Position, .58})
			}
		}
	}
	for _, e := range s.Enemies {
		if !e.Dead && a.fresh(e.PhaseTick, s.Tick) {
			switch e.State {
			case p.LifeDrain, p.RaiseDead:
				emit(actionCue{threadPulseCue, e.Position, .39})
			case config.KnightRiposte:
				emit(actionCue{scrapeCue, e.Position, .34})
			case config.GuardBash:
				emit(actionCue{scrapeCue, e.Position, .35})
			case config.GuardBreak:
				emit(actionCue{stoneImpactCue, e.Position, .39})
			case p.SickleCast:
				emit(actionCue{scrapeCue, e.Position, .42})
			case p.SickleCast + "_end":
				emit(actionCue{"swing", e.Position, .51})
			case p.SpiderLand:
				emit(actionCue{crushCue, e.Position, .36})
			case p.SpiderClimb:
				emit(actionCue{scrapeCue, e.Position, .25})
			case p.SpiderSpit:
				emit(actionCue{threadPulseCue, e.Position, .24})
			case p.MimicLeap:
				emit(actionCue{hostileCue, e.Position, .4})
			case p.CorpseBlast:
				emit(actionCue{hostileCue, e.SwarmPoint, .44})
			case p.CorpseBlast + "_end":
				emit(actionCue{stoneImpactCue, e.SwarmPoint, .62})
			case p.MimicBite, p.MimicSwallow:
				emit(actionCue{crushCue, e.Position, .48})
			case p.MimicPull:
				emit(actionCue{scrapeCue, e.Position, .28})
			}
		}
		if impact := weaponImpact(e); !e.Dead && impact > 3 && impact-3 > a.tick && impact-3 <= s.Tick && s.Tick <= impact {
			emit(actionCue{"swing", e.Position, .26})
		}
	}
	if s.Lure != nil && a.tick/(6*p.TickRate) != s.Tick/(6*p.TickRate) {
		emit(actionCue{scrapeCue, s.Lure.Position, .115})
	}
	for _, shot := range s.Projectiles {
		if !shot.Hostile || shot.Kind == p.FloorWeb {
			continue
		}
		fresh := true
		for _, prev := range a.projectiles {
			if prev.ID == shot.ID {
				fresh = false
				break
			}
		}
		if fresh {
			id := hostileCue
			if shot.Kind == p.Arrow || shot.Kind == p.Net {
				id = bowCue
			}
			emit(actionCue{id, shot.SpawnPosition, .32})
		}
	}
	for _, hit := range s.Hits {
		if hit.Sword != nil || !a.freshContact(hit, s.Tick) {
			continue
		}
		if _, ok := soundPlayer(s.Players, hit.TargetID); ok {
			id := hurtCue
			if hit.Absorbed > 0 && hit.Damage == 0 {
				id = armorCue
			} else if hit.Heavy {
				id = crushCue
			}
			emit(actionCue{id, hit.Position, .61})
		} else {
			// Use the material bank already used by the sword, with a gentler
			// attack for projectile and area contacts.
			emit(actionCue{cueID(meleeNames[contactSound(s, hit)]), hit.Position, .31})
		}
	}
}

func (a *actionSounds) fresh(event, now uint64) bool {
	return event > a.tick && event <= now && now-event <= 2*p.SnapshotEvery
}

// Immediate actions can resolve after a snapshot has been published, at
// that snapshot's tick. Only a new authoritative contact ID is eligible at
// that boundary. The original age window and reconnect baseline still apply.
func (a *actionSounds) freshContact(hit p.HitEffect, now uint64) bool {
	if hit.Tick != a.tick {
		return a.fresh(hit.Tick, now)
	}
	if hit.Tick > now || now-hit.Tick > 2*p.SnapshotEvery {
		return false
	}
	for _, prev := range a.hits {
		if prev.ID == hit.ID {
			return false
		}
	}
	return true
}

func (a *actionSounds) areaSounds(s p.Snapshot, emit func(actionCue)) {
	for _, pulse := range s.LightPulses {
		if pulse.Grant || !a.fresh(pulse.Tick, s.Tick) {
			continue
		}
		switch pulse.Skill {
		case p.Sanctuary:
			emit(actionCue{sanctuaryPulseCue, pulse.Center, .36})
		case p.HolyFire:
			emit(actionCue{fireImpactCue, pulse.Center, .43})
		}
	}
	for _, z := range s.Areas {
		switch z.Skill {
		case p.Rain:
			if s.Tick <= z.CastTick {
				continue
			}
			n := int((s.Tick - z.CastTick) / config.VolleyTicks)
			if n > 0 && n < z.VolleyCount && a.fresh(volleyTick(z, n), s.Tick) {
				emit(actionCue{rainImpactCue, z.Center, .51})
			}
		case p.Earthsplitter:
			for j, at := range z.Path {
				if a.fresh(z.CastTick+config.EruptionDelay(j), s.Tick) {
					emit(actionCue{stoneImpactCue, at, .42})
				}
				if z.StrongFinal && a.fresh(z.CastTick+config.EruptionDelay(2*len(z.Path)-1-j), s.Tick) {
					emit(actionCue{stoneImpactCue, at, .36})
				}
			}
		case p.JudgmentBell, p.VotiveThread, p.SeraphDescent:
			// These zones report completed beats, even when they miss.
			if z.VolleyCount == 0 || s.Tick-a.tick > 2*p.SnapshotEvery {
				continue
			}
			for _, prev := range a.areas {
				if prev.Skill != z.Skill || prev.Owner != z.Owner || prev.CastTick != z.CastTick || prev.VolleyCount >= z.VolleyCount {
					continue
				}
				id := threadPulseCue
				if z.Skill == p.JudgmentBell {
					id = bellImpactCue
				} else if z.Skill == p.SeraphDescent {
					id = wingBeatCue
					if z.VolleyCount == 3 {
						id = seraphImpactCue
					}
				}
				emit(actionCue{id, z.Center, .43})
				break
			}
		}
	}
	// Rain disappears on its last damage tick. Consult only the preceding
	// snapshot, so early removal cannot leave a timer running.
	for _, z := range a.areas {
		if z.Skill != p.Rain || z.VolleyCount <= 0 || !a.fresh(volleyTick(z, z.VolleyCount), s.Tick) {
			continue
		}
		if z.StrongFinal {
			emit(actionCue{rainFinalCue, z.Center, .64})
		} else {
			emit(actionCue{rainImpactCue, z.Center, .51})
		}
	}
}

// Start the rush of air three ticks before contact. A cancelled wind-up
// has no release; an evaded swing still moves air but produces no hit.
func weaponImpact(e p.EnemyState) uint64 {
	switch e.Kind {
	case p.SkeletonWarrior:
		switch e.State {
		case "attack":
			return e.PhaseTick + uint64(math.Ceil(.65*.6*p.TickRate))
		case "stun_attack":
			return e.PhaseTick + uint64(math.Ceil(.85*.6*p.TickRate))
		case "lunge":
			return e.PhaseTick + uint64(math.Ceil(float64(config.LungeImpact*p.TickRate)))
		}
	case p.PossessedKnight:
		if wind, active, _ := config.KnightTiming(e.State); active > 0 {
			return e.PhaseTick + uint64(wind+1)
		}
	case p.Shieldbearer:
		if e.State == config.GuardBash {
			return e.PhaseTick + config.GuardWindTicks + config.GuardDriveTicks - 1
		}
	case p.Spearman:
		if wind, active := config.SpearTiming(e.State); active > 0 {
			return e.PhaseTick + uint64(wind)
		}
	case p.Mimic:
		if e.State == p.MimicBite || e.State == p.MimicLeap {
			return e.ImpactTick
		}
	case p.Ghoul, p.Zombie:
		if e.State == "claw" || e.State == "claw_return" || e.State == "maul" || e.State == "leap" {
			return e.ImpactTick
		}
	}
	return 0
}

func soundPlayer(players []p.PlayerState, id p.EntityID) (p.PlayerState, bool) {
	for _, h := range players {
		if h.ID == id {
			return h, true
		}
	}
	return p.PlayerState{}, false
}

func (r *Renderer) playActions(s p.Snapshot, listener, right p.Vec2) {
	a := &r.sound
	if a.enter(s) {
		a.play(anvilCue, .78*a.uiGain, .5, 1)
	}
	if len(a.sounds) == 0 {
		a.events.join(s)
		return
	}
	// Keep the loudest instance of each cue and at most six per snapshot.
	var pending [6]actionCue
	count := 0
	a.events.observe(s, func(c actionCue) {
		c.level *= max(0, 1-c.position.Distance(listener)/meleeRange)
		if c.level <= 0 {
			return
		}
		for i := 0; i < count; i++ {
			if pending[i].id == c.id {
				if pending[i].level < c.level {
					pending[i] = c
				}
				return
			}
		}
		if count < len(pending) {
			pending[count] = c
			count++
			return
		}
		weakest := 0
		for i := range pending {
			if pending[i].level < pending[weakest].level {
				weakest = i
			}
		}
		if c.level > pending[weakest].level {
			pending[weakest] = c
		}
	})
	for _, c := range pending[:count] {
		pan := ratPan(right, c.position.Sub(listener))
		id, n := a.nextSound(c.id)
		switch c.id {
		case "metal", "flesh", "bone", "swing":
			kind := boneSound
			if c.id == "metal" {
				kind = metalSound
			} else if c.id == "flesh" {
				kind = fleshSound
			} else if c.id == "swing" {
				kind = swingSound
			}
			r.melee.play(meleeCue{kind, int(n % 2), c.level, pan})
		default:
			a.play(id, c.level*a.combatGain, pan, combatPitch(n))
		}
	}
}
