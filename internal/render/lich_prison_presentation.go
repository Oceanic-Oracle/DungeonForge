package render

import p "dungeonforge/internal/protocol"

// A Lich cage shares the root condition's gameplay rules with the archer's
// snare, but the world appearance is a real cage, not an overlapping net.
// This helper only changes the local copy used for drawing the character;
// authoritative movement/conditions/HUD remain untampered.
func lichPrisonRoot(s p.Snapshot, h p.PlayerState) bool {
	if h.Conditions == nil {
		return false
	}
	t := h.Conditions[p.Root]
	if t.Source == 0 || !h.Conditions.Active(p.Root, s.Tick) {
		return false
	}
	for _, e := range s.Enemies {
		if e.ID == t.Source {
			return !e.Dead && e.Kind == p.LichPrison && e.RoomID == h.RoomID
		}
	}
	// The buffered frame can precede the newly created cage while the
	// latest authoritative Root is already present. A matched prison
	// cast/captive is sufficient to suppress the generic snare in that
	// short interval, without suppressing a real archer net.
	k := s.Lich
	return k != nil && k.TargetID == h.ID &&
		(k.Action == p.LichPrisonCast || k.Action == p.LichRecover && k.LastAction == p.LichPrisonCast)
}

func withoutPrisonNet(s p.Snapshot, h p.PlayerState) p.PlayerState {
	if lichPrisonRoot(s, h) {
		h.RootedUntil = 0
	}
	return h
}
