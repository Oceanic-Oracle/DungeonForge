package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
)

// Keep the disguise out of the enemy list. Pets, area effects and a
// lingering arrow from the previous fight must not open it for the group.
func (w *World) placeLure(room *d.Room) {
	w.lure = &p.Chest{Room: room.ID, Position: w.chestPosition(room)}
}

func (w *World) awakenMimic(h *Player, attack bool) error {
	invalid := fmt.Errorf("no chest in reach")
	l := w.lure
	if l == nil || h.RoomID != l.Room || w.Dungeon.FindRoom(h.Position) != l.Room || w.inCombat() || w.waitingForReward() || !w.Dungeon.LineClear(h.Position, l.Position) {
		return invalid
	}
	delta := l.Position.Sub(h.Position)
	if attack {
		if delta.Length() > h.AttackRange+.72 || delta.Dot(h.AttackAim) <= 0 || delta.Sub(h.AttackAim.Mul(delta.Dot(h.AttackAim))).Length() > .82 {
			return invalid
		}
	} else if delta.Length() > config.InteractionRange {
		return invalid
	}
	room := w.Dungeon.Room(l.Room)
	if room == nil || room.State != d.RoomCleared || !w.clearOfDoors(h.Position, room) || !w.gatherParty(room, h) {
		return invalid
	}
	w.lure = nil
	w.participants = map[*Player]bool{}
	for _, hero := range w.Players {
		if !hero.Dead {
			w.participants[hero] = true
		}
	}
	room.State = d.RoomActive
	w.Dungeon.SetRoomDoors(room, true)
	w.wave = p.WaveState{}
	e := w.spawnEnemy(room, d.Spawn{Kind: p.Mimic, Position: l.Position})
	w.mimic = e
	e.MaxHP *= 1 + .6*float32(max(0, len(w.participants)-1))
	e.HP = e.MaxHP
	e.TargetID = h.ID
	e.Aim = h.Position
	if attack {
		e.State, e.StateLeft = "stunned", .75
	} else {
		w.beginDarkCast(e, p.MimicBite, h.Position, config.MimicWakeTicks)
	}
	w.emit(p.Event{Kind: p.EventCombatStart, RoomID: room.ID, Text: "Mimic!"})
	return nil
}

// This is an optional second fight inside an already rewarded hall. Don't
// recharge a fountain, count the hall or award room recovery again.
func (w *World) finishMimic(r *d.Room) {
	w.releaseCaptive(w.mimic)
	w.mimic = nil
	r.State = d.RoomCleared
	w.Dungeon.SetRoomDoors(r, false)
	drop := rollRelic(w.seed, r.ID)
	drop.Rank = 2
	w.chests = append(w.chests, p.Chest{Room: r.ID, Position: w.chestPosition(r)})
	for h := range w.participants {
		h.pending = append(h.pending, drop)
		h.Relics.Shards += 2
		h.Relics.Revision++
		h.Relics.LastTick = w.Tick
		h.resetCombatEffects()
	}
	w.participants = nil
	w.syncRewardLocks()
	w.emit(p.Event{Kind: p.EventCombatEnd, RoomID: r.ID, Text: "Mimic defeated · +2 shards"})
}

func (w *World) updateMimic(e *Enemy, h *Player, dt float32) {
	e.Velocity = p.Vec2{}
	if w.Tick < e.SwarmReadyTick {
		return
	}
	e.Aim = h.Position
	delta := h.Position.Sub(e.Position)
	dist := delta.Length()
	if w.Dungeon.LineClear(e.Position, h.Position) {
		if dist < config.MimicReach && e.AttackCooldown <= 0 {
			w.beginDarkCast(e, p.MimicBite, h.Position, config.MimicBiteTicks)
			return
		}
		if dist > 3 && dist <= config.MimicTongue && e.HealCooldown <= 0 {
			w.beginDarkCast(e, p.MimicPull, w.lanePoint(h, .32), config.MimicTongueTicks)
			e.HealCooldown = 3.1
			return
		}
		if dist > 2.6 && dist < 10 && e.DodgeCooldown <= 0 {
			landing := w.lanePoint(h, .4)
			dir := landing.Sub(e.Position)
			if dir.Length() > 9.5 {
				landing = e.Position.Add(dir.Normalize().Mul(9.5))
			}
			w.beginDarkCast(e, p.MimicLeap, landing, config.MimicLeapTicks)
			e.DodgeCooldown = 2.5
			return
		}
	}
	e.State = "move"
	speed := config.Monsters[e.Kind].Speed
	if e.SlowUntil > w.Time {
		speed *= .5
	}
	if dist > 1.3 {
		w.advanceMelee(e, delta.Normalize(), speed, dt)
	}
}

func (w *World) releaseCaptive(e *Enemy) {
	if h := e.captive; h != nil {
		if h.conditions[p.Stun].Source == e.ID {
			w.removeCondition(h, p.Stun)
			if !h.Dead && h.RoomID == e.RoomID && h.Position.Distance(e.Position) < .9 {
				dir := e.Aim.Sub(e.Position).Normalize()
				for i := 0; i < 5; i++ {
					h.Position = w.moveHero(h.Position, dir.Mul(.18))
				}
			}
		}
		e.captive = nil
	}
}

func (w *World) resolveMimic(e *Enemy) {
	h := w.undeadTarget(e.TargetID)
	if e.State == p.MimicSwallow && (e.captive == nil || h != e.captive || h.Dead || h.conditions[p.Stun].Source != e.ID || h.Position.Distance(e.Position) > config.MimicReach) {
		w.releaseCaptive(e)
		e.interrupt(w.Tick)
		return
	}
	if e.State == p.MimicSwallow && h.Position.Distance(e.Position) > .32 {
		h.Position = w.moveHero(h.Position, e.Position.Sub(h.Position).Normalize().Mul(.14))
	}
	if e.State == p.MimicReel {
		if h == nil || h.Dead || h.RoomID != e.RoomID || h.InvulnerableUntil > w.Time || w.immune(h) || h.AvatarUntil > w.Time || !w.Dungeon.LineClear(e.Position, h.Position) || e.healStartHP-e.HP >= config.MimicReleaseDamage {
			e.interrupt(w.Tick)
			return
		}
		// Substeps keep the pull collision-safe. Render the moving target on
		// every snapshot instead of teleporting the entire tongue length.
		for i := 0; i < 5; i++ {
			delta := e.Position.Sub(h.Position)
			if delta.Length() <= 1.35 {
				break
			}
			h.Position = w.moveHero(h.Position, delta.Normalize().Mul(.205))
		}
		e.Aim = h.Position
		if h.Position.Distance(e.Position) <= 1.55 {
			w.beginDarkCast(e, p.MimicBite, h.Position, config.MimicBiteTicks)
			return
		}
	}
	if e.State == p.MimicLeap && e.ImpactTick < w.Tick+config.MimicAirTicks && e.RootUntil <= w.Time {
		delta := e.SwarmPoint.Sub(e.Position)
		e.Position = w.moveEnemy(e, delta.Mul(1/float32(max(1, int64(e.ImpactTick)-int64(w.Tick)+1))))
	}
	if w.Tick < e.ImpactTick {
		return
	}
	if e.State == p.MimicLeap {
		for _, t := range w.targets() {
			if t.RoomID == e.RoomID && !t.Dead && t.Position.Distance(e.Position) <= config.MimicLanding && w.Dungeon.LineClear(e.Position, t.Position) {
				w.enemyHit(e.ID, t, e.Damage)
			}
		}
	} else if h != nil && !h.Dead && h.RoomID == e.RoomID && h.InvulnerableUntil <= w.Time && w.Dungeon.LineClear(e.Position, h.Position) {
		delta := h.Position.Sub(e.Position)
		switch e.State {
		case p.MimicPull:
			if delta.Length() <= config.MimicTongue && h.Position.Distance(e.SwarmPoint) < 1.25 && !w.immune(h) && h.AvatarUntil <= w.Time {
				e.healStartHP = e.HP
				w.beginDarkCast(e, p.MimicReel, h.Position, config.MimicReelTicks)
				return
			}
		case p.MimicBite:
			if delta.Length() <= config.MimicReach && delta.Dot(e.Aim.Sub(e.Position)) >= 0 {
				w.enemyHit(e.ID, h, e.Damage)
				if !e.Dead && !h.Dead && h.Owner == 0 && e.StunCooldown <= 0 && w.applyCondition(h, p.Stun, e.ID, config.MimicHoldTicks+1) {
					e.captive = h
					e.healStartHP = e.HP
					e.StunCooldown = 8
					w.beginDarkCast(e, p.MimicSwallow, h.Position, config.MimicHoldTicks)
					return
				}
			}
		case p.MimicSwallow:
			w.enemyHit(e.ID, h, 10)
		}
	}
	w.releaseCaptive(e)
	if !e.Dead {
		e.AttackCooldown = .55
		e.interrupt(w.Tick)
		e.SwarmReadyTick = w.Tick + config.MimicRecoverTicks
	}
}
