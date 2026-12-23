package simulation

import (
	"fmt"
	"hash/fnv"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// EnableCurse decorates a generated or maze run without consuming generation or combat RNG.
func (w *World) EnableCurse(withRune bool) {
	defer func() { w.bloodRoom = w.curse.Room }()
	if room := w.Dungeon.MazeCurse(w.seed); room != nil {
		gate := w.Dungeon.Opening(w.Dungeon.Neighbors(room.ID)[0])
		w.curse = protocol.Curse{Room: room.ID, WithRune: withRune, Position: gate.Position.Add(gate.Inward.Mul(2.5)).Add(gate.Inward.Perp().Mul(1.4))}
		return
	}
	n := 0
	for _, room := range w.Dungeon.Route() {
		if !room.Combat() {
			continue
		}
		n++
		if n == 2 {
			w.curse = protocol.Curse{Room: room.ID, WithRune: withRune, Position: protocol.Vec2{X: room.Bounds.Center().X, Y: room.Bounds.Max.Y - 2.5}}
			return
		}
	}
}

func (w *World) resolveRunes() {
	if !w.curse.WithRune || w.curse.Open {
		return
	}
	resolve := func(p *Player) {
		r := p.rune
		if r.Due == 0 || w.Tick < r.Due {
			return
		}
		p.rune = protocol.Rune{}
		if p.Position.Distance(r.Position) <= protocol.RuneRadius {
			w.damagePlayerAlong(p, 6, p.Position.Sub(r.Position))
		}
	}
	for _, p := range w.sortedPlayers() {
		resolve(p)
	}
	for _, p := range w.saved {
		resolve(p)
	}
}

// Re-evaluate eligibility if a normal fountain changed the loadout.
// Bind confirmation to the actual skill so an old preview cannot buy a new one.
func (w *World) dealFor(p *Player) protocol.Deal {
	if p.deal.Resolved() || !w.curse.Open || p.Dead {
		return p.deal
	}
	pool := []protocol.SkillID{}
	for _, id := range append([]protocol.SkillID{protocol.BasicAttack, protocol.Dash}, config.UpgradeableSkills[p.Class]...) {
		if id != protocol.BasicAttack && id != protocol.Dash && !p.equipped(id) {
			continue
		}
		if !p.Upgrades[protocol.Upgrade{Ability: id, Rarity: "Epic"}] {
			pool = append(pool, id)
		}
	}
	hash := fnv.New64a()
	fmt.Fprintf(hash, "curse/%d/%q/%q", w.seed, p.Name, p.Class)
	if len(pool) == 0 || p.Resources.MaxHP <= protocol.CurseCost {
		fmt.Fprintf(hash, "/chains/%t", p.Resources.MaxHP <= protocol.CurseCost)
		return protocol.Deal{Token: hash.Sum64() | 1}
	}
	id := pool[hash.Sum64()%uint64(len(pool))]
	fmt.Fprintf(hash, "/%q", id)
	return protocol.Deal{Token: hash.Sum64() | 1, Upgrade: protocol.Upgrade{Ability: id, Rarity: "Epic"}}
}

func (w *World) chooseDeal(p *Player, a protocol.Action) error {
	d := w.dealFor(p)
	if !w.curse.Open || w.inCombat() || p.Offer.Token != 0 || p.RoomID != w.curse.Room || w.Dungeon.FindRoom(p.Position) != w.curse.Room || p.Position.Distance(w.curse.Position) > config.InteractionRange ||
		d.Token == 0 || a.OfferToken != d.Token || a.Slot != "" || a.TargetSlot != "" || a.Choice < 1 || a.Choice > 3 || (a.Choice == 1 && d.Upgrade.Ability == "") {
		return fmt.Errorf("invalid cursed fountain choice")
	}
	d.Token = 0
	if a.Choice == 1 {
		p.Resources.HP, p.Resources.MaxHP = p.Resources.AfterDeal()
		p.Upgrades[d.Upgrade] = true
		d.Accepted = true
	} else if a.Choice == 3 {
		d = protocol.Deal{Chains: true}
	} else {
		d.Declined = true
	}
	p.deal = d
	return nil
}
