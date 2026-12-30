package simulation

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Only one passive can own this state at a time.
type passiveCombat struct {
	wound countercutWound
	until float32
	hits  int
}

func (w *World) passiveActive(h *Player) bool {
	return h != nil && !h.Dead && (w.participants[h] || w.practice != nil && h.RoomID == "yard" && !w.practice.allies[h.ID])
}

func (w *World) passive(h *Player, id p.PassiveID) float32 {
	if !w.passiveActive(h) || h.awakening.Current.ID != id {
		return 0
	}
	return c.PassiveValues[id][h.awakening.Current.Level-1]
}

func (w *World) passiveDash(h *Player) {
	if w.passive(h, c.Rush) > 0 {
		h.passive.until = w.Time + c.RushWindow
	}
	if seconds := w.passive(h, c.Roll); seconds > 0 && h.equipped(p.PowerShot) {
		h.Cooldowns[p.PowerShot] = max(0, h.Cooldowns[p.PowerShot]-seconds)
	}
}

func (w *World) swingBonus(h *Player, count int) float32 {
	if count >= c.CrowdTargets {
		h.restoreMana(w.passive(h, c.Crowd))
	}
	if h.passive.until <= w.Time {
		return 0
	}
	if bonus := w.passive(h, c.Counter); bonus > 0 {
		h.passive.until = 0
		return bonus
	}
	return w.passive(h, c.Rush)
}

func (h *Player) restoreMana(amount float32) {
	if amount > 0 {
		h.Resources.Mana = min(h.Resources.MaxMana, h.Resources.Mana+amount)
	}
}

func (w *World) shotBonus(h *Player, e *Enemy) float32 {
	if !w.passiveActive(h) {
		return 0
	}
	switch id := h.awakening.Current.ID; id {
	case c.Prey:
		if e.SlowUntil > w.Time || e.RootUntil > w.Time {
			return w.passive(h, id)
		}
	case c.FarAim:
		if e.Position.Distance(h.Position) >= c.AimDistance {
			return w.passive(h, id)
		}
	case c.Rhythm:
		if advance(&h.passive.hits, c.RhythmPeriod) {
			h.restoreMana(w.passive(h, id))
		}
	case c.Blessing:
		if h.passive.until > w.Time {
			h.passive.until = 0
			return w.passive(h, id)
		}
	case c.Flame:
		if e.BurnUntil > w.Time {
			return w.passive(h, id)
		}
	}
	return 0
}

func (w *World) healSpell(caster, target *Player, amount float32) float32 {
	return w.healWith(caster, target, amount, p.Heal)
}
func (w *World) healWith(caster, target *Player, amount float32, skill p.SkillID) float32 {
	r := &target.Resources
	before := r.HP
	if before*100 <= r.MaxHP*c.HopeHP {
		amount *= 1 + w.passive(caster, c.Hope)
	}
	return w.restoreHP(caster, target, amount, skill)

}
