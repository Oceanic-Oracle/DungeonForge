package simulation

import (
	"fmt"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
)

// Advance just the effect clock so AI, movement and mana regen cannot affect totals.
func advanceClericEffects(w *World, n int) {
	for range n {
		w.Tick++
		w.Time = float32(w.Tick) * config.FixedDelta
		w.updateSkills(config.FixedDelta)
	}
}

func TestClericCombinations(t *testing.T) {
	for _, id := range config.ClericSkills {
		for mask := range 16 {
			t.Run(fmt.Sprintf("%s/%04b", id, mask), func(t *testing.T) {
				w, p := newTestWorld(t, protocol.Cleric)
				if mask == 15 {
					w, p = collectUpgrades(t, protocol.Cleric, id)
				}
				for i, r := range config.UpgradeRarities {
					if mask&(1<<i) != 0 {
						grantSkill(p, id, r)
					}
				}
				bonus := func(bit int, n float32) float32 {
					if mask&bit != 0 {
						return n
					}
					return 0
				}
				legendary := mask&8 != 0
				p.Position, p.Aim = protocol.Vec2{}, protocol.Vec2{X: 1}
				p.Skills["Q"] = id
				p.Resources.HP = 20
				p.Resources.Mana = 0
				p.SlowUntil, p.RootedUntil = 3, 3
				cast := func(mana, cd float32, ordinary, heavy int) {
					t.Helper()
					p.Resources.Mana = mana
					p.Resources.Ordinary, p.Resources.Heavy = ordinary, heavy
					if mana > 0 {
						p.Resources.Mana--
					} else {
						p.Resources.Heavy, p.Resources.Ordinary = 0, 0
					}
					before := p.Resources
					if w.useAbility(p, "Q") == nil || p.Resources != before || len(p.Cooldowns) != 0 {
						t.Fatal("underpaid")
					}
					p.Resources.Mana = mana
					p.Resources.Ordinary, p.Resources.Heavy = ordinary, heavy
					if err := w.useAbility(p, "Q"); err != nil {
						t.Fatal(err)
					}
					wantMana := float32(0)
					if id == protocol.Sanctuary && legendary {
						wantMana = 15
					}
					if p.Resources.Mana != wantMana || p.Resources.Ordinary != 0 || p.Resources.Heavy != 0 || p.Cooldowns[id] != cd {
						t.Fatal(p.Resources, p.Cooldowns)
					}
					delete(p.Skills, "Q")
					clear(p.Upgrades)
				}
				switch id {
				case protocol.Heal:
					radius := 8 + bonus(2, 3)
					p.Resources.MaxHP = 200
					ally := &Player{ID: 12, Position: protocol.Vec2{Y: radius}, Resources: protocol.Resources{HP: 10, MaxHP: 100}, RootedUntil: 5}
					outside := &Player{ID: 3, Position: protocol.Vec2{Y: radius + .01}, Resources: protocol.Resources{HP: 1, MaxHP: 100}}
					w.Players[ally.ID], w.Players[outside.ID] = ally, outside
					cast(0, 3, 1, 0)
					heal := 30 + bonus(1, 10)
					if p.Resources.HP != 20+heal || ally.Resources.HP != 10+bonus(8, heal/2) || outside.Resources.HP != 1 || ally.RootedUntil != 5 || (p.SlowUntil+p.RootedUntil == 0) != (mask&4 != 0) {
						t.Fatal(p.Resources, ally.Resources, outside.Resources)
					}
				case protocol.HolyFire:
					primary := dummyTarget(w, 80, 3, 0)
					edge := dummyTarget(w, 81, 3, 3)
					outside := dummyTarget(w, 82, 3, 3.01)
					cast(25-bonus(2, 5), 6, 0, 0)
					for range 8 {
						w.updateProjectiles(config.FixedDelta)
					}
					seconds := 4 + bonus(4, 2)
					if primary.BurnUntil != seconds || (edge.BurnUntil > 0) != legendary || outside.BurnUntil != 0 {
						t.Fatal("burn range or duration")
					}
					for tick := 0; tick <= 210; tick++ {
						burn := 6 * min(seconds, float32(tick/30))
						if primary.HP != 970-bonus(1, 10)-burn || edge.HP != 1000-bonus(8, burn) || outside.HP != 1000 {
							t.Fatal(tick, primary.HP, edge.HP)
						}
						advanceClericEffects(w, 1)
					}
				case protocol.Wave:
					radius := 5 + bonus(2, 1)
					edge := dummyTarget(w, 80, radius, 0)
					edge.AttackPending = true
					outside := dummyTarget(w, 81, radius+.01, 0)
					stunned := dummyTarget(w, 82, 1, 0)
					stunned.State, stunned.StateLeft = "stunned", 4
					cast(40, 12-bonus(4, 3), 0, 0)
					if edge.HP != 960-bonus(1, 10) || edge.AttackPending || stunned.Position.X < 3.99 || edge.StateLeft != bonus(8, 1.5) || (edge.State == "stunned") != legendary || stunned.StateLeft != 4 || outside.HP != 1000 || p.SlowUntil+p.RootedUntil != 0 {
						t.Fatal(edge, stunned, outside)
					}
				case protocol.Sanctuary:
					radius := 5 + bonus(2, 1)
					ally := &Player{ID: 2, Position: protocol.Vec2{X: radius}, Resources: protocol.Resources{HP: 10, MaxHP: 100}}
					w.Players[2] = ally
					edge := dummyTarget(w, 80, radius, 0)
					outside := dummyTarget(w, 81, radius+.01, 0)
					cast(0, 25, 0, 1)
					seconds := 8 + bonus(4, 2)
					if p.ShieldUntil != bonus(8, 2) || w.Snapshot().Areas[0].Until != seconds {
						t.Fatal("shield or duration")
					}
					for tick := 0; tick <= 330; tick++ {
						pulses := min(seconds, float32(tick/30))
						healed := pulses * (5 + bonus(1, 2))
						if p.Resources.HP != 20+healed || ally.Resources.HP != 10+healed || edge.HP != 1000-pulses*5 || outside.HP != 1000 || w.sanctified(p) != (tick < int(seconds)*30) {
							t.Fatal(tick, p.Resources, ally.Resources, edge.HP, outside.HP)
						}
						advanceClericEffects(w, 1)
					}
				}
			})
		}
	}
}

func TestHealParty(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		upgrades                            []string
		hp, maxHP, second, want, wantSecond float32
	}{
		{"ally", nil, 10, 100, 100, 40, 100},
		{"two injured", nil, 10, 100, 50, 40, 50},
		{"legendary", []string{"Legendary"}, 10, 100, 50, 40, 65},
		{"both", []string{"Common", "Legendary"}, 10, 100, 50, 50, 70},
		// 1/2 HP takes priority over 60/100 despite missing only one HP.
		{"overheal", []string{"Legendary"}, 1, 2, 60, 2, 75},
		{"both overheal", []string{"Common", "Legendary"}, 1, 2, 60, 2, 80},
		{"cap second", []string{"Legendary"}, 1, 2, 99, 2, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p := newTestWorld(t, protocol.Cleric)
			p.Skills["Q"] = protocol.Heal
			grantSkill(p, protocol.Heal, tc.upgrades...)
			a := &Player{ID: 2, Class: protocol.Guardian, Position: p.Position, Resources: protocol.Resources{HP: tc.hp, MaxHP: tc.maxHP}}
			b := &Player{ID: 3, Class: protocol.Ranger, Position: p.Position, Resources: protocol.Resources{HP: tc.second, MaxHP: 100}}
			w.Players[2], w.Players[3] = a, b
			if err := w.useAbility(p, "Q"); err != nil || a.Resources.HP != tc.want || b.Resources.HP != tc.wantSecond || p.Resources.HP != p.Resources.MaxHP || p.Resources.Ordinary != 1 {
				t.Fatal(err, a.Resources, b.Resources, p.Resources)
			}
		})
	}
}

func TestClericBlockedAreas(t *testing.T) {
	for _, pair := range [][2]protocol.Vec2{{{X: 3, Y: 5.8}, {X: 1.8, Y: 7}}, {{Y: 13}, {Y: 15}}} {
		w, p := newTestWorld(t, protocol.Cleric)
		w.Dungeon.Doors["warrior_in"].Closed = true
		p.Position = pair[0]
		hidden := dummyTarget(w, 80, pair[1].X, pair[1].Y)
		ally := &Player{ID: 2, Position: pair[1], RootedUntil: 5, SlowUntil: 5, Resources: protocol.Resources{HP: 10, MaxHP: 100, MaxMana: 100}}
		w.Players[2] = ally
		for _, id := range []protocol.SkillID{protocol.Wave, protocol.Sanctuary} {
			grantSkill(p, id, "Legendary")
			w.applySkill(p, id, p.Aim, p.Position)
		}
		primary := dummyTarget(w, 81, p.Position.X, p.Position.Y)
		primary.HP = 1
		visible := dummyTarget(w, 82, p.Position.X-1, p.Position.Y)
		bolt := w.spawnProjectile(protocol.FireBolt, p.ID, false, p.Position, protocol.Vec2{X: 1}, 17, 40, .21, 3)
		bolt.BurnCount, bolt.SplashRadius = 6, 3
		w.updateProjectiles(config.FixedDelta)
		advanceClericEffects(w, 30)
		if !primary.Dead || visible.HP != 989 || hidden.HP != 1000 || hidden.BurnUntil != 0 || w.immune(ally) || ally.RootedUntil != 5 || ally.SlowUntil != 5 || ally.Resources.HP != 10 || ally.Resources.Mana != 0 || ally.ShieldUntil != 0 {
			t.Fatal(pair, visible, hidden, ally)
		}
	}
}

func TestClericSupport(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = protocol.Vec2{}
	p.Skills["Q"], p.Skills["E"] = protocol.Heal, protocol.Sanctuary
	for _, id := range p.Skills {
		grantSkill(p, id, config.UpgradeRarities[:]...)
	}
	dead := &Player{ID: 2, Dead: true, Resources: protocol.Resources{MaxHP: 100, MaxMana: 100}}
	w.Players[2] = dead
	ghost := &Player{ID: 90, Owner: p.ID, Expires: 10, Resources: protocol.Resources{HP: 1, MaxHP: 30, MaxMana: 100}}
	w.Ghosts[90] = ghost
	before := p.Resources
	if w.useAbility(p, "Q") == nil || p.Resources != before || len(p.Cooldowns) != 0 {
		t.Fatal("no injured heroes")
	}
	p.Resources.HP = 5
	if w.useAbility(p, "Q") != nil || p.Resources.HP != 45 {
		t.Fatal("single target")
	}
	ally := &Player{ID: 3, Position: protocol.Vec2{X: 6}, Resources: protocol.Resources{HP: 98, MaxHP: 100, Mana: 98, MaxMana: 100}, ShieldUntil: 5}
	w.Players[3] = ally
	if err := w.useAbility(p, "E"); err != nil {
		t.Fatal(err)
	}
	if ally.ShieldUntil != 5 || ally.Resources.Mana != 100 || !w.immune(ally) {
		t.Fatal(ally)
	}
	w.damagePlayer(ally, 100)
	checkValue(t, ally.Resources.HP, 72)
	ally.Position.X = 6.01
	ally.Resources.Mana = 0
	advanceClericEffects(w, 30)
	if ally.Resources.HP != 72 || w.immune(ally) {
		t.Fatal("outside")
	}
	ally.Position.X = 6
	advanceClericEffects(w, 120)
	if ally.Resources.HP != 100 || ally.Resources.Mana != 0 || ally.ShieldUntil != 5 || dead.Resources.HP+dead.Resources.Mana+dead.ShieldUntil != 0 || ghost.Resources.HP != 1 || ghost.Resources.Mana+ghost.ShieldUntil != 0 {
		t.Fatal(ally, dead, ghost)
	}
}

func TestClericIndependentEffects(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	p.Position = protocol.Vec2{}
	for _, id := range config.ClericSkills {
		grantSkill(p, id, config.UpgradeRarities[:]...)
	}
	giveBasic(p, "Epic")
	ally := &Player{ID: 2, Position: protocol.Vec2{Y: 9}, Resources: protocol.Resources{HP: 1, MaxHP: 100}, RootedUntil: 5}
	w.Players[2] = ally
	e := dummyTarget(w, 80, 1, 0)
	for range 4 {
		w.boltHit(p, e)
	}
	ally.Position.Y = 8
	for range 4 {
		w.boltHit(p, e)
	}
	if ally.Resources.HP != 7 || ally.RootedUntil != 5 {
		t.Fatal(ally)
	}
	grantDash(p, "Rare")
	w.applyDash(p, []protocol.Vec2{{}, {X: 3}})
	other := dummyTarget(w, 81, 1, 2)
	advanceClericEffects(w, 120)
	if e.HP != 982 || other.HP != 1000 || e.BurnUntil != 0 {
		t.Fatal(e, other)
	}
	bolt := &Projectile{BurnCount: 6, OwnerID: p.ID}
	w.ignite(bolt, e)
	advanceClericEffects(w, 45)
	w.ignite(bolt, e)
	w.RemovePlayer(p.ID)
	if err := w.AddPlayer(4, p.Name, p.Class); err != nil || e.Burner != 4 {
		t.Fatal("burn owner", err, e.Burner)
	}
	advanceClericEffects(w, 210)
	if e.HP != 940 {
		t.Fatal("refresh", e.HP)
	}
}
