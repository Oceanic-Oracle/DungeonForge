package view

import p "dungeonforge/internal/protocol"

// The live area is immediately known (allowing a brief visual-only windup
// while the buffered actor clock precedes CastTick). At the other end of the
// buffer, retain the previous presentation until its real lifetime expires.
// Never synthesize a cast from a cooldown, or revive a stale expired event.
func sampleShoutAreas(previous p.Snapshot, result *p.Snapshot) {
	now := result.SwarmTick
	if now <= 0 {
		now = float64(result.Tick) + float64(result.FrameOffset)*p.TickRate
	}
	// Preserve the authoritative slice for every other skill and never
	// mutate the source snapshots (which may be sampled multiple times).
	for _, area := range previous.Areas {
		if area.Skill != p.Shout || area.Owner == 0 || now >= float64(area.Until)*p.TickRate {
			continue
		}
		found := false
		for _, current := range result.Areas {
			if current.Skill == p.Shout && current.CastTick == area.CastTick && current.Center == area.Center {
				found = true
				break
			}
		}
		if found {
			continue
		}
		result.Areas = append(append([]p.Area(nil), result.Areas...), area)
	}
}
