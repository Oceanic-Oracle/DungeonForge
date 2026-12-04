package view

import "dungeonforge/internal/protocol"

func DashTrail(effect protocol.DashEffect, current protocol.Vec2) []protocol.Vec2 {
	delta := effect.To.Sub(effect.From)
	length := delta.Length()
	if length < .1 {
		return nil
	}
	travelled := current.Sub(effect.From).Dot(delta) / length
	if travelled < .1 {
		return nil
	}
	if travelled > length {
		travelled = length
	}
	positions := make([]protocol.Vec2, 0, 5)
	for index := 1; index <= 5; index++ {
		fraction := float32(index) / 6
		positions = append(positions, effect.From.Add(delta.Normalize().Mul(travelled*fraction)))
	}
	return positions
}
