package view

import p "dungeonforge/internal/protocol"

// LichHitPresentation matches the visible recoil/anchor damage and HUD to
// the exact buffered contact. No action validation, damage or input is
// changed; the latest server packet remains immutable.
func (i *Interpolator) LichHitPresentation(s p.Snapshot) p.Snapshot {
	if i == nil || !i.ready || s.SwarmTick <= 0 || i.latest.Tick != s.Tick || i.latest.RunID != s.RunID || i.latest.Training.Epoch != s.Training.Epoch {
		return s
	}
	hidden := map[p.EntityID]float32{}
	target := func(id p.EntityID) bool {
		for _, list := range [][]p.EnemyState{i.latest.Enemies, i.previous.Enemies, s.Enemies} {
			for _, e := range list {
				if e.ID == id && (e.Kind == p.Lich || e.Kind == p.LichAnchor) {
					return true
				}
			}
		}
		return false
	}
	for _, h := range s.Hits {
		if target(h.TargetID) && float64(h.Tick)-float64(max(0, min(1, h.BossLead))) > s.SwarmTick {
			hidden[h.TargetID] += h.Damage
		}
	}
	if len(hidden) == 0 {
		return s
	}
	visible := make([]p.HitEffect, 0, len(s.Hits))
	for _, h := range s.Hits {
		if _, ok := hidden[h.TargetID]; ok && float64(h.Tick)-float64(max(0, min(1, h.BossLead))) > s.SwarmTick {
			continue
		}
		visible = append(visible, h)
	}
	s.Hits = visible
	s.Enemies = append([]p.EnemyState(nil), s.Enemies...)
	for j := range s.Enemies {
		e := &s.Enemies[j]
		if damage, ok := hidden[e.ID]; ok {
			// Start at actual latest HP even if the body sampler already
			// restored a pre-death pose; do not roll damage back twice.
			for _, latest := range i.latest.Enemies {
				if latest.ID != e.ID {
					continue
				}
				e.HP = min(e.MaxHP, latest.HP+damage)
				if latest.Dead && e.HP > 0 && e.Dead {
					e.Dead = false
					for _, before := range i.previous.Enemies {
						if before.ID == e.ID {
							e.State = before.State
							e.PhaseTick = before.PhaseTick
							break
						}
					}
				}
				break
			}
		}
	}
	return s
}
