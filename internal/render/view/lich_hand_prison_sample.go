package view

import p "dungeonforge/internal/protocol"

// The primary hand still defines the cast's exact lifetime; all additional
// paths share that cast ID. Never show a later packet's hands early or
// resurrect them after an interrupted primary cast.
func copyLichHandGroup(s, a, b *p.LichState) {
	s.Hands = nil
	if s.Hand == nil {
		return
	}
	for _, k := range []*p.LichState{b, a} {
		if k != nil && k.Hand != nil && k.Hand.Start == s.Hand.Start && len(k.Hands) > 0 {
			s.Hands = append([]p.LichHandState(nil), k.Hands...)
			return
		}
	}
}

// A prison warning follows the tracked target only until its authoritative
// lock tick. Merge the old/new same-cast warning on the buffered clock;
// never paint two simultaneous cages just because its center has moved.
func samplePrisonCue(s, a, b *p.LichState, t float64, t0, t1 uint64) {
	if a == nil || b == nil || s.PrisonLock == 0 {
		return
	}
	for i, z := range s.Zones {
		if z.Kind != p.LichPrisonCast {
			continue
		}
		var old, latest *p.LichZone
		for j := range a.Zones {
			if a.Zones[j].Kind == z.Kind && a.Zones[j].Start == z.Start {
				old = &a.Zones[j]
				break
			}
		}
		for j := range b.Zones {
			if b.Zones[j].Kind == z.Kind && b.Zones[j].Start == z.Start {
				latest = &b.Zones[j]
				break
			}
		}
		if old == nil || latest == nil {
			continue
		}
		end := min(float64(t1), float64(s.PrisonLock))
		pos := latest.Position
		if end > float64(t0) && t < end {
			pos = lerp(old.Position, latest.Position, float32(max(0, min(1, (t-float64(t0))/(end-float64(t0))))))
		}
		s.Zones[i].Position = pos
		if s.Action == p.LichPrisonCast {
			s.Target = pos
			if dir := pos.Sub(s.Origin).Normalize(); dir.Length() > .001 {
				s.Direction = dir
			}
		}
	}
}

// Prison is a physical attackable entity. The latest wire packet can
// contain a new cage before the buffered display clock reaches its spawn.
func sampleLichPrisons(before p.Snapshot, out *p.Snapshot, now float64) {
	prisons := out.Enemies[:0]
	for _, e := range out.Enemies {
		if e.Kind != p.LichPrison {
			prisons = append(prisons, e)
			continue
		}
		if e.PhaseTick > 0 && now < float64(e.PhaseTick) {
			for _, old := range before.Enemies {
				if old.ID == e.ID && old.Kind == p.LichPrison && !old.Dead {
					prisons = append(prisons, old)
					break
				}
			}
			continue
		}
		if !e.Dead {
			prisons = append(prisons, e)
		}
	}
	out.Enemies = prisons
}
