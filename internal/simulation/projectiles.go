package simulation

import (
	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
	"slices"
)

func (w *World) spawnProjectile(kind protocol.ProjectileKind, owner protocol.EntityID, hostile bool, position, direction protocol.Vec2, speed, damage, radius, life float32) *Projectile {
	direction = direction.Normalize()
	if direction == (protocol.Vec2{}) {
		direction = protocol.Vec2{Y: 1}
	}
	// A close target can be between the hero and the bow or staff muzzle.
	if player := w.Players[owner]; !hostile && player != nil {
		for _, e := range w.Enemies {
			// A bow can protrude through the physical board at point blank.
			// Start at the hero so the normal nearest-contact solver resolves
			// the intervening board/body/wall, not an instant through-shot.
			if kind == protocol.Arrow && e.Kind == protocol.Shieldbearer {
				if _, crosses := shieldCrossing(e, player.Position, position); crosses {
					position = player.Position
					break
				}
			}
			if e.Dead || (e.Kind != protocol.BoneRat && e.Kind != protocol.ExplodingSkull && e.Kind != protocol.LichPrison && e.Kind != protocol.LichAnchor) {
				continue
			}
			reach := radius + e.Radius
			if e.Kind == protocol.ExplodingSkull {
				// Preserve the muzzle when firstContact can still hit the skull.
				offset := e.Position.Sub(position)
				if offset.Dot(direction) > 0 || offset.Dot(offset) <= reach*reach {
					continue
				}
			}
			if combat.SegmentCircle(player.Position, position, e.Position, reach) {
				position = player.Position
				break
			}
		}
	}
	id := w.newID()
	projectile := &Projectile{ID: id, Kind: kind, OwnerID: owner, Hostile: hostile, Position: position, SpawnPosition: position, Height: .65, Velocity: direction.Mul(speed), Radius: radius, Life: life, Damage: damage}
	if g := w.Ghosts[owner]; !hostile && g != nil {
		projectile.summoner = w.Players[g.Owner]
	}
	if kind == protocol.Net {
		projectile.NetFlight = life
		projectile.Height = config.NetReleaseHeight
	}
	w.Projectiles[id] = projectile
	return projectile
}

func (w *World) throwNet(owner protocol.EntityID, origin, aim protocol.Vec2) {
	delta := aim.Sub(origin)
	duration := max(.55, delta.Length()/config.NetSpeed)
	w.spawnProjectile(protocol.Net, owner, true, origin, delta, delta.Length()/duration, 0, .8, duration)
}

// Only the landing point can snare a player. Check the horizontal path
// against dungeon walls throughout the flight, including the final tick.
func (w *World) advanceNet(p *Projectile, dt float32) {
	p.Life = max(0, p.Life-dt)
	elapsed := p.NetFlight - p.Life
	next := p.SpawnPosition.Add(p.Velocity.Mul(elapsed))
	if !w.Dungeon.LineClear(p.Position, next) {
		delete(w.Projectiles, p.ID)
		return
	}
	p.Position = next
	t := elapsed / p.NetFlight
	p.Height = config.NetReleaseHeight*(1-t) + .35*t + 8*t*(1-t)
	if p.Life > 0 {
		return
	}
	delete(w.Projectiles, p.ID)
	var caught *Player
	nearest := p.Radius
	for _, player := range w.targets() {
		d := player.Position.Distance(next)
		if !player.Dead && d <= nearest && w.Dungeon.LineClear(next, player.Position) &&
			(caught == nil || d < nearest || player.ID < caught.ID) {
			caught, nearest = player, d
		}
	}
	if caught != nil {
		w.applyCondition(caught, protocol.Root, p.OwnerID, 45)
	}
}

func (w *World) updateProjectiles(dt float32, movement ...map[*Player]protocol.Vec2) {
	var before map[*Player]protocol.Vec2
	if len(movement) > 0 {
		before = movement[0]
	}
	advance := func(id protocol.EntityID, p *Projectile) {
		if p.Kind == protocol.SilkWad || p.Kind == protocol.FloorWeb {
			w.advanceSilk(p, dt)
			return
		}
		if p.Kind == protocol.LichBolt && (w.lich == nil || w.lich.boss.Dead || p.OwnerID != w.lich.ID) {
			delete(w.Projectiles, id)
			return
		}
		if p.Kind == protocol.Net {
			if p.NetFlight <= 0 {
				delete(w.Projectiles, id)
				return
			}
			w.advanceNet(p, dt)
			return
		}
		p.Life -= dt
		if p.Life <= 0 {
			delete(w.Projectiles, id)
			return
		}
		if p.Kind == protocol.SoulSickle {
			if w.sickleStep(p, dt, before) {
				delete(w.Projectiles, id)
			}
			return
		}
		if p.Kind == protocol.LichBolt {
			if w.lichBoltStep(p, dt, before) {
				delete(w.Projectiles, id)
			}
			return
		}
		w.guideSpiritOrb(p)
		next := p.Position.Add(p.Velocity.Mul(dt))
		blocked := !w.Dungeon.LineClear(p.Position, next)
		if blocked {
			if p.Hostile {
				delete(w.Projectiles, id)
				return
			}
			next = w.clipSegment(p.Position, next)
		}
		hit := false
		if p.Hostile {
			for _, player := range w.targets() {
				if player.Dead || !combat.SegmentCircle(p.Position, next, player.Position, p.Radius+.55) {
					continue
				}

				w.enemyHitAlong(p.OwnerID, player, p.Damage*(1-player.bonus(protocol.Cloak)), p.Velocity)
				hit = true
				break
			}
		} else {
			for {
				enemy, contact := w.firstContactAt(p, next, dt)
				if enemy == nil {
					break
				}
				damage := p.Damage
				if p.FirstHit == nil {
					bonus := p.feather
					if p.directBasic {
						bonus += w.shotBonus(w.Players[p.OwnerID], enemy)
					}
					damage = basicDamage(enemy, damage, bonus, p.fang, p.tip)
				}
				// Evaluate a fast boss at the actual same-time contact
				// for damage feedback and on-hit effects, then restore
				// its tick origin so its normal step happens only once.
				// A lethal hit stops the corpse at this contact instead.
				origin := enemy.Position
				lichMoving := contact.moving && w.lich != nil && enemy == w.lich.boss
				var lichPhase int
				var lichStart uint64
				if lichMoving {
					lichPhase, lichStart = w.lich.Phase, w.lich.Start
				}
				if contact.moving {
					enemy.Position = contact.position
				}
				from := p.Velocity.Mul(-1)
				if w.knightParry(enemy, from, damage) {
					hit = true
					break
				}
				firstHitEffect := len(w.HitEffects)
				switch {
				case p.summoner != nil:
					w.dealDirectionalHit(enemy, damage, p.OwnerID, protocol.Hunters, p.summoner, from, contact.shield)
				case p.Kind == protocol.PowerArrow:
					w.dealDirectionalHit(enemy, damage, p.OwnerID, protocol.PowerShot, w.contributor(p.OwnerID), from, false)
				case p.Kind == protocol.FireBolt:
					w.dealDirectionalHit(enemy, damage, p.OwnerID, protocol.HolyFire, w.contributor(p.OwnerID), from, false)
				default:
					w.dealDirectionalHit(enemy, damage, p.OwnerID, protocol.BasicAttack, w.contributor(p.OwnerID), from, contact.shield)
				}
				if contact.moving {
					for i := firstHitEffect; i < len(w.HitEffects); i++ {
						if w.HitEffects[i].TargetID == enemy.ID {
							w.HitEffects[i].BossLead = contact.lead
							if lichMoving {
								w.HitEffects[i].Boss = true
							}
						}
					}
				}
				restore := func() {
					if contact.moving && !enemy.Dead {
						// A phase threshold reached during a moving Lich hit
						// cancels the planned remainder at the true contact.
						// The new spell's origin must not jump backwards.
						if lichMoving && w.lich != nil && (w.lich.Phase != lichPhase || w.lich.Start != lichStart) {
							return
						}
						enemy.Position = origin
					}
				}
				if contact.shield {
					if len(w.HitEffects) > firstHitEffect {
						w.HitEffects[firstHitEffect].Position = contact.position
					}
					hit = true
					break
				} // the board stopped this arrow, even if it could pierce flesh
				if p.BasicBolt {
					w.boltHit(w.Players[p.OwnerID], enemy)
				}
				if owner := w.Players[p.OwnerID]; p.Pierce && p.FirstHit == nil && owner != nil && !owner.Dead {
					p.FirstHit = enemy
					p.Damage *= config.PierceDamage
					restore()
					continue
				}
				switch p.Kind {
				case protocol.PowerArrow:
					if p.SlowDuration > 0 {
						enemy.SlowUntil = max(enemy.SlowUntil, w.Time+p.SlowDuration)
					}
					// Keep the contact before knockback even for point-blank shots
					// that never appear in a projectile snapshot. Only splash has a radius.
					center, direction := enemy.Position, p.Velocity.Normalize()
					w.Areas = append(w.Areas, zone{Area: protocol.Area{
						Skill: protocol.PowerShot, Owner: p.OwnerID, CastTick: w.Tick,
						Center: center, Direction: direction, Radius: p.SplashRadius, Until: w.Time + .35,
					}})
					if p.SplashDamage > 0 {
						for _, other := range w.Enemies {
							if other != enemy && other.targetable() && other.Position.Distance(center) <= p.SplashRadius && w.Dungeon.LineClear(center, other.Position) {
								w.skillDamage(other, p.SplashDamage, p.OwnerID, protocol.PowerShot)
							}
						}
						// Keep the direct target for hunter AI regardless of map iteration order.
						if owner := w.Players[p.OwnerID]; owner != nil {
							owner.LastTarget = enemy.ID
						}
					}
					if !enemy.immovable() {
						enemy.Position = w.moveEnemy(enemy, direction.Mul(.9))
					}
				case protocol.FireBolt:
					w.ignite(p, enemy)
				}
				restore()
				hit = true
				break
			}
		}
		if hit || blocked {
			delete(w.Projectiles, id)
			return
		}
		p.Position = next
	}
	// Only guard encounters need stable simultaneous depletion; the normal
	// traversal is unchanged and does not allocate/sort projectile IDs.
	if len(w.Projectiles) > 1 {
		for _, e := range w.Enemies {
			if (e.Kind != protocol.Shieldbearer || e.Dead || e.State != config.GuardRaised) && !e.knightWindow(w.Tick) {
				continue
			}
			ids := make([]protocol.EntityID, 0, len(w.Projectiles))
			for id := range w.Projectiles {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			for _, id := range ids {
				if shot := w.Projectiles[id]; shot != nil {
					advance(id, shot)
				}
			}
			return
		}
	}
	for id, p := range w.Projectiles {
		advance(id, p)
	}
}

func (w *World) ignite(p *Projectile, primary *Enemy) {
	w.lightPulses = append(w.lightPulses, protocol.LightPulse{Skill: protocol.HolyFire, Owner: p.OwnerID, Tick: w.Tick, Center: primary.Position})
	impact := protocol.Area{Skill: protocol.HolyFire, Center: primary.Position, Radius: p.SplashRadius, Until: w.Time + .35}
	if p.SplashRadius > 0 {
		w.Areas = append(w.Areas, zone{Area: impact})
	}
	for _, e := range w.Enemies {
		if !e.targetable() || (e != primary && (p.SplashRadius == 0 || !w.insideArea(impact, e.Position))) {
			continue
		}
		e.Burner, e.BurnRemaining = p.OwnerID, p.BurnCount
		e.NextBurn = w.Tick + protocol.TickRate
		e.BurnUntil = w.Time + float32(p.BurnCount)
	}
}

// The endpoint is blocked. Keep only the reachable prefix of this segment.
func (w *World) clipSegment(start, end protocol.Vec2) protocol.Vec2 {
	lo, hi := start, end
	for range 12 {
		mid := lo.Add(hi).Mul(.5)
		if w.Dungeon.LineClear(start, mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// Moving-target hit metadata is only needed for Morgrave. Ordinary
// enemies keep their established static-circle test and hit order.
type projectileContact struct {
	shield   bool
	moving   bool
	position protocol.Vec2
	lead     float32
}

// Projectiles and the boss may each reach a wall partway through a tick.
// Intersect only the time interval where the projectile actually exists;
// split the relative segment at the instant the boss stops moving.
func movingProjectileEntry(a, b, c, d protocol.Vec2, shotTill, bossTill, r float32) (float32, protocol.Vec2, protocol.Vec2, bool) {
	if shotTill <= 0 || bossTill <= 0 {
		return 0, protocol.Vec2{}, protocol.Vec2{}, false
	}
	shotAt := func(t float32) protocol.Vec2 { return a.Add(b.Sub(a).Mul(t / shotTill)) }
	bossAt := func(t float32) protocol.Vec2 { return c.Add(d.Sub(c).Mul(min(float32(1), t/bossTill))) }
	t0, t1 := float32(0), min(shotTill, bossTill)
	for {
		if u, hit := movingCircleEntry(shotAt(t0), shotAt(t1), bossAt(t0), bossAt(t1), r); hit {
			t := t0 + (t1-t0)*u
			return t, shotAt(t), bossAt(t), true
		}
		if t1 >= shotTill {
			break
		}
		t0, t1 = t1, shotTill
	}
	return 0, protocol.Vec2{}, protocol.Vec2{}, false
}

// Keep the original convenience method for existing callers/tests.
func (w *World) firstContact(p *Projectile, end protocol.Vec2) *Enemy {
	e, _ := w.firstContactAt(p, end, config.FixedDelta)
	return e
}

// Compare circle entry distances, including overlapping targets at the
// muzzle. A locked Morgrave lane uses *relative* entry distances rather
// than treating its pre-tick position as unchanged for a fast arrow.
func (w *World) firstContactAt(p *Projectile, end protocol.Vec2, dt float32) (*Enemy, projectileContact) {
	d := end.Sub(p.Position)
	dir := d.Normalize()
	best := d.Length()
	shotTill := float32(1)
	if whole := p.Velocity.Length() * dt; whole > .0001 {
		shotTill = min(float32(1), d.Length()/whole)
	}
	var first *Enemy
	var contact projectileContact
	for _, e := range w.Enemies {
		if !e.targetable() || e == p.FirstHit {
			continue
		}
		if p.Kind == protocol.Arrow && e.Kind == protocol.Shieldbearer {
			if entry, ok := shieldCrossing(e, p.Position, end); ok && (entry < best || entry == best && (first == nil || e.ID < first.ID)) &&
				w.Dungeon.LineClear(p.Position.Add(dir.Mul(entry)), e.Position) {
				first, best, contact = e, entry, projectileContact{shield: true, position: p.Position.Add(dir.Mul(entry))}
			}
		}
		r := p.Radius + e.Radius
		if w.king != nil && e == w.king.boss {
			if to, until := w.kingMotionNext(); until > .0001 && to.Distance(e.Position) > .0001 {
				t, shotAt, bossAt, hit := movingProjectileEntry(p.Position, end, e.Position, to, shotTill, until, r)
				if hit {
					entry := d.Length() * t / shotTill
					if entry <= best && (entry < best || first == nil || e.ID < first.ID) && w.Dungeon.LineClear(shotAt, bossAt) {
						first, best = e, entry
						contact = projectileContact{moving: true, position: bossAt, lead: 1 - t}
					}
				}
				// Do not also hit the old centre after it moved away.
				continue
			}
		}
		if w.lich != nil && e == w.lich.boss {
			if to, ok := w.lichMotionNext(); ok && to.Distance(e.Position) > .0001 {
				t, shotAt, bossAt, hit := movingProjectileEntry(p.Position, end, e.Position, to, shotTill, 1, r)
				if hit {
					entry := d.Length() * t / shotTill
					if entry <= best && (entry < best || first == nil || e.ID < first.ID) && w.Dungeon.LineClear(shotAt, bossAt) {
						first, best = e, entry
						contact = projectileContact{moving: true, position: bossAt, lead: 1 - t}
					}
				}
				continue
			}
		}
		offset := e.Position.Sub(p.Position)
		along := offset.Dot(dir)
		across := offset.Dot(dir.Perp())
		if across*across > r*r || (along <= 0 && offset.Dot(offset) > r*r) {
			continue
		}
		entry := max(float32(0), along-float32(math.Sqrt(float64(r*r-across*across))))
		if entry > best || (entry == best && first != nil && e.ID >= first.ID) {
			continue
		}
		if w.Dungeon.LineClear(p.Position.Add(dir.Mul(entry)), e.Position) {
			first, best = e, entry
			contact = projectileContact{}
		}
	}
	return first, contact
}

func (w *World) updateTraps(dt float32) {
	for id, t := range w.Traps {
		t.Life -= dt
		if t.ArmTime > 0 {
			t.ArmTime -= dt
		}
		if t.Life <= 0 {
			delete(w.Traps, id)
			continue
		}
		if t.ArmTime > 0 || t.Triggered {
			continue
		}
		triggered := false
		if t.Hostile {
			for _, p := range w.targets() {
				if !p.Dead && p.Position.Distance(t.Position) < 1 {
					w.applyCondition(p, protocol.Slow, t.OwnerID, 75)
					triggered = true
					break
				}
			}
		} else {
			var first *Enemy
			for _, e := range w.Enemies {
				if e.targetable() && e.Position.Distance(t.Position) < 1 && w.Dungeon.LineClear(t.Position, e.Position) && (first == nil || e.ID < first.ID) {
					first = e
				}
			}
			if first != nil {
				first.RootUntil = max(first.RootUntil, w.Time+t.RootDuration)
				for _, e := range w.Enemies {
					if e != first && e.targetable() && e.Position.Distance(t.Position) <= t.Radius && w.Dungeon.LineClear(t.Position, e.Position) {
						e.SlowUntil = max(e.SlowUntil, w.Time+t.SlowDuration)
						if t.RootAll {
							e.RootUntil = max(e.RootUntil, w.Time+t.RootDuration)
						}
					}
				}
				triggered = true
				w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.Snare, Center: t.Position, Radius: t.Radius, Until: w.Time + .5}})
			}
		}
		if triggered {
			t.Triggered = true
			t.Life = .45
		}
	}
}
