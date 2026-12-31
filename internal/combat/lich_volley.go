package combat

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Each follow-up has its own shorter lock window. This also identifies
// the pattern for a client joining halfway through the sequence.
func LichCrossfire(k *p.LichState) bool {
	return k != nil && k.Action == p.LichVolley && k.Phase >= 2 &&
		k.End-k.Start == config.LichTempo(k.Phase, config.LichVolleyFollowTicks)
}

// LichVolleyRay is shared by the charge preview and the server. In the
// opening fan the centre leads. Subsequent bolts start on the opposite
// side of the aim line, cross it, then separate again beyond the crossing.
func LichVolleyRay(k *p.LichState, d *dungeon.Dungeon, room p.RoomID, index int) (origin, dir p.Vec2, speed float32) {
	lane := float32(index - config.LichVolleyCount/2)
	dir = Rotate(k.Direction, lane*config.LichVolleySpread)
	offset := dir.Mul(.4)
	speed = config.LichVolleySpeed - 2*max(lane, -lane)
	if LichCrossfire(k) {
		offset = k.Direction.Mul(.32).Sub(k.Direction.Perp().Mul(lane * config.LichVolleySpacing))
		speed = config.LichVolleySpeed
	}
	// Pull the entire launch back to the caster on an obstructed ray.
	reach := offset.Length() + config.LichVolleyRadius
	if k.Target.Distance(k.Origin) < .8 || d != nil && d.GroundReach(room, k.Origin, offset, reach) < reach {
		return k.Origin, dir, speed
	}
	return k.Origin.Add(offset), dir, speed
}
