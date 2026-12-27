package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func TestRangerCombinations(t *testing.T) {
	for _, id := range config.RangerSkills {
		for mask := range 16 {
			t.Run(fmt.Sprintf("%s/%04b", id, mask), func(t *testing.T) {
				w, p := newTestWorld(t, protocol.Ranger)
				if mask == 15 {
					w, p = collectUpgrades(t, protocol.Ranger, id)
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
				p.Position, p.Aim = protocol.Vec2{}, protocol.Vec2{X: 1}
				p.Skills["Q"] = id
				giveBasic(p, config.UpgradeRarities[:]...)
				p.EmpoweredArrow = true
				mana := config.Classes[p.Class].Abilities[id].Mana
				if id == protocol.Snare || id == protocol.Rain {
					mana -= bonus(1, 5)
				}
				p.Resources.Mana = mana - 1
				if w.useAbility(p, "Q") == nil {
					t.Fatal("underpaid")
				}
				p.Resources.Mana = mana
				if err := w.useAbility(p, "Q"); err != nil {
					t.Fatal(err)
				}
				if p.Resources.Mana != 0 || !p.EmpoweredArrow {
					t.Fatal("cast resources")
				}
				switch id {
				case protocol.PowerShot:
					primary := dummyTarget(w, 80, 3, 0)
					edge := dummyTarget(w, 81, 3, 2.5)
					far := dummyTarget(w, 82, 3, 2.51)
					if len(w.Projectiles) != 1 {
						t.Fatal("arrow count")
					}
					for _, arrow := range w.Projectiles {
						checkValue(t, arrow.Velocity.Length(), 22+bonus(2, 5.5))
					}
					for range 8 {
						w.updateProjectiles(config.FixedDelta)
					}
					checkValue(t, primary.HP, 950-bonus(1, 10))
					checkValue(t, primary.SlowUntil, bonus(4, 2))
					checkValue(t, edge.HP, 1000-bonus(8, 25))
					hits := w.Snapshot().Areas
					if len(hits) != 1 || hits[0].Skill != protocol.PowerShot || hits[0].Owner != p.ID ||
						hits[0].Center != (protocol.Vec2{X: 3}) || hits[0].Direction.Distance(p.Aim) > .0001 || hits[0].Radius != bonus(8, 2.5) {
						t.Fatal("wrong power shot contact", hits)
					}
					if far.HP != 1000 || edge.SlowUntil != 0 || p.LastTarget != primary.ID || primary.Position.X <= 3 || !p.EmpoweredArrow {
						t.Fatal("impact")
					}
				case protocol.Snare:
					radius := 2.5 + bonus(2, 1)
					checkValue(t, w.Snapshot().Traps[0].Radius, radius)
					primary := dummyTarget(w, 80, 0, 0)
					edge := dummyTarget(w, 81, 0, radius)
					far := dummyTarget(w, 82, 0, radius+.01)
					longer := dummyTarget(w, 83, 1, 0)
					longer.SlowUntil, longer.RootUntil = 8, 9
					clear(p.Upgrades)
					w.updateTraps(config.FixedDelta)
					checkValue(t, primary.RootUntil, 1.5+bonus(4, 1))
					checkValue(t, edge.RootUntil, bonus(8, primary.RootUntil))
					if edge.SlowUntil != 3 || primary.SlowUntil != 0 || far.SlowUntil+far.RootUntil != 0 || longer.RootUntil != 9 || longer.SlowUntil != 8 {
						t.Fatal("control")
					}
				case protocol.Rain:
					radius := 3.5 + bonus(2, 1)
					edge := dummyTarget(w, 80, radius, 0)
					far := dummyTarget(w, 81, radius+.01, 0)
					last := int(120 + bonus(4, 30))
					if w.Snapshot().Areas[0].StrongFinal != (mask&8 != 0) {
						t.Fatal("final cue")
					}
					for tick := 1; tick <= last+15; tick++ {
						w.Tick = uint64(tick)
						w.Time = float32(tick) * config.FixedDelta
						w.updateSkills(config.FixedDelta)
						want := float32(min(tick, last) / 15 * 10)
						if tick >= last {
							want += bonus(8, 20)
						}
						checkValue(t, 1000-edge.HP, want)
					}
					if far.HP != 1000 || len(w.Areas) > 0 {
						t.Fatal("rain boundary")
					}
				case protocol.Hunters:
					n := int(2 + bonus(8, 1))
					if len(w.Ghosts) != n {
						t.Fatal("archers")
					}
					positions := []protocol.Vec2{p.Position}
					for _, g := range w.Ghosts {
						for _, pos := range positions {
							if pos.Distance(g.Position) < 2*config.PlayerRadius {
								t.Fatal("overlap")
							}
						}
						positions = append(positions, g.Position)
						checkValue(t, g.Resources.HP, 30+bonus(1, 15))
						checkValue(t, g.Resources.MaxHP, g.Resources.HP)
						checkValue(t, g.Expires, 10+bonus(2, 3))
					}
					w.spawnDecoy(p, p.Aim)
					w.spawnDecoy(p, p.Aim)
					dummyTarget(w, 80, 5, 0)
					w.updateGhosts(config.FixedDelta)
					if len(w.Ghosts) != n+1 || len(w.Projectiles) != n {
						t.Fatal("decoy")
					}
					for _, g := range w.Ghosts {
						if g.Decoy && (g.Resources.HP != 30 || g.Expires != 3) {
							t.Fatal("decoy stats")
						}
					}
					for _, arrow := range w.Projectiles {
						if w.Ghosts[arrow.OwnerID].Decoy || arrow.Pierce {
							t.Fatal("copy upgrades")
						}
						checkValue(t, arrow.Damage, 7.5+bonus(4, 3))
					}
					w.Time = 3
					w.updateGhosts(config.FixedDelta)
					if len(w.Ghosts) != n {
						t.Fatal("decoy lifetime")
					}
				}
			})
		}
	}
}

func TestRangerBlockedAreas(t *testing.T) {
	for _, pair := range [][2]protocol.Vec2{{{X: 3, Y: 5.8}, {X: 1.8, Y: 7}}, {{Y: 13}, {Y: 15}}} {
		w, p := newTestWorld(t, protocol.Ranger)
		w.Dungeon.Doors["warrior_in"].Closed = true
		p.Position = pair[0]
		hidden := dummyTarget(w, 80, pair[1].X, pair[1].Y)
		primary := dummyTarget(w, 81, p.Position.X, p.Position.Y)
		for _, id := range []protocol.SkillID{protocol.Rain, protocol.Snare} {
			grantSkill(p, id, "Legendary")
			w.applySkill(p, id, p.Aim, p.Position)
		}
		w.Tick = 15
		w.updateSkills(config.FixedDelta)
		w.updateTraps(config.FixedDelta)
		if primary.HP != 990 || primary.RootUntil == 0 {
			t.Fatal("missed primary")
		}
		primary.HP = 1
		arrow := w.spawnProjectile(protocol.PowerArrow, p.ID, false, p.Position, protocol.Vec2{X: 1}, 22, 50, .28, 3)
		arrow.SplashRadius, arrow.SplashDamage = 2.5, 25
		visible := dummyTarget(w, 82, p.Position.X-1, p.Position.Y)
		w.updateProjectiles(config.FixedDelta)
		if !primary.Dead || visible.HP != 975 || hidden.HP != 1000 || hidden.SlowUntil+hidden.RootUntil != 0 {
			t.Fatal(pair, visible, hidden)
		}
	}
}

func TestRangerSummonNearWall(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{X: 3, Y: 5.35}
	p.Aim = protocol.Vec2{X: 1}
	grantSkill(p, protocol.Hunters, "Legendary")
	w.summon(p, p.Aim)
	if len(w.Ghosts) != 3 {
		t.Fatal("missing archers")
	}
	positions := []protocol.Vec2{p.Position}
	for _, g := range w.Ghosts {
		if !w.Dungeon.CanOccupy(g.Position, config.PlayerRadius) || !w.Dungeon.LineClear(p.Position, g.Position) {
			t.Fatal(g.Position)
		}
		for _, pos := range positions {
			if pos.Distance(g.Position) < 2*config.PlayerRadius {
				t.Fatal("overlap")
			}
		}
		positions = append(positions, g.Position)
	}
}

func TestRangerTrapSources(t *testing.T) {
	w, p := collectUpgrades(t, protocol.Ranger, protocol.Snare)
	grantDash(p, "Rare")
	w.applySkill(p, protocol.Snare, p.Aim, p.Position)
	old := w.Snapshot().Traps[0].ID
	mana := p.Resources.Mana
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	checkValue(t, mana-p.Resources.Mana, config.DashManaCost)
	w.applySkill(p, protocol.Snare, p.Aim, p.Position)
	if len(w.Traps) != 2 || w.Traps[old] != nil {
		t.Fatal("limit")
	}
	first := dummyTarget(w, 80, 0, 0)
	other := dummyTarget(w, 81, 0, 2)
	w.updateTraps(config.FixedDelta)
	if first.RootUntil != 1.5 || other.RootUntil != 0 || other.SlowUntil != 3 {
		t.Fatal("dash inherited upgrades")
	}
	for _, trap := range w.Traps {
		if !trap.Triggered && (!trap.RootAll || trap.Radius != 3.5) {
			t.Fatal("active trap")
		}
	}
}
