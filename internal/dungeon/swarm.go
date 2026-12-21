package dungeon

import "dungeonforge/internal/protocol"

// SwarmLayout changes only the private roster of a fresh Standard copy.
func SwarmLayout() (Layout, error) {
	l := StandardLayout()
	r := l.Rooms[1]
	center := r.Bounds.Center()
	r.Spawns = nil
	for _, x := range []float32{-3, -1, 1, 3} {
		r.Spawns = append(r.Spawns, Spawn{Kind: protocol.BoneRat, Position: center.Add(protocol.Vec2{X: x, Y: -1})})
	}
	r.Spawns = append(r.Spawns, Spawn{Kind: protocol.ExplodingSkull, Position: center.Add(protocol.Vec2{Y: 2})})
	return l, validateCandidate(l, true)
}
