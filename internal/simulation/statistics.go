package simulation

import (
	p "dungeonforge/internal/protocol"
	"maps"
	"sort"
)

func (h *Player) credit(id p.SkillID, v p.SkillStats) {
	if h == nil || h.Owner != 0 || h.Decoy {
		return
	}
	if h.stats.Skills == nil {
		h.stats.Skills = make(map[p.SkillID]p.SkillStats)
	}
	entry := h.stats.Skills[id]
	for _, s := range []*p.SkillStats{&entry, &h.stats.SkillStats} {
		s.Casts += v.Casts
		s.Kills += v.Kills
		s.Damage += v.Damage
		s.Healing += v.Healing
		s.Blocked += v.Blocked
	}
	h.stats.Skills[id] = entry
}

func (w *World) contributor(id p.EntityID) *Player {
	if h := w.Players[id]; h != nil {
		return h
	}
	for _, h := range w.saved {
		if h.ID == id {
			return h
		}
	}
	return nil
}

func (h *Player) creditHit(e *Enemy, skill p.SkillID, amount float32) {
	if amount <= 0 {
		return
	}

	if h == nil {
		return
	}
	v := p.SkillStats{Damage: amount}
	switch e.Kind {
	case p.Morgrave, p.Lich:
		h.stats.BossDamage += amount
	case p.LichAnchor, p.LichCrystal, p.LichPrison, p.SummonAltar:
		h.credit(skill, v)
		return
	}
	if e.HP <= 0 {
		v.Kills++
		if e.Kind == p.Mimic {
			h.stats.Mimics++
		}
	}
	h.credit(skill, v)
}

// StartRunStats excludes time and practice casts in the ready lobby.
func (w *World) StartRunStats() {
	w.runStart = w.Time
	for _, h := range w.Players {
		h.stats = p.HeroStats{}
	}
	for _, h := range w.saved {
		h.stats = p.HeroStats{}
	}
}
func (w *World) runStats() *p.RunStats {
	if !w.Victory && !w.Defeat || w.practice != nil {
		return nil
	}
	result := w.totals
	result.Seconds = int(max(0, w.Time-w.runStart))
	add := func(h *Player) {
		if h.Owner != 0 || h.Decoy {
			return
		}
		v := h.stats
		v.ID, v.Name, v.Class = h.ID, h.Name, h.Class
		v.Skills = maps.Clone(v.Skills)
		result.Heroes = append(result.Heroes, v)
	}
	for _, h := range w.Players {
		add(h)
	}
	for _, h := range w.saved {
		add(h)
	}
	sort.Slice(result.Heroes, func(i, j int) bool { return result.Heroes[i].ID < result.Heroes[j].ID })
	return &result
}

func (w *World) restoreHP(caster, target *Player, amount float32, skill p.SkillID) float32 {
	before := target.Resources.HP
	target.Resources.HP = min(target.Resources.MaxHP, before+amount)
	actual := max(0, target.Resources.HP-before)
	if actual > 0 && target.Owner == 0 && !target.Decoy {
		caster.credit(skill, p.SkillStats{Healing: actual})
	}
	return actual
}
