package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestEmptySlots(t *testing.T) {
	for class := range config.Classes {
		w, p := newTestWorld(t, class)
		before := p.Resources
		for _, slot := range []protocol.AbilitySlot{"Q", "E", "R"} {
			if w.useAbility(p, slot) == nil || p.Resources != before || len(p.Cooldowns) != 0 {
				t.Fatal(class, slot)
			}
		}
		if len(p.Skills) != 0 || w.attack(p) != nil || w.dash(p) != nil {
			t.Fatal(class)
		}
	}
}

func TestAllSkillEffects(t *testing.T) {
	for _, tc := range []struct {
		class           protocol.ClassID
		skill           protocol.SkillID
		mana, cd        float32
		ordinary, heavy int
	}{
		{protocol.Guardian, protocol.Cleave, 20, 5, 0, 0},
		{protocol.Guardian, protocol.Aegis, 30, 8, 0, 0},
		{protocol.Guardian, protocol.Shout, 40, 12, 0, 0},
		{protocol.Guardian, protocol.Avatar, 70, 35, 0, 0},
		{protocol.Ranger, protocol.PowerShot, 25, 5, 0, 0},
		{protocol.Ranger, protocol.Snare, 25, 8, 0, 0},
		{protocol.Ranger, protocol.Rain, 45, 15, 0, 0},
		{protocol.Ranger, protocol.Hunters, 70, 35, 0, 0},
		{protocol.Cleric, protocol.Heal, 0, 3, 1, 0},
		{protocol.Cleric, protocol.HolyFire, 25, 6, 0, 0},
		{protocol.Cleric, protocol.Wave, 40, 12, 0, 0},
		{protocol.Cleric, protocol.Sanctuary, 0, 25, 0, 1},
	} {
		t.Run(string(tc.skill), func(t *testing.T) {
			w, p := newTestWorld(t, tc.class)
			p.Position = protocol.Vec2{}
			p.Skills[protocol.SlotR] = tc.skill
			p.Resources.HP = 50
			p.SlowUntil = 5
			p.RootedUntil = 5
			e := &Enemy{ID: 40, Radius: .5, HP: 200, MaxHP: 200, Position: protocol.Vec2{Y: 3}, AttackPending: true}
			behind := &Enemy{ID: 41, Radius: .5, HP: 200, Position: protocol.Vec2{Y: -2}}
			w.Enemies[e.ID] = e
			w.Enemies[behind.ID] = behind
			a := protocol.Action{Kind: protocol.ActionAbility, Slot: protocol.SlotR, HasAim: true, AimPoint: e.Position}
			full := p.Resources
			p.Resources.Mana, p.Resources.Ordinary, p.Resources.Heavy = 0, 0, 0
			empty := p.Resources
			if w.cast(p, a) == nil || p.Resources != empty || len(p.Cooldowns) > 0 || e.HP != 200 {
				t.Fatal("cast without resources")
			}
			p.Resources = full
			if err := w.cast(p, a); err != nil {
				t.Fatal(err)
			}
			paid := p.Resources
			if full.Mana-paid.Mana != tc.mana || full.Ordinary-paid.Ordinary != tc.ordinary || full.Heavy-paid.Heavy != tc.heavy || p.Cooldowns[tc.skill] != tc.cd {
				t.Fatal(paid, p.Cooldowns)
			}
			p.Resources.Mana = 100
			p.Resources.Heavy = p.Resources.MaxHeavy
			before := p.Resources
			if w.cast(p, a) == nil || p.Resources != before {
				t.Fatal("cooldown ignored")
			}
			step := func(n int) {
				for i := 0; i < n; i++ {
					w.Step(config.FixedDelta)
				}
			}
			switch tc.skill {
			case protocol.Cleave:
				if e.HP != 155 || behind.HP != 200 {
					t.Fatal("sector")
				}
			case protocol.Aegis:
				w.damagePlayer(p, 50)
				if p.SlowUntil != 0 || p.Resources.HP != 30 || p.ShieldUntil != 4 {
					t.Fatal("shield")
				}
			case protocol.Shout:
				if e.AttackPending || e.StateLeft != 1.5 || e.TauntUntil != 5 || w.selectTarget(e) != p || p.HasteUntil != 4 {
					t.Fatal("shout")
				}
			case protocol.Avatar:
				w.applyCondition(p, protocol.Stun, 50, protocol.TickRate)
				w.damagePlayer(p, 35)
				if p.StunnedUntil > 0 || p.TemporaryHP != 5 || p.Resources.HP != 50 || w.attack(p) != nil {
					t.Fatal("avatar")
				}
				step(14)
				if e.HP != 173 {
					t.Fatal("extended attack", e.HP)
				}
				step(286)
				if p.TemporaryHP != 0 || w.immune(p) {
					t.Fatal("expired avatar")
				}
			case protocol.PowerShot:
				step(10)
				if e.HP != 150 || e.Position.Y <= 3 {
					t.Fatal("power arrow", e)
				}
			case protocol.Snare:
				for _, trap := range w.Traps {
					if trap.Life != 15 {
						t.Fatal(trap)
					}
				}
				e.Position.Y = .4
				w.updateTraps(config.FixedDelta)
				if e.RootUntil != 1.5 || behind.SlowUntil != 3 {
					t.Fatal("snare")
				}
			case protocol.Rain:
				step(14)
				if e.HP != 200 {
					t.Fatal("early tick")
				}
				step(1)
				if e.HP != 190 {
					t.Fatal("missing tick")
				}
				step(115)
				if e.HP != 120 || behind.HP != 200 || len(w.Areas) > 0 {
					t.Fatal("rain", e.HP)
				}
			case protocol.Hunters:
				if len(w.Snapshot().Ghosts) != 2 {
					t.Fatal("summon")
				}
				p.LastTarget = e.ID
				p.Input.Move = protocol.Vec2{Y: -1}
				p.SlowUntil, p.RootedUntil = 0, 0
				step(1)
				if len(w.Projectiles) != 2 {
					t.Fatal("independent shots")
				}
				for _, arrow := range w.Projectiles {
					if arrow.Damage != 7.5 || w.Ghosts[arrow.OwnerID] == nil || arrow.Velocity.Y <= 0 {
						t.Fatal(arrow)
					}
				}
				step(9)
				if e.HP != 185 {
					t.Fatal("ghost damage", e.HP)
				}
				for _, g := range w.Ghosts {
					if g.Velocity.Length() == 0 || g.Resources.HP != 30 {
						t.Fatal("movement or health")
					}
					enemy := &Enemy{Position: g.Position}
					if w.selectTarget(enemy) != g {
						t.Fatal("ghost not targetable")
					}
					for i := 0; i < 2; i++ {
						w.spawnProjectile(protocol.Arrow, 90, true, g.Position, protocol.Vec2{Y: 1}, 15, 15, .18, 2)
						w.updateProjectiles(config.FixedDelta)
					}
					if !g.Dead || len(w.Ghosts) != 1 {
						t.Fatal("ghost death")
					}
					break
				}
				step(290)
				if len(w.Ghosts) != 0 || len(w.Snapshot().Ghosts) > 0 {
					t.Fatal("expiry")
				}
			case protocol.Heal:
				if p.Resources.HP != 80 {
					t.Fatal("heal")
				}
			case protocol.HolyFire:
				step(10)
				if e.HP != 170 {
					t.Fatal("hit")
				}
				step(130)
				if e.HP != 146 {
					t.Fatal("burn", e.HP)
				}
			case protocol.Wave:
				if e.HP != 160 || e.Position.Y < 5.95 || e.AttackPending || p.RootedUntil > 0 || p.SlowUntil > 0 {
					t.Fatal("wave", e)
				}
			case protocol.Sanctuary:
				w.damagePlayer(p, 20)
				w.applyCondition(p, protocol.Stun, 50, 2*protocol.TickRate)
				if p.Resources.HP != 37 || p.StunnedUntil > 0 {
					t.Fatal("protection")
				}
				step(240)
				if e.HP != 160 || p.Resources.HP != 77 || w.sanctified(p) {
					t.Fatal(e.HP, p.Resources)
				}
			}
		})
	}
}

func TestRejectedTargets(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	before := p.Resources
	for _, skill := range []protocol.SkillID{protocol.Heal, protocol.Cleave, protocol.Sanctuary} {
		p.Skills["E"] = skill
		if w.cast(p, protocol.Action{Slot: "E", HasAim: true, AimPoint: protocol.Vec2{Y: 50}}) == nil || p.Resources != before || len(p.Cooldowns) > 0 {
			t.Fatal(skill)
		}
	}
}
func TestCooldownElapsedAndSnareLimit(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Skills["E"] = protocol.Snare
	for i := 0; i < 3; i++ {
		p.Cooldowns[protocol.Snare] = 0
		if err := w.useAbility(p, "E"); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.Traps) != 2 {
		t.Fatal("trap limit")
	}
	p.Skills["Q"] = protocol.Hunters
	p.Resources.Mana = 100
	if err := w.useAbility(p, "Q"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 35*protocol.TickRate-1; i++ {
		w.Step(config.FixedDelta)
	}
	if w.useAbility(p, "Q") == nil || len(w.Traps) != 0 {
		t.Fatal("early cast or expired trap")
	}
	w.Step(config.FixedDelta)
	if err := w.useAbility(p, "Q"); err != nil {
		t.Fatal(err)
	}
}
