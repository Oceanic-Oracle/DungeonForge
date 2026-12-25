package network

import p "dungeonforge/internal/protocol"

// No entitlement is inferred from a generic victory flag or an editable
// local client config. Only actual main-maze world participation qualifies.
// The personal stamp survives a transport reconnect within this lobby.
func (room *party) completedClass(id p.EntityID) p.ClassID {
	if room != nil && room.started && room.meta.Mode == "maze" && room.meta.Seed != p.TrainingSeed {
		return room.world.CompletedClass(id)
	}
	return ""
}

// Only a finished main maze with real completion evidence merits the
// existing empty-room reconnect grace. It remains hidden from discovery.
func (room *party) hasClassCompletion() bool {
	return room != nil && room.started && room.meta.Mode == "maze" && room.meta.Seed != p.TrainingSeed && room.world.HasClassCompletion()
}
