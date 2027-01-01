package render

import (
	"fmt"
	"time"

	p "dungeonforge/internal/protocol"
)

const worldDelayThreshold = time.Second

// Do not diagnose ping, a disconnect or a desync from frame age. The same
// measured delay can come from the local host, remote server, or transport.
// Only the existing seed row changes; no new layer, input or world rules.
func (r *Renderer) worldDataDelayLabel(s p.Snapshot, local p.PlayerState, now time.Time) string {
	if r.Run.Mode != "maze" && r.Run.Mode != "generated" || s.WaitingHost != 0 || s.Training.Epoch != 0 || s.Defeat || s.Victory || local.ID == 0 || local.Dead ||
		s.WaitingForReward || s.RewardOpen(local) || r.HideRunDialogs || r.HideInteraction || r.chart.open || r.chest.room != "" || r.dealVisible || UIBlocksAttack() {
		return ""
	}
	age, ok := r.interpolation.SnapshotAge(now)
	if !ok || age < worldDelayThreshold {
		return ""
	}
	if age >= 100*time.Second {
		return altarText("No world updates · 99+ s", "Нет обновлений мира · 99+ с")
	}
	return fmt.Sprintf(altarText("No world updates · %.1f s", "Нет обновлений мира · %.1f с"), age.Seconds())
}
