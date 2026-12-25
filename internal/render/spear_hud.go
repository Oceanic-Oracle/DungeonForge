package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Replace the ordinary nameplate text during a genuinely committed
// spear move, not another floor arrow or an artificial countdown. Use
// the same buffered time and shared windup/strike window as the pose.
func spearHUDLabel(e p.EnemyState, tick float64) string {
	name := altarText("Spearman", "Копейщик")
	wind, active := config.SpearTiming(e.State)
	age := tick - float64(e.PhaseTick)
	if e.Dead || active == 0 || age < 0 || age >= float64(wind+active) {
		return name
	}
	switch e.State {
	case "spear_lunge":
		return altarText("Lunge", "Выпад")
	case "thrust":
		return altarText("Thrust", "Укол")
	case "sweep":
		return altarText("Sweep", "Подсечка")
	case "brace":
		return altarText("Brace", "Упор")
	}
	return name
}
