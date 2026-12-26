package simulation

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

// Go through the same authoritative cast command that the game client sends.
// Delayed beats advance on simulation ticks, never frame or wall time.
func TestCleric46AAllCards(t *testing.T) {
	for _, id := range []p.SkillID{p.SunNeedle, p.CenserSweep, p.PilgrimOil, p.JudgmentBell, p.VotiveThread, p.SeraphDescent} {
		for _, rarity := range []string{"base", "Common", "Rare", "Epic", "Legendary"} {
			t.Run(string(id)+"/"+rarity, func(t *testing.T) {
				w, h := newTestWorld(t, p.Cleric)
				h.Position = p.Vec2{}
				w.Dungeon.Rooms[0].Bounds = dungeon.Rect{Min: p.Vec2{X: -20, Y: -20}, Max: p.Vec2{X: 20, Y: 20}}
				w.Dungeon.Props = nil
				point := p.Vec2{X: 4}
				h.Resources.HP = 50
				h.Skills[p.SlotQ] = id
				if rarity != "base" {
					grantSkill(h, id, rarity)
				}
				com, rare, epic, leg := rarity == "Common", rarity == "Rare", rarity == "Epic", rarity == "Legendary"
				cast := func(mana, cd float32, ord, heavy int) {
					q := p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 1, HasAim: true, AimPoint: point}
					h.Resources.Mana = 0
					h.Resources.Ordinary = 0
					h.Resources.Heavy = 0
					if err := w.ApplyAction(h.ID, q); err == nil || len(w.Areas) > 0 || len(h.Cooldowns) > 0 {
						t.Fatal("cast without payment")
					}
					h.Resources.Mana, h.Resources.Ordinary, h.Resources.Heavy = mana, ord, heavy
					q.Sequence++
					if err := w.ApplyAction(h.ID, q); err != nil {
						t.Fatal(err)
					}
					if h.Resources.Mana != 0 || h.Resources.Ordinary != 0 || h.Resources.Heavy != 0 || h.Cooldowns[id] != cd {
						t.Fatal(h.Resources, h.Cooldowns)
					}
					h.Resources.Mana = 100
					h.Resources.Ordinary = 2
					h.Resources.Heavy = 1
					q.Sequence++
					if err := w.ApplyAction(h.ID, q); err == nil {
						t.Fatal("cast on cooldown")
					}
					clear(h.Upgrades) // A zone keeps its stats even if its slot is later changed.
				}
				bonus := func(test bool, amount float32) float32 {
					if test {
						return amount
					}
					return 0
				}
				switch id {
				case p.SunNeedle:
					a := dummyTarget(w, 80, 2, 0)
					b := dummyTarget(w, 81, 3, 0)
					third := dummyTarget(w, 82, 4, 0)
					outside := dummyTarget(w, 83, 1, 1.3)
					if rare {
						a.Position.X = 10.4
						b.Position.X = 11.4
						third.Position.X = 15
					}
					cast(14, 4, 0, 0)
					if a.HP != 972-bonus(com, 6) || b.HP != a.HP-12 || third.HP != 1000-bonus(epic, 52) || outside.HP != 1000 || h.Resources.HP != 50+bonus(leg, 6) {
						t.Fatal(a.HP, b.HP, third.HP, outside.HP, h.Resources)
					}
				case p.CenserSweep:
					e := dummyTarget(w, 80, 1, 0)
					e.RoomID = "start"
					one := w.spawnProjectile(p.Arrow, 80, true, p.Vec2{X: 1}, p.Vec2{X: -1}, 5, 15, .1, 3)
					w.spawnProjectile(p.Net, 80, true, p.Vec2{X: 1.2}, p.Vec2{X: -1}, 5, 15, .1, 3)
					three := w.spawnProjectile(p.Bolt, 80, true, p.Vec2{X: 1.4}, p.Vec2{X: -1}, 5, 15, .1, 3)
					boss := w.spawnProjectile(p.LichBolt, 80, true, p.Vec2{}, p.Vec2{X: 1}, 5, 15, .1, 3)
					friendly := w.spawnProjectile(p.Bolt, h.ID, false, p.Vec2{}, p.Vec2{X: 1}, 5, 15, .1, 3)
					if rare {
						one.Position.X = 2.7
						three.Position.X = 3.5
					}
					cast(18-bonus(com, 4), 6, 0, 0)
					if e.Position.X < 1.6 || w.Projectiles[one.ID] != nil || (w.Projectiles[three.ID] == nil) != epic || w.Projectiles[boss.ID] == nil || w.Projectiles[friendly.ID] == nil || e.HP != 976-bonus(leg, 26) {
						t.Fatal(e, len(w.Projectiles))
					}
				case p.PilgrimOil:
					h.Position = point
					h.RootedUntil = 4
					enemy := dummyTarget(w, 80, 4, .9)
					edge := dummyTarget(w, 81, 4, 2.65)
					immune := dummyTarget(w, 82, 4, .6)
					immune.Kind = p.Morgrave
					cast(16, 8-bonus(com, 2), 0, 0)
					if enemy.SlowUntil != .65+bonus(epic, .8) || h.HasteUntil != enemy.SlowUntil || (h.RootedUntil == 0) != leg || (edge.SlowUntil > 0) != rare || immune.SlowUntil > 0 {
						t.Fatal(enemy.SlowUntil, h.HasteUntil, h.RootedUntil, edge.SlowUntil)
					}
					h.RootedUntil = 2
					advanceClericEffects(w, 1)
					if h.RootedUntil != 2 {
						t.Fatal("repeat cleanse")
					}
				case p.JudgmentBell:
					e := dummyTarget(w, 80, 4, .2)
					e.RootUntil = 1
					edge := dummyTarget(w, 81, 4, 3)
					boss := dummyTarget(w, 82, 4, 1)
					boss.Kind = p.Morgrave
					cast(29-bonus(com, 5), 8, 0, 0)
					advanceClericEffects(w, 15)
					if e.HP != 1000 {
						t.Fatal("early hit")
					}
					advanceClericEffects(w, 1)
					if e.HP != 940-bonus(epic, 20) || e.State != "stunned" || (edge.HP < 1000) != rare || boss.HP != 940 || boss.State == "stunned" {
						t.Fatal(e, edge, boss)
					}
					advanceClericEffects(w, 20)
					if e.HP != 940-bonus(epic, 20)-bonus(leg, 20) {
						t.Fatal(e.HP)
					}
				case p.VotiveThread:
					if rare {
						point.X = 8.6
					}
					e := dummyTarget(w, 80, 2, .1)
					far := dummyTarget(w, 81, 2, 1.6)
					ally := &Player{ID: 5, Position: p.Vec2{X: 1}, Resources: p.Resources{HP: 12, MaxHP: 100}, RootedUntil: 8}
					w.Players[5] = ally
					dead := &Player{ID: 6, Dead: true, Position: ally.Position, Resources: p.Resources{MaxHP: 100}}
					w.Players[6] = dead
					cast(0, 10, 1, 0)
					advanceClericEffects(w, 20)
					if e.HP != 1000 {
						t.Fatal("early thread")
					}
					n := 3 + int(bonus(epic, 1))
					advanceClericEffects(w, n*21-20)
					if e.HP != 1000-float32(n)*(14+bonus(com, 3)+bonus(rare, 8)) || far.HP != 1000 || ally.Resources.HP != 12+float32(n)*7+bonus(leg, 7) || (ally.RootedUntil == 0) != leg || dead.Resources.HP != 0 {
						t.Fatal(e.HP, ally, dead)
					}
				case p.SeraphDescent:
					e := dummyTarget(w, 80, 3.2, -2.5)
					right := dummyTarget(w, 81, 3.2, 2.5)
					center := dummyTarget(w, 82, 4, 0)
					edge := dummyTarget(w, 83, 2.4, -5.1)
					h.Position = p.Vec2{X: 3}
					cast(0, 24, 0, 1)
					advanceClericEffects(w, 11)
					if e.HP != 1000 {
						t.Fatal("early wing")
					}
					advanceClericEffects(w, 1)
					if e.HP != 972-bonus(com, 7) || right.HP != 1000 || (edge.HP < 1000) != rare {
						t.Fatal(e.HP, right.HP, edge.HP)
					}
					advanceClericEffects(w, 12)
					if e.Position.Distance(point) > 1.2 || right.Position.Distance(point) > 1.2 || right.HP != e.HP {
						t.Fatal("other wing")
					}
					before := center.HP
					advanceClericEffects(w, 12)
					if center.HP != before-62 || h.Resources.HP != 74+bonus(epic, 13) || absCleric46(e.HP-(972-bonus(com, 7)-62)) > .01 {
						t.Fatal(center.HP, h.Resources.HP, e.HP)
					}
				}
				advanceClericEffects(w, 150)
				if len(w.Areas) != 0 {
					t.Fatal("leaked area", w.Areas)
				}
			})
		}
	}
}
func TestCleric46AOilFlash(t *testing.T) {
	for _, trigger := range []string{"needle", "burn", "short ray"} {
		t.Run(trigger, func(t *testing.T) {
			w, h := newTestWorld(t, p.Cleric)
			h.Position = p.Vec2{}
			w.Dungeon.Props = nil
			h.Skills[p.SlotQ], h.Skills[p.SlotE] = p.PilgrimOil, p.SunNeedle
			point := p.Vec2{X: 5}
			foe := dummyTarget(w, 80, 5, 1.4)
			outside := dummyTarget(w, 81, 5, 2.4)
			if trigger == "short ray" {
				dummyTarget(w, 82, 1, 0)
				dummyTarget(w, 83, 2, 0)
			}
			if trigger == "burn" {
				foe.BurnRemaining = 2
				foe.NextBurn = 120
			}
			for i, slot := range []p.AbilitySlot{p.SlotQ, p.SlotE} {
				if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: uint32(i + 1), Slot: slot, HasAim: true, AimPoint: point}); err != nil {
					t.Fatal(err)
				}
			}
			advanceClericEffects(w, 20)
			want := float32(968)
			if trigger == "short ray" {
				want = 1000
			}
			if foe.HP != want || outside.HP != 1000 || foe.SlowUntil <= w.Time || len(w.Areas) != 1 || w.Areas[0].Until != 3.5 {
				t.Fatal("bad ignition, radius or lifetime", foe.HP, outside.HP, foe.SlowUntil, w.Areas)
			}
		})
	}
}

func absCleric46(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestCleric46AWallAndCastValidation(t *testing.T) {
	for _, id := range []p.SkillID{p.SunNeedle, p.CenserSweep, p.PilgrimOil, p.JudgmentBell, p.VotiveThread, p.SeraphDescent} {
		w, h := newTestWorld(t, p.Cleric)
		h.Position = p.Vec2{X: 3, Y: 5.8}
		point := p.Vec2{X: 1.8, Y: 7}
		w.Dungeon.Doors["warrior_in"].Closed = true
		e := dummyTarget(w, 80, point.X, point.Y)
		e.Kind = p.Morgrave
		w.spawnProjectile(p.Arrow, e.ID, true, point, p.Vec2{Y: -1}, 0, 10, .1, 1)
		h.Skills["R"] = id
		before := h.Resources
		err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Slot: "R", Sequence: 1, HasAim: true, AimPoint: point})
		if id != p.SunNeedle && id != p.CenserSweep {
			if err == nil || h.Resources != before || len(w.Areas) > 0 {
				t.Fatal(id, "illegal cursor target")
			}
		} else if err != nil {
			t.Fatal(id, err)
		}
		advanceClericEffects(w, 30)
		if e.HP != 1000 || e.Position != point || len(w.Projectiles) != 1 {
			t.Fatal(id, "affected targets through wall")
		}
	}
	// Walking behind a wall or out of range immediately breaks the thread.
	w, h := newTestWorld(t, p.Cleric)
	h.Skills["Q"] = p.VotiveThread
	h.Position = p.Vec2{}
	if err := w.cast(h, p.Action{Slot: "Q", HasAim: true, AimPoint: p.Vec2{X: 4}}); err != nil {
		t.Fatal(err)
	}
	h.Position = p.Vec2{Y: 15}
	advanceClericEffects(w, 1)
	if len(w.Areas) > 0 {
		t.Fatal("thread through wall")
	}
	// Stale/disconnected owners cannot deliver delayed damage/healing.
	w, h = newTestWorld(t, p.Cleric)
	h.Skills["Q"] = p.JudgmentBell
	q := h.Position.Add(p.Vec2{X: 2})
	e := dummyTarget(w, 80, q.X, q.Y)
	if err := w.cast(h, p.Action{Slot: "Q", HasAim: true, AimPoint: q}); err != nil {
		t.Fatal(err)
	}
	w.RemovePlayer(h.ID)
	advanceClericEffects(w, 20)
	if e.HP != 1000 {
		t.Fatal("orphaned cast")
	}
}
