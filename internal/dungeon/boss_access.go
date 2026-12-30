package dungeon

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// A boss is behind the unique room which actually precedes it. The Lich's
// campaign crypt also requires the party's collected key from Morgrave.
// These independent seals never overwrite ordinary battle, lobby or
// reward locks. Other altars remain independent; training and historical
// non-maze layouts are deliberately unaffected.
type bossApproach struct {
	arena, approach, altar *Room
	needsKey               bool
	entrance, onward       *Door
	exitCorridor           Rect
}

func (d *Dungeon) prepareBossApproaches() {
	if d.bossPrepared || !d.maze || d.training {
		return
	}
	d.bossPrepared = true
	// Only the genuine current Lich + Morgrave campaign requires the key.
	// Never seal a historical/custom final room without a real key source.
	hasMorgrave := false
	for _, r := range d.Rooms {
		if r.Role == RoleMiniboss && len(r.Spawns) == 1 && r.Spawns[0].Kind == p.Morgrave {
			hasMorgrave = true
			break
		}
	}
	for _, r := range d.Rooms {
		if r.Role != RoleFinal && r.Role != RoleMiniboss {
			continue
		}
		if len(r.Spawns) != 1 || (r.Spawns[0].Kind != p.Lich && r.Spawns[0].Kind != p.Morgrave) {
			continue
		}
		a := bossApproach{arena: r, needsKey: hasMorgrave && r.Role == RoleFinal && r.Spawns[0].Kind == p.Lich}
		for _, e := range d.Neighbors(r.ID) {
			neighbor := d.Room(e.To)
			if neighbor == nil {
				continue
			}
			if neighbor.Role == RoleAltar && r.Role == RoleMiniboss {
				a.altar = neighbor
				a.onward = d.Doors[e.Exit]
				a.exitCorridor = d.Corridors[e.Corridor]
			} else {
				a.approach = neighbor
				a.entrance = d.Doors[e.Exit]
			}
		}
		// The generator validates the unique entrance and guarded branch;
		// avoid applying unrelated special rules to an old/custom fixture.
		if a.approach == nil || a.entrance == nil || d.bossAccessCount >= len(d.bossAccess) {
			continue
		}
		d.bossAccess[d.bossAccessCount] = a
		d.bossAccessCount++
	}
}

// Refresh at the actual room visitation/clear checkpoints, never based
// on clock, position proximity, a client's claimed map or an altar count.
func (d *Dungeon) SetCampaignBossLocks() {
	d.prepareBossApproaches()
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		a.entrance.bossLocked = a.arena.State == RoomIdle && (!a.approach.Visited || a.approach.State != RoomCleared)
		a.entrance.keyLocked = a.arena.State == RoomIdle && a.needsKey && !d.cryptUnlocked
		if a.onward != nil {
			a.onward.bossLocked = a.arena.State != RoomCleared
		}
	}
}

// Check the target room as well as solid door collision. A scout or an
// internally restored player cannot start an idle boss or activate the
// protected altar early, even if they appear beyond a locked threshold.
func (d *Dungeon) CampaignBossReady(r *Room) bool {
	if r == nil {
		return false
	}
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		if r == a.arena && a.entrance.BossSealed() || r == a.altar && a.onward != nil && a.onward.bossLocked {
			return false
		}
	}
	return true
}

// The independent campaign seal can be reported by the server, while the
// ordinary Closed snapshot remains the authoritative collision/motion bit.
func (g *Door) BossSealed() bool { return g.bossLocked || g.keyLocked }
func (g *Door) KeySealed() bool  { return g.keyLocked }

// Only a discovered approach can reveal the reason for its sealed door
// on the public snapshot. The physical Closed bit is true even before
// discovery, but preloaded map data does not pinpoint the hidden Lich.
func (d *Dungeon) VisibleKeySeal(g *Door) bool {
	if g == nil || !g.keyLocked {
		return false
	}
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		if a.entrance == g && a.needsKey {
			return a.approach.Visited || a.arena.Visited
		}
	}
	return false
}

// Only the outside of an accessible crypt entrance accepts the shared key.
func (d *Dungeon) AtCryptGate(pos p.Vec2) bool {
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		g := a.entrance
		if !a.needsKey || !g.keyLocked || g.bossLocked || g.Closed {
			continue
		}
		v := pos.Sub(g.Position)
		side := v.Dot(g.Inward.Perp())
		if v.Dot(g.Inward) <= 0 && v.Length() <= config.InteractionRange && side <= g.Width/2 && side >= -g.Width/2 {
			return true
		}
	}
	return false
}

// Only the server's explicit interaction after pickup removes this seal.
func (d *Dungeon) UnlockCrypt() {
	d.prepareBossApproaches()
	if !d.CampaignCryptKeyRequired() {
		return
	}
	d.cryptUnlocked = true
	d.SetCampaignBossLocks()
}
func (d *Dungeon) CampaignCryptKeyRequired() bool {
	d.prepareBossApproaches()
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		if a.needsKey {
			return true
		}
	}
	return false
}

// Repair an illegal position (e.g. stale saved/reconnect position or
// forced displacement). While the boss has not started, send the hero
// safely back to the real approach corridor; if the fight is already
// active and someone somehow appears beyond the guarded altar exit,
// put them on the safe interior entrance apron, not outside the battle.
// All normal walking/dash paths still collide with the physical gates.
func (d *Dungeon) CampaignBossCorrection(pos p.Vec2) (p.Vec2, bool) {
	for _, a := range d.bossAccess[:d.bossAccessCount] {
		g := a.entrance
		// Solid gate collision handles normal approaches. Only repair actual
		// stale penetration, never rubber-band a hero standing outside.
		bad := g.BossSealed() && a.arena.Bounds.Contains(pos)
		if a.onward != nil && a.onward.bossLocked {
			bad = bad || a.altar.Bounds.Contains(pos) || a.exitCorridor.Contains(pos) && !a.arena.Bounds.Contains(pos)
		}
		if !bad {
			continue
		}
		side := g.Inward.Perp()
		offset := max(-1.25, min(1.25, pos.Sub(g.Position).Dot(side)))
		sign := float32(-1)
		if a.arena.State == RoomActive && !g.BossSealed() {
			sign = 1
		}
		for _, distance := range [...]float32{1.15, 1.65, 2.3, 3.0} {
			for _, lateral := range [...]float32{offset, 0, -1.2, 1.2} {
				q := g.Position.Add(g.Inward.Mul(sign * distance)).Add(side.Mul(lateral))
				if d.CanOccupy(q, config.PlayerRadius) {
					return q, true
				}
			}
		}
		// Generated entrance aprons are checked with the real player
		// radius. This conservative fallback is the valid starting floor,
		// not an unchecked coordinate inside an inaccessible room.
		return d.Start, true
	}
	return pos, false
}
