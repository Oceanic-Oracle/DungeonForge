package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"time"
)

type Interpolator struct {
	previous, latest protocol.Snapshot
	received         time.Time
	interval         time.Duration
	ready            bool
}

func NewInterpolator() *Interpolator { return &Interpolator{interval: time.Second / 15} }
func (i *Interpolator) Add(snapshot protocol.Snapshot, now time.Time) {
	if i.ready && snapshot.Tick <= i.latest.Tick {
		return
	}
	if !i.ready {
		i.previous = snapshot
	} else {
		i.previous = i.latest
	}
	if i.ready && snapshot.Tick > i.latest.Tick {
		ticks := snapshot.Tick - i.latest.Tick
		i.interval = time.Duration(float64(time.Second/30) * float64(ticks))
		if i.interval < 20*time.Millisecond {
			i.interval = 20 * time.Millisecond
		}
		if i.interval > 250*time.Millisecond {
			i.interval = 250 * time.Millisecond
		}
	}
	i.latest = snapshot
	i.received = now
	i.ready = true
}
func (i *Interpolator) Ready() bool               { return i.ready }
func (i *Interpolator) Latest() protocol.Snapshot { return i.latest }
func (i *Interpolator) Sample(localID protocol.EntityID, now time.Time) protocol.Snapshot {
	if !i.ready {
		return protocol.Snapshot{}
	}
	alpha := float32(now.Sub(i.received)) / float32(i.interval)
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	result := i.latest
	result.Players = interpolatePlayers(i.previous.Players, i.latest.Players, alpha)
	for _, d := range result.Dashes {
		if d.Teleport && d.StartTick >= i.previous.Tick && d.StartTick <= i.latest.Tick {
			for j, p := range result.Players {
				if p.ID == d.EntityID {
					result.Players[j].Position = i.latest.Players[j].Position
				}
			}
		}
	}
	result.Ghosts = interpolatePlayers(i.previous.Ghosts, i.latest.Ghosts, alpha)
	result.Enemies = interpolateEnemies(i.previous.Enemies, i.latest.Enemies, alpha)
	result.Projectiles = interpolateProjectiles(i.previous.Projectiles, i.latest.Projectiles, alpha, i.previous.Players, i.previous.Enemies)
	return result
}
func lerp(a, b protocol.Vec2, t float32) protocol.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
func interpolateEnemies(old, current []protocol.EnemyState, alpha float32) []protocol.EnemyState {
	result := append([]protocol.EnemyState(nil), current...)
	for index := range result {
		for _, before := range old {
			if before.ID == result[index].ID {
				result[index].Position = lerp(before.Position, result[index].Position, alpha)
				result[index].Velocity = lerp(before.Velocity, result[index].Velocity, alpha)
				result[index].Aim = lerp(before.Aim, result[index].Aim, alpha)
				if current[index].LungeLeft > 0 {
					result[index].Aim = result[index].Position.Add(current[index].Aim.Sub(current[index].Position))
				}
				break
			}
		}
	}
	return result
}
func interpolateProjectiles(old, current []protocol.ProjectileState, alpha float32, players []protocol.PlayerState, enemies []protocol.EnemyState) []protocol.ProjectileState {
	result := append([]protocol.ProjectileState(nil), current...)
	for index := range result {
		found := false
		for _, before := range old {
			if before.ID == result[index].ID {
				result[index].Position = lerp(before.Position, result[index].Position, alpha)
				result[index].Height = before.Height + (result[index].Height-before.Height)*alpha
				result[index].Life = before.Life + (result[index].Life-before.Life)*alpha
				found = true
				break
			}
		}
		if !found {
			origin := result[index].SpawnPosition
			if result[index].Kind == protocol.Net {
				p := &result[index]
				p.Height = config.NetReleaseHeight + (p.Height-config.NetReleaseHeight)*alpha
				if speed := p.Velocity.Length(); speed > 0 {
					p.Life += origin.Distance(p.Position) * (1 - alpha) / speed
				}
			} else if !result[index].Hostile && (result[index].Kind == protocol.Bolt || result[index].Kind == protocol.Arrow) {
				// Start at the weapon in the previous rendered pose, then
				// converge to the server's trajectory over one snapshot.
				p := &result[index]
				for _, owner := range players {
					if owner.ID != p.OwnerID || owner.Aim.Length() == 0 {
						continue
					}
					forward := owner.Aim.Normalize()
					right := protocol.Vec2{X: forward.Y, Y: -forward.X}
					if owner.Class == protocol.Cleric && p.Kind == protocol.Bolt {
						origin = owner.Position.Add(right.Mul(config.StaffSide)).Add(forward.Mul(config.StaffForward))
					} else if owner.Class == protocol.Ranger && p.Kind == protocol.Arrow && owner.AttackPending {
						origin = owner.Position.Add(right.Mul(config.BowSide)).Add(forward.Mul(RangerNockForward + RangerArrowLength))
						p.Velocity = lerp(forward.Mul(p.Velocity.Length()), p.Velocity, alpha)
					}
					break
				}
			} else if origin == (protocol.Vec2{}) {
				origin, _ = projectileOwnerPosition(result[index].OwnerID, players, enemies)
			}
			result[index].Position = lerp(origin, result[index].Position, alpha)
		}
	}
	return result
}
func projectileOwnerPosition(id protocol.EntityID, players []protocol.PlayerState, enemies []protocol.EnemyState) (protocol.Vec2, bool) {
	for _, player := range players {
		if player.ID == id {
			return player.Position, true
		}
	}
	for _, enemy := range enemies {
		if enemy.ID == id {
			return enemy.Position, true
		}
	}
	return protocol.Vec2{}, false
}
func interpolatePlayers(old, current []protocol.PlayerState, alpha float32) []protocol.PlayerState {
	result := append([]protocol.PlayerState(nil), current...)
	for i := range result {
		p := &result[i]
		for _, before := range old {
			if before.ID == p.ID {
				p.Position = lerp(before.Position, p.Position, alpha)
				p.Velocity = lerp(before.Velocity, p.Velocity, alpha)
				p.Aim = lerp(before.Aim, p.Aim, alpha).Normalize()
				break
			}
		}
	}
	return result
}
