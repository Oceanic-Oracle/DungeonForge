package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
	"slices"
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
	if i.ready && (snapshot.RunID != i.latest.RunID || snapshot.Training.Epoch != i.latest.Training.Epoch) {
		i.ready = false
	}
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

// SnapshotAge is elapsed local time since the latest accepted world state.
// Duplicated/older ticks never update received. This is not a network RTT.
func (i *Interpolator) SnapshotAge(now time.Time) (time.Duration, bool) {
	if i == nil || !i.ready {
		return 0, false
	}
	return max(0, now.Sub(i.received)), true
}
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
	result.FrameOffset = min(alpha*float32(i.interval.Seconds()), float32(protocol.SnapshotEvery)/protocol.TickRate)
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
	result.SwarmTick = float64(i.previous.Tick) + float64(alpha)*float64(i.latest.Tick-i.previous.Tick)
	result.Enemies = interpolateEnemies(i.previous.Enemies, i.latest.Enemies, alpha, i.previous.Tick, i.latest.Tick)
	sampleMorgrave(i.previous, i.latest, &result, alpha)
	sampleLich(i.previous, i.latest, &result, alpha)
	sampleLichPrisons(i.previous, &result, result.SwarmTick)
	sampleBossShoves(i.previous, i.latest, &result)
	sampleKingHits(&result)
	// Sample the moving preview on the same clock as its target. Never blend
	// the strike positions or move the center after the lock tick.
	for j, area := range result.TraitAreas {
		if area.Kind != protocol.ThunderMark || result.SwarmTick >= float64(area.Start+config.MarkAim) {
			continue
		}
		for _, before := range i.previous.TraitAreas {
			if before.CastID != area.CastID || before.Source != area.Source || before.Start != area.Start || before.Kind != area.Kind {
				continue
			}
			if before.Position.Distance(area.Position) < .65 {
				result.TraitAreas = append([]protocol.TraitArea(nil), result.TraitAreas...)
				result.TraitAreas[j].Position = lerp(before.Position, area.Position, alpha)
			}
			break
		}
	}
	result.Projectiles = interpolateProjectilesAt(i.previous.Projectiles, i.latest.Projectiles, alpha, i.previous.Players, i.previous.Enemies, &i.latest, result.SwarmTick)
	sampleShoutAreas(i.previous, &result)
	anchorBells(&result)
	return result
}
func lerp(a, b protocol.Vec2, t float32) protocol.Vec2 { return a.Add(b.Sub(a).Mul(t)) }
func anchorBells(s *protocol.Snapshot) {
	copied := false
	for i, a := range s.Areas {
		if a.Skill != protocol.QuarryBell || a.StrongFinal || a.TargetID == 0 {
			continue
		}
		for _, e := range s.Enemies {
			if e.ID != a.TargetID || e.Dead {
				continue
			}
			if !copied {
				s.Areas = append([]protocol.Area(nil), s.Areas...)
				copied = true
			}
			s.Areas[i].Center = e.Position
			break
		}
	}
}

func interpolateEnemies(old, current []protocol.EnemyState, alpha float32, start, end uint64) []protocol.EnemyState {
	result := append([]protocol.EnemyState(nil), current...)
	for index := range result {
		for _, before := range old {
			if before.ID == result[index].ID {
				e := &result[index]
				if e.Kind == protocol.CaveSpider && before.Kind == e.Kind && before.Spider != nil && e.Spider != nil && end > start && !before.Dead {
					sampleSpider50B(before, e, alpha, start, end)
					break
				}
				if (e.Kind == protocol.Mimic || e.Kind == protocol.Necromancer || e.Kind == protocol.Gargoyle) && before.Kind == e.Kind && end > start && !before.Dead {
					sampleDarkCast(before, e, alpha, start, end)
					break
				}
				if e.Kind == protocol.Shieldbearer && before.Kind == e.Kind && end > start && !before.Dead {
					now := float64(start) + float64(alpha)*float64(end-start)
					// Do not show a lowered or broken shield before the authoritative
					// contact tick, or a fresh corpse in the middle of its last windup.
					if e.PhaseTick >= start && e.PhaseTick <= end && now < float64(e.PhaseTick) && (e.State != before.State || e.Dead) {
						e.State, e.PhaseTick, e.Dead, e.HP = before.State, before.PhaseTick, before.Dead, before.HP
					}
				}
				if e.Kind == protocol.PossessedKnight && before.Kind == e.Kind && end > start && !before.Dead {
					sampleKnight(before, e, alpha, start, end)
					break
				}
				if e.Kind == protocol.Spearman && before.Kind == e.Kind && end > start && !before.Dead {
					sampleSpearman(before, e, alpha, start, end)
					break
				}
				if (e.Kind == protocol.Ghoul || e.Kind == protocol.Spirit) && before.Kind == e.Kind && end > start && !before.Dead {
					sampleUndead(before, e, alpha, start, end)
					break
				}
				if (e.Kind == protocol.BoneRat || e.Kind == protocol.ExplodingSkull) && before.Kind == e.Kind && end > start && !before.Dead {
					sampleSwarm(before, e, alpha, start, end)
					break
				}
				if e.Kind == protocol.Morgrave || e.ImpactTick != 0 {
					break
				}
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
	// A completed meal or corpse blast removes the corpse from the next
	// snapshot. Retain it only during the sampled, still active cast.
	for _, g := range result {
		meal := g.State == "devour"
		blast := g.State == protocol.CorpseBlast && g.Kind == protocol.Necromancer &&
			g.ImpactTick > 0 && float64(start)+float64(alpha)*float64(end-start) < float64(g.ImpactTick) &&
			slices.ContainsFunc(current, func(e protocol.EnemyState) bool {
				return e.ID == g.ID && e.State == protocol.CorpseBlast+"_end" && e.PhaseTick == g.ImpactTick
			})
		if (!meal && !blast) || g.Dead || g.HealTargetID == 0 {
			continue
		}
		target := func(c protocol.EnemyState) bool { return c.ID == g.HealTargetID }
		if !slices.ContainsFunc(result, target) {
			if i := slices.IndexFunc(old, target); i >= 0 && old[i].Dead {
				result = append(result, old[i])
			}
		}
	}
	return result
}

// Sample jaws, channel targets and airborne motion on the same clock as
// the heroes. Keep a locked strike point fixed until its actual impact.
func sampleDarkCast(old protocol.EnemyState, e *protocol.EnemyState, a float32, start, end uint64) {
	now := float64(start) + float64(a)*float64(end-start)
	t := a
	air := uint64(0)
	switch old.State {
	case protocol.MimicLeap:
		air = config.MimicAirTicks
	case protocol.GargoyleLeap:
		air = config.GargoyleFlightTicks
	}
	if air != 0 && old.ImpactTick >= air {
		from, to := max(start, old.ImpactTick-air), min(end, old.ImpactTick)
		if to > from {
			t = float32(max(0, min(1, (now-float64(from))/float64(to-from))))
		}
	}
	e.Position = lerp(old.Position, e.Position, t)
	e.Velocity = lerp(old.Velocity, e.Velocity, a)
	if e.State != old.State && now < float64(e.PhaseTick) && !e.Dead {
		e.State, e.PhaseTick, e.ImpactTick, e.SwarmPoint, e.Aim = old.State, old.PhaseTick, old.ImpactTick, old.SwarmPoint, old.Aim
		e.HealTargetID = old.HealTargetID
	} else if e.State == old.State && (e.ImpactTick == 0 || e.State == protocol.LifeDrain || e.State == protocol.MimicReel) {
		e.Aim = lerp(old.Aim, e.Aim, a)
	}
}

// A snapshot can span a claw impact or the last tick of a leap. Sample
// the same timeline as the pose so the jaw and hands reach contact first.
func sampleUndead(before protocol.EnemyState, e *protocol.EnemyState, alpha float32, start, end uint64) {
	now := float64(start) + float64(alpha)*float64(end-start)
	from, to := start, end
	if before.State == "bite_ready" {
		from = max(from, before.PhaseTick+config.GhoulWindup)
		if e.State == "bite_ready" {
			lock := before.PhaseTick + config.GhoulTrackTicks
			if start < lock {
				progress := min(1, (now-float64(start))/float64(min(lock, end)-start))
				e.SwarmPoint = lerp(before.SwarmPoint, e.SwarmPoint, float32(progress))
			}
		}
	}
	if e.PhaseTick > start && e.PhaseTick <= end {
		to = e.PhaseTick
		if now < float64(to) {
			e.State, e.PhaseTick, e.ImpactTick, e.Dead, e.SwarmPoint = before.State, before.PhaseTick, before.ImpactTick, before.Dead, before.SwarmPoint
			e.Aim, e.Velocity = before.Aim, before.Velocity
			e.HealTargetID = before.HealTargetID
		}
	}
	if before.State == "bite_ready" && e.State == "leap" && now <= float64(from) {
		e.State, e.Aim, e.Velocity = before.State, before.Aim, before.Velocity
	} else if before.ImpactTick == 0 && e.ImpactTick == 0 && (e.State == "move" || e.State == "drift" || e.State == "veil") {
		e.Aim = lerp(before.Aim, e.Aim, alpha)
		e.Velocity = lerp(before.Velocity, e.Velocity, alpha)
	}
	if to > from {
		alpha = float32(max(0, min(1, (now-float64(from))/float64(to-from))))
	}
	e.Position = lerp(before.Position, e.Position, alpha)
}

func interpolateProjectiles(old, current []protocol.ProjectileState, alpha float32, players []protocol.PlayerState, enemies []protocol.EnemyState) []protocol.ProjectileState {
	return interpolateProjectilesAt(old, current, alpha, players, enemies, nil, 0)
}

// Match each live ID only in the original interpolation pass. Newly observed
// timed threats are sampled using the same latest entry, then compacted once.
func interpolateProjectilesAt(old, current []protocol.ProjectileState, alpha float32, players []protocol.PlayerState, enemies []protocol.EnemyState, latest *protocol.Snapshot, now float64) []protocol.ProjectileState {
	result := append([]protocol.ProjectileState(nil), current...)
	w := 0
	for index := range result {
		found := false
		for _, before := range old {
			if before.ID == result[index].ID {
				if before.Kind == protocol.SilkWad && result[index].Kind == protocol.FloorWeb {
					sampleSilkLanding50B(before, &result[index], alpha, latest, now)
					found = true
					break
				}
				result[index].Position = lerp(before.Position, result[index].Position, alpha)
				result[index].Height = before.Height + (result[index].Height-before.Height)*alpha
				result[index].Life = before.Life + (result[index].Life-before.Life)*alpha
				found = true
				break
			}
		}
		if !found {
			if latest != nil {
				if q, visible, handled := sampleNewThreat(result[index], *latest, now); handled {
					if visible {
						result[w] = q
						w++
					}
					continue
				}
			}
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
		result[w] = result[index]
		w++
	}
	return result[:w]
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
				if before.Position.Distance(p.Position) < 18 {
					p.Position = lerp(before.Position, p.Position, alpha)
				}
				p.Velocity = lerp(before.Velocity, p.Velocity, alpha)
				p.Aim = lerp(before.Aim, p.Aim, alpha).Normalize()
				break
			}
		}
	}
	return result
}

func sampleSwarm(before protocol.EnemyState, e *protocol.EnemyState, alpha float32, start, end uint64) {
	// Use the same buffered clock as heroes. A contact in the first tick of
	// a packet ends motion there, not at the end of the network interval.
	now := float64(start) + float64(alpha)*float64(end-start)
	from, to := start, end
	if before.ImpactTick == 0 && e.ImpactTick != 0 && e.PhaseTick > start && e.PhaseTick < end {
		to = e.PhaseTick
	}
	if e.State == "recover" || e.Dead || (before.ImpactTick != 0 && e.ImpactTick == 0) {
		stop := e.PhaseTick
		if e.State == "exploded" {
			stop = e.ImpactTick
		}
		if stop > start && stop <= end {
			to = stop
		}
	}
	if before.State == "spring" && before.ImpactTick != 0 {
		from = max(from, before.PhaseTick+config.RatWindupTicks)
	} else if before.State == "fuse" && before.ImpactTick > config.SkullFlightTicks {
		from = max(from, before.ImpactTick-config.SkullFlightTicks)
	}
	t := alpha
	if to > from {
		t = float32(max(0, min(1, (now-float64(from))/float64(to-from))))
	}
	if before.State == "track" && e.State == "track" {
		e.SwarmPoint = lerp(before.SwarmPoint, e.SwarmPoint, alpha)
	}
	if before.ImpactTick != 0 && now < float64(to) && (e.Dead || e.ImpactTick == 0) {
		landed := e.State == "recover" && before.Kind == protocol.BoneRat && before.State != "bite"
		e.State, e.PhaseTick, e.ImpactTick, e.Dead, e.SwarmPoint = before.State, before.PhaseTick, before.ImpactTick, false, before.SwarmPoint
		if landed && to > before.PhaseTick+config.RatWindupTicks {
			e.ImpactTick = to
		}
	}
	if e.ImpactTick != 0 && !e.Dead {
		if now < float64(e.PhaseTick) {
			e.State, e.ImpactTick, e.SwarmPoint = before.State, 0, before.SwarmPoint
		} else if e.Kind == protocol.BoneRat && e.State != "bite" {
			e.State = "spring"
			if now > float64(e.PhaseTick+config.RatWindupTicks) {
				e.State = "pounce"
			}
		} else if e.Kind == protocol.ExplodingSkull {
			lock := float64(e.PhaseTick + config.SkullTrackTicks)
			e.State = "track"
			if now >= lock {
				e.State = "dive"
				if now <= lock+config.SkullFlashTicks {
					e.State = "fuse"
				}
			} else if before.State == "track" && lock > float64(start) && lock <= float64(end) {
				e.SwarmPoint = lerp(before.SwarmPoint, e.SwarmPoint, float32((now-float64(start))/(lock-float64(start))))
			}
		}
	}
	a, b := before.Aim.Sub(before.Position), e.Aim.Sub(e.Position)
	if b.Length() < .001 {
		b = a
	}
	if a.Length() < .001 {
		a = b
	}
	angle := math.Atan2(float64(a.X), float64(a.Y))
	turn := math.Atan2(float64(b.X), float64(b.Y)) - angle
	angle += float64(alpha) * math.Remainder(turn, 2*math.Pi)
	e.Position = lerp(before.Position, e.Position, t)
	e.Aim = e.Position.Add(protocol.Vec2{X: float32(math.Sin(angle)), Y: float32(math.Cos(angle))})
	e.Velocity = lerp(before.Velocity, e.Velocity, t)
}
