package view

import (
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
	result.Players = append([]protocol.PlayerState(nil), i.latest.Players...)
	for index := range result.Players {
		current := &result.Players[index]
		if current.ID == localID {
			continue
		}
		for _, old := range i.previous.Players {
			if old.ID == current.ID {
				current.Position = lerp(old.Position, current.Position, alpha)
				current.Velocity = lerp(old.Velocity, current.Velocity, alpha)
				break
			}
		}
	}
	result.Enemies = interpolateEnemies(i.previous.Enemies, i.latest.Enemies, alpha)
	result.Projectiles = interpolateProjectiles(i.previous.Projectiles, i.latest.Projectiles, alpha)
	return result
}
func lerp(a, b protocol.Vec2, t float32) protocol.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
func interpolateEnemies(old, current []protocol.EnemyState, alpha float32) []protocol.EnemyState {
	result := append([]protocol.EnemyState(nil), current...)
	for index := range result {
		for _, before := range old {
			if before.ID == result[index].ID {
				result[index].Position = lerp(before.Position, result[index].Position, alpha)
				break
			}
		}
	}
	return result
}
func interpolateProjectiles(old, current []protocol.ProjectileState, alpha float32) []protocol.ProjectileState {
	result := append([]protocol.ProjectileState(nil), current...)
	for index := range result {
		for _, before := range old {
			if before.ID == result[index].ID {
				result[index].Position = lerp(before.Position, result[index].Position, alpha)
				break
			}
		}
	}
	return result
}
