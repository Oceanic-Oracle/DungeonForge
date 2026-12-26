package simulation

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"testing"
)

// Exercise the same training bind/toggle and reliable cast command as the client.
// Each single upgrade is checked independently (not just the "max" preset).
func TestRanger46aPracticeActionsAndUpgrades(t *testing.T) {
	for _, id := range []p.SkillID{p.HareTurn, p.Flintskip, p.Wallpin, p.QuarryBell, p.FletchingWind, p.RoyalFalcon} {
		for _, rar := range []string{"", "Common", "Rare", "Epic", "Legendary"} {
			t.Run(fmt.Sprintf("%s/%s", id, rar), func(t *testing.T) {
				w := newPracticeTest(t, p.Ranger)
				h := w.Players[1]
				h.Position = p.Vec2{}
				h.RoomID = "hub"
				h.Aim = p.Vec2{X: 1}
				w.Tick = 30
				w.Time = 1
				w.send(p.Action{Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}}, true)
				if rar != "" {
					w.send(p.Action{Command: "toggle", Upgrade: p.Upgrade{Ability: id, Rarity: rar}}, true)
				}
				on := func(s string, b float32) float32 {
					if rar == s {
						return b
					}
					return 0
				}
				at := func(id p.EntityID, x, y float32) *Enemy { return dummyTarget(w.World, id, x, y) }
				step := func(n int) {
					for i := 0; i < n; i++ {
						w.Tick++
						w.Time = float32(w.Tick) / p.TickRate
						w.updateSkills(config.FixedDelta)
					}
				}
				eq := func(a, b float32) {
					t.Helper()
					if math.Abs(float64(a-b)) > .015 {
						t.Fatalf("got %g, want %g", a, b)
					}
				}
				one, two, three := at(180, 2, 0), at(181, 3, 0), at(182, 4, 0)
				var fourth *Enemy
				if id == p.HareTurn {
					fourth = at(183, -1, 0)
				}
				if id == p.Flintskip {
					fourth = at(183, 2, 6)
					two.Position = p.Vec2{X: 2, Y: 2}
					three.Position = p.Vec2{X: 2, Y: 4}
					if rar == "Rare" {
						two.Position.Y = 4.8
						three.Position.Y = 7.6
						fourth.Position.Y = -6 // Keep the extended first jump isolated.
					}
				}
				if id == p.Wallpin {
					one.Position = p.Vec2{X: 7, Y: 4}
					h.Position = p.Vec2{Y: 4}
					two.Position.Y = -3
					three.Position.Y = -3
				}
				if id == p.QuarryBell {
					two.Position = p.Vec2{X: 2, Y: 3}
					three.Position = p.Vec2{X: 2, Y: 4}
				}
				aim := p.Vec2{X: 14, Y: h.Position.Y}
				use := p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: aim}
				cost := config.SkillStats(id, config.Classes[p.Ranger].Abilities[id], h.Upgrades).Mana
				h.Resources.Mana = cost - 1
				w.send(use, false)
				if h.Resources.Mana != cost-1 || len(h.Cooldowns) != 0 || len(w.Areas) > 0 {
					t.Fatal("unfunded cast mutated world")
				}
				h.Resources.Mana = 100
				w.send(use, true)
				eq(h.Resources.Mana, 100-cost)
				if h.Cooldowns[id] == 0 || len(w.Areas) != 1 || w.Areas[0].Owner != h.ID {
					t.Fatal("missing paid authoritative cast")
				}
				w.send(use, false)
				eq(h.Resources.Mana, 100-cost)
				switch id {
				case p.HareTurn:
					eq(1000-one.HP, 30+on("Common", 7))
					eq(h.Position.X, -2.4-on("Rare", 1.2))
					eq(one.SlowUntil, on("Epic", 2.5))
					eq(1000-two.HP, on("Legendary", 30*.7))
					eq(h.InvulnerableUntil, 0)
					eq(fourth.RootUntil, 1.85)
					eq(one.RootUntil, 0)
				case p.Flintskip:
					eq(1000-one.HP, 30+on("Common", 6))
					eq(1000-two.HP, 18+on("Epic", 9))
					eq(1000-three.HP, 25+on("Epic", 9))
					eq(1000-fourth.HP, on("Legendary", 32))
					eq(w.Areas[0].Radius, 3.4+on("Rare", 2))
				case p.Wallpin:
					eq(1000-one.HP, 64+on("Common", 8))
					eq(one.RootUntil, 2.25+on("Epic", .75))
					eq(w.Areas[0].Radius, 1.55+on("Rare", 1))
					// In the open, only the upgraded pre-slowed target gets pinned. Rare actually pushes an extra metre.
					clear(h.Cooldowns)
					one.Position = p.Vec2{X: 1, Y: 4}
					one.RootUntil = 0
					one.SlowUntil = 9
					w.send(use, true)
					eq(one.Position.X, 2.55+on("Rare", 1))
					eq(one.RootUntil, on("Legendary", 2.25))
					eq(1000-one.HP, 64+34+on("Common", 16)+on("Legendary", 30))
				case p.QuarryBell:
					eq(cost, 25-on("Common", 5))
					eq(one.HP, 1000)
					step(1)
					eq(one.HP, 1000)
					w.damageEnemy(one, 1, h.ID)
					step(1)
					eq(one.HP, 999-32.5-on("Epic", 16))
					eq(two.HP, 1000-on("Rare", 16.5))
					eq(three.HP, 1000)
					if (one.RootUntil > w.Time) != (rar == "Legendary") {
						t.Fatal("shatter control")
					}
					hp := one.HP
					step(20)
					eq(one.HP, hp)
				case p.FletchingWind:
					z := w.Areas[0]
					eq(z.Until-w.Time, 3.5+on("Common", 1))
					eq(z.Path[0].Distance(z.Path[1]), 5.3+on("Rare", 1.5))
					step(1)
					eq(one.HP, 968)
					slowEnd := one.SlowUntil
					eq(slowEnd, w.Time+1.6)
					one.Position.Y = 5
					step(1)
					one.Position.Y = 0
					count := 3 + int(on("Epic", 2))
					var first, last *Projectile
					for i := 0; i < count+1; i++ {
						v := w.spawnProjectile(p.Arrow, three.ID, true, p.Vec2{X: 2.24}, p.Vec2{X: -1}, 16, 6, .10, 1)
						if i == 0 {
							first = v
						}
						last = v
					}
					boss := w.spawnProjectile(p.LichBolt, three.ID, true, p.Vec2{X: 2.24}, p.Vec2{X: -1}, 16, 6, .10, 1)
					step(1)
					if w.Projectiles[first.ID] != nil || w.Projectiles[last.ID] == nil || w.Projectiles[boss.ID] == nil {
						t.Fatal("capacity or boss filtering")
					}
					eq(one.HP, 968)
					eq(one.SlowUntil, slowEnd)
					eq(three.HP, 1000-on("Legendary", float32(count)*16))
					step(4)
					eq(one.HP, 968)
				case p.RoyalFalcon:
					eq(cost, 52-on("Common", 10))
					eq(w.Areas[0].Path[1].X, 9.5+on("Rare", 2.5))
					// Move DURING the outbound flight. The return must follow this new lane.
					h.Position = p.Vec2{X: .4, Y: 2}
					for len(w.Areas) > 0 && w.Areas[0].VolleyCount == 1 {
						step(1)
					}
					if len(w.Areas) == 0 || w.Areas[0].Path[1].Distance(h.Position) > .02 {
						t.Fatal("homeward target not re-aimed", w.Areas)
					}
					// Put the second target directly in the sweep; per-leg contact is bounded.
					two.Position = h.Position.Add(w.Areas[0].Path[0].Sub(h.Position).Mul(.5))
					step(65)
					eq(two.HP, 1000-40-32-30-on("Legendary", 24))
					if (h.HasteUntil > 0) != (rar == "Epic") {
						t.Fatal("returning ally haste")
					}
				}
			})
		}
	}
}
func TestRanger46aForbiddenTargets(t *testing.T) {
	w := newPracticeTest(t, p.Ranger)
	h := w.Players[1]
	h.Position = p.Vec2{}
	h.RoomID = "hub"
	h.Aim = p.Vec2{X: 1}
	w.Tick = 30
	w.Time = 1
	for _, id := range []p.SkillID{p.QuarryBell, p.HareTurn, p.Wallpin} {
		w.send(p.Action{Command: "bind", Slot: "Q", Upgrade: p.Upgrade{Ability: id}}, true)
		cast := p.Action{Kind: p.ActionAbility, Slot: "Q", HasAim: true, AimPoint: p.Vec2{X: 6}}
		invalid := cast
		invalid.AimPoint.X = float32(math.NaN())
		w.send(invalid, false)
		before := h.Resources
		switch id {
		case p.QuarryBell:
			w.send(cast, false)
			hidden := dummyTarget(w.World, 208, 2, 0)
			hidden.Kind = p.Lich
			hidden.State = p.Emerging
			w.send(cast, false)
			delete(w.Enemies, hidden.ID)
		case p.HareTurn:
			h.RootedUntil = 4
			w.send(cast, false)
			h.RootedUntil = 0
		case p.Wallpin:
			boss := dummyTarget(w.World, 209, 2, 0)
			boss.Kind = p.Morgrave
			pos := boss.Position
			boss.SlowUntil = 10
			grantSkill(h, id, "Legendary")
			w.send(cast, true)
			if boss.Position != pos || boss.RootUntil != 0 || boss.HP >= 1000 {
				t.Fatal("anchored boss wrongly controlled")
			}
			return
		}
		if before != h.Resources || h.Cooldowns[id] != 0 {
			t.Fatal("rejected cast not atomic", id)
		}
	}
}

func TestRanger46aBellNeedsRealWoundAfterCast(t *testing.T) {
	for _, died := range []bool{false, true} {
		w := newPracticeTest(t, p.Ranger)
		h := w.Players[1]
		h.Position = p.Vec2{}
		h.RoomID = "hub"
		w.send(p.Action{Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: p.QuarryBell}}, true)
		e := dummyTarget(w.World, 92, 3, 0)
		w.damageEnemy(e, 1, 1) // same tick but BEFORE placing the bell: not a trigger
		w.send(p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: e.Position}, true)
		w.updateSkills(config.FixedDelta)
		if len(w.Areas) != 1 || w.Areas[0].StrongFinal {
			t.Fatal("old wound triggered bell")
		}
		near := dummyTarget(w.World, 93, 3, 1)
		if died {
			e.Dead = true
			e.HP = 0 // scripted removal, no damage occurred
		} else {
			w.damageEnemy(e, 90, 1)
			w.damageEnemy(e, 1, 1)
			e.HP = e.MaxHP // a heal between damage and the next simulation update
		}
		w.updateSkills(config.FixedDelta)
		if (near.HP < near.MaxHP) == died {
			t.Fatal("unexpected bell shatter", died, near.HP)
		}
		if !died && (near.HP != 1000-16-24 || e.HP != 1000-32-24) {
			t.Fatal("only echo the first wound, capped at 24", near.HP, e.HP)
		}
	}
}
