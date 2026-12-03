package simulation

import (
	"dungeonforge/internal/protocol"
	"sort"
)

func (w *World) warriorPackDirection(enemy *Enemy, target *Player) protocol.Vec2 {
	direct := target.Position.Sub(enemy.Position).Normalize()
	pack := make([]*Enemy, 0, 4)
	for _, ally := range w.Enemies {
		if !ally.Dead && ally.Kind == protocol.SkeletonWarrior && ally.RoomID == enemy.RoomID && ally.TargetID == enemy.TargetID {
			pack = append(pack, ally)
		}
	}
	if len(pack) < 2 {
		return direct
	}
	sort.Slice(pack, func(i, j int) bool { return pack[i].ID < pack[j].ID })
	index := 0
	for i, ally := range pack {
		if ally.ID == enemy.ID {
			index = i
			break
		}
	}
	side := float32(1)
	if index%2 == 1 {
		side = -1
	}
	targetDirection := target.Velocity.Normalize()
	if targetDirection == (protocol.Vec2{}) {
		targetDirection = direct
	}
	destination := target.Position.Add(targetDirection.Perp().Mul(side * 2.4)).Add(targetDirection.Mul(-.8))
	return destination.Sub(enemy.Position).Normalize()
}
func (w *World) applyStunToPlayer(player *Player, duration float32) {
	if player.ControlImmuneUntil > w.Time {
		return
	}
	player.StunnedUntil = w.Time + duration
}
