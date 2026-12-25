package simulation

import p "dungeonforge/internal/protocol"

// Check actual positions at authoritative seams (commands, reconnect,
// scripted movement and progression). No client UI or targetable state
// can open the campaign boss seal. Saved/disconnected heroes are repaired
// when they reconnect through the same syncRewardLocks path.
func (w *World) enforceCampaignBossThresholds() {
	for _, h := range w.Players {
		if h.Dead {
			continue
		}
		if safe, blocked := w.Dungeon.CampaignBossCorrection(h.Position); blocked {
			h.Position = safe
			h.RoomID = w.Dungeon.FindRoom(safe)
			h.Velocity = p.Vec2{}
		}
	}
}
