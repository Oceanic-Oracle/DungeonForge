package view

import "dungeonforge/internal/protocol"

func TrapVisible(trap protocol.TrapState, localPlayer protocol.EntityID) bool {
	return trap.ArmTime > 0 || trap.Triggered || !trap.Hostile && trap.OwnerID == localPlayer
}
