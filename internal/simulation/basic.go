package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"sort"
)

func advance(count *int, period int) bool {
	*count = (*count + 1) % period
	return *count == 0
}

func (w *World) swing(p *Player, damage float32) {
	minDot := float32(.25)
	if p.swordStep != 0 {
		minDot = config.SwordChain[p.swordStep-1].MinDot
	}
	var targets []*Enemy
	for _, e := range w.Enemies {
		offset := e.Position.Sub(p.Position)
		if e.targetable() && offset.Length() <= p.AttackRange+e.Radius && offset.Normalize().Dot(p.AttackAim) >= minDot && w.Dungeon.LineClear(p.Position, e.Position) {
			targets = append(targets, e)
		}
	}
	if len(targets) == 0 {
		return
	}
	if p.Upgrades.Basic("Rare") && advance(&p.BasicProgress.Rare, config.SwordCritEvery) {
		damage *= config.SwordCrit
	}
	bonus := w.swingBonus(p, len(targets))
	returnCut := false
	for _, e := range targets {
		first := len(w.HitEffects)
		hp := e.HP
		hit := basicDamage(e, damage, p.bonus(protocol.Feather)+bonus, p.bonus(protocol.Fang), p.bonus(protocol.HunterTip))
		if w.knightParry(e, p.Position.Sub(e.Position), hit) {
			continue
		}
		w.dealDirectionalHit(e, hit, p.ID, protocol.BasicAttack, p, p.Position.Sub(e.Position), false)
		if e.HP < hp && e.RoomID == p.RoomID && isFootworkThreat(e) {
			returnCut = true
		}
		if e.HP < hp && !e.Dead && e.State != config.GuardBreak && !e.immovable() && p.swordStep == 3 && e.RoomID == p.RoomID {
			duration := config.SwordFinisherFlinch
			if e.Elite {
				duration *= .5
			}
			e.interrupt(w.Tick)
			e.State, e.StateLeft = "stunned", max(e.StateLeft, duration)
		}
		if len(w.HitEffects) > first {
			w.HitEffects[first].Sword = &protocol.SwordContact{Owner: p.ID, Step: p.swordStep, Direction: p.AttackAim, Kill: e.Dead}
		}
		if e.Dead && p.AvatarUntil > w.Time && p.AvatarExtensions < config.AvatarExtensionLimit && p.Upgrades[protocol.Upgrade{Ability: protocol.Avatar, Rarity: "Legendary"}] {
			p.AvatarUntil++
			p.AvatarExtensions++
		}
	}
	if returnCut {
		w.redeemCountercut(p)
	}
	if p.Upgrades.Basic("Epic") && advance(&p.BasicProgress.Epic, config.SwordHealEvery) {
		w.basicHeal(p, config.SwordHeal)
	}
	if p.Upgrades.Basic("Legendary") && advance(&p.BasicProgress.Legendary, config.SwordWaveEvery) {
		w.swordWave(p)
	}
}

func (w *World) swordWave(p *Player) {
	length := float32(config.SwordWaveLength)
	end := p.Position.Add(p.AttackAim.Mul(length))
	if !w.Dungeon.LineClear(p.Position, end) {
		end = w.clipSegment(p.Position, end)
		length = end.Distance(p.Position)
	}
	w.basicBeam(p.Position, end, config.SwordWaveRadius)
	for _, e := range w.Enemies {
		delta := e.Position.Sub(p.Position)
		along := delta.Dot(p.AttackAim)
		side := delta.Dot(p.AttackAim.Perp())
		if e.targetable() && along >= 0 && along <= length && side >= -config.SwordWaveRadius && side <= config.SwordWaveRadius && w.Dungeon.LineClear(p.Position, e.Position) {
			w.damageEnemy(e, config.SwordWaveDamage, p.ID)
		}
	}
}

func (w *World) basicBeam(from, to protocol.Vec2, radius float32) {
	w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.BasicAttack, Path: []protocol.Vec2{from, to}, Radius: radius, Until: w.Time + config.BasicBeamSeconds}})
}

func (w *World) basicHeal(p *Player, hp float32) {
	w.basicHealTarget(p, p, hp)
}

func (w *World) basicHealTarget(caster, target *Player, hp float32) {
	w.restoreHP(caster, target, hp, protocol.BasicAttack)
	w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.Heal, Center: target.Position, Radius: .85, Until: w.Time + .45}})
}

func (w *World) boltHit(p *Player, first *Enemy) {
	if p == nil || p.Dead {
		return
	}
	if p.Upgrades.Basic("Rare") {
		p.Resources.Mana = min(p.Resources.MaxMana, p.Resources.Mana+config.BoltMana)
		w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.Aegis, Center: p.Position, Radius: .7, Until: w.Time + .3}})
	}
	if p.Upgrades.Basic("Epic") && advance(&p.BasicProgress.Epic, config.BoltHealEvery) {
		if target, _ := w.healTargets(p, 8); target != nil {
			w.basicHealTarget(p, target, config.BoltHeal)
		}
	}
	if !p.Upgrades.Basic("Legendary") {
		return
	}
	var targets []*Enemy
	for _, e := range w.Enemies {
		if e != first && e.targetable() && first.Position.Distance(e.Position) <= config.BoltChainRange && w.Dungeon.LineClear(first.Position, e.Position) {
			targets = append(targets, e)
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		da, db := first.Position.Distance(a.Position), first.Position.Distance(b.Position)
		if da == db {
			return a.ID < b.ID
		}
		return da < db
	})
	for _, e := range targets[:min(len(targets), config.BoltChainTargets)] {
		w.basicBeam(first.Position, e.Position, 0)
		w.damageEnemy(e, config.BoltChainDamage, p.ID)
	}
}
