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
	players     []p.PlayerState
	projectiles []p.ProjectileState
	ready       bool
}

func (a *actionSounds) join(s p.Snapshot) {
	a.tick, a.players, a.projectiles, a.ready = s.Tick, s.Players, s.Projectiles, true
}

type actionCue struct {
	id       cueID
	position p.Vec2
	level    float32
}

func (a *actionSounds) observe(s p.Snapshot, emit func(actionCue)) {
	if !a.ready {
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
		if impact := weaponImpact(e); !e.Dead && impact > 3 && impact-3 > a.tick && impact-3 <= s.Tick && s.Tick <= impact {
			emit(actionCue{"swing", e.Position, .26})
		}
	}
	for _, shot := range s.Projectiles {
		if !shot.Hostile {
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
		if hit.Sword != nil || hit.Tick <= a.tick || hit.Tick > s.Tick || s.Tick-hit.Tick > 2*p.SnapshotEvery {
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
	case p.Spearman:
		if wind, active := config.SpearTiming(e.State); active > 0 {
			return e.PhaseTick + uint64(wind)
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
			r.melee.play(meleeCue{kind, int(s.Tick % 2), c.level, pan})
		default:
			pitch := .97 + .01*float32(s.Tick%7)
			a.play(c.id, c.level*a.combatGain, pan, pitch)
		}
	}
}
