package render

import p "dungeonforge/internal/protocol"

// The interpolator presents the two last accepted snapshots. A corpse can
// still be drawn for a devour in the older snapshot after it left the newer
// one. Queue just the departing IDs, then retire them one accepted packet
// later if neither endpoint needs them. Never use visibility as liveness.
func (r *Renderer) advancePoseLifetime(prev, next *p.Snapshot) {
	for _, id := range r.departedPoses {
		if hasPoseID(prev, id) || hasPoseID(next, id) {
			continue
		}
		if r.stylized != nil {
			delete(r.stylized.actorPoses, id)
		}
		if r.parked3D != nil {
			delete(r.parked3D.actorPoses, id)
		}
		if r.geometry != nil {
			delete(r.geometry.walks, id)
		}
	}
	// The normal, unchanged roster takes a single linear pass with no
	// allocations or scanning of caches. The scratch slice is bounded by the
	// largest roster departure between two snapshots, not the age of the run.
	out := r.departedPoses[:0]
	out = noteDepartures(out, prev.Players, next.Players, playerPoseID, next)
	out = noteDepartures(out, prev.Ghosts, next.Ghosts, playerPoseID, next)
	r.departedPoses = noteDepartures(out, prev.Enemies, next.Enemies, enemyPoseID, next)
}

func playerPoseID(v *p.PlayerState) p.EntityID { return v.ID }
func enemyPoseID(v *p.EnemyState) p.EntityID   { return v.ID }

func noteDepartures[T any](out []p.EntityID, old, updated []T, idOf func(*T) p.EntityID, next *p.Snapshot) []p.EntityID {
	for i := range old {
		id := idOf(&old[i])
		if i < len(updated) && id == idOf(&updated[i]) {
			continue
		}
		if !hasPoseID(next, id) {
			out = append(out, id)
		}
	}
	return out
}

func hasPoseID(s *p.Snapshot, id p.EntityID) bool {
	for i := range s.Players {
		if s.Players[i].ID == id {
			return true
		}
	}
	for i := range s.Ghosts {
		if s.Ghosts[i].ID == id {
			return true
		}
	}
	for i := range s.Enemies {
		if s.Enemies[i].ID == id {
			return true
		}
	}
	return false
}
