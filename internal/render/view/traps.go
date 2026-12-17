package view

import "dungeonforge/internal/protocol"

func TrapVisible(trap protocol.TrapState, _ protocol.EntityID) bool {
	return trap.ArmTime > 0 || trap.Triggered || !trap.Hostile
}
