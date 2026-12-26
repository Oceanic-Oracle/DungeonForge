package simulation

import (
	"fmt"
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Check the normal fountain at two loadout sizes. Equipping two out of four
// common skills must not affect its rarity roll, and both remaining skills
// must still be discoverable. No drops are synthesized by this test.
func Test46AFountainRarityBeforeSkill(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		t.Run(string(class), func(t *testing.T) {
			w, h := newTestWorld(t, class)
			byRarity := map[string][]p.SkillID{}
			catalog := config.Classes[class].Abilities
			for _, k := range config.UpgradeableSkills[class] {
				byRarity[catalog[k].Rarity] = append(byRarity[catalog[k].Rarity], k)
			}
			if len(byRarity["Common"]) != 4 || len(byRarity["Rare"]) != 2 {
				t.Fatal("incomplete skill library", byRarity)
			}
			// Only the two stat categories and new skill acquisition are eligible.
			giveBasic(h, config.UpgradeRarities[:]...)
			grantDash(h, config.UpgradeRarities[:]...)
			const rolls = 4096
			totals := map[string]int{}
			perSkill := map[p.SkillID]int{}
			sameRarity := false
			for i := range rolls {
				id := fmt.Sprintf("46A/%d", i)
				base := w.rollWithActive(h, id, nil)
				if i < 32 && base != w.rollWithActive(h, id, nil) {
					t.Fatal("reroll", id)
				}
				categorize := func(r p.Reward) string {
					if r.Skill != "" {
						return catalog[r.Skill].Rarity
					}
					return r.Stat
				}
				cat := categorize(base.Choices[0])
				totals[cat]++
				if k := base.Choices[0].Skill; k != "" {
					perSkill[k]++
				}
				// Compare two equally full panels. Changing the number of slots
				// now intentionally changes acquisition versus stat weights.
				h.Skills["Q"], h.Skills["E"] = byRarity["Rare"][0], byRarity["Epic"][0]
				fullCommon := categorize(w.rollWithActive(h, id, nil).Choices[0])
				h.Skills["Q"], h.Skills["E"] = byRarity["Common"][0], byRarity["Common"][1]
				reduced := w.rollWithActive(h, id, nil)
				if got := categorize(reduced.Choices[0]); got != fullCommon {
					t.Fatalf("first rarity weight changed with %d fewer common members: %s vs %s", 2, fullCommon, got)
				}
				seen := map[p.Reward]bool{}
				count := map[string]int{}
				for _, r := range reduced.Choices {
					if seen[r] || r == (p.Reward{}) || r.Skill != "" && h.equipped(r.Skill) {
						t.Fatal("duplicated, invalid or equipped reward", r)
					}
					seen[r] = true
					if r.Skill != "" {
						count[categorize(r)]++
						if count[categorize(r)] > 1 {
							sameRarity = true
						}
					}
				}
				// Both rare skills are now equipped. No rare acquisition can be offered.
				h.Skills["Q"], h.Skills["E"] = byRarity["Rare"][0], byRarity["Rare"][1]
				for _, r := range w.rollWithActive(h, id, nil).Choices {
					if r.Skill != "" && catalog[r.Skill].Rarity == "Rare" {
						t.Fatal("depleted rarity still in pool")
					}
				}
				delete(h.Skills, "Q")
				delete(h.Skills, "E")
			}
			if !sameRarity {
				t.Fatal("wrongly restricted to at most one new skill per rarity")
			}
			var allWeight int
			for _, weight := range config.RewardWeights {
				allWeight += weight
			}
			near := func(key string, n int, pct float64) {
				t.Helper()
				want := rolls * pct
				tolerance := 6*math.Sqrt(want*(1-pct)) + 1
				if math.Abs(float64(n)-want) > tolerance {
					t.Fatalf("%s: got %d expected %.2f (+/- %.1f)", key, n, want, tolerance)
				}
			}
			for key, weight := range config.RewardWeights {
				pct := float64(weight) / float64(allWeight)
				near(key, totals[key], pct)
				for _, id := range byRarity[key] {
					near(string(id), perSkill[id], pct/float64(len(byRarity[key])))
					if perSkill[id] == 0 {
						t.Fatal("unreachable skill", id)
					}
				}
			}
			t.Logf("first cards over %d seeds: %v", rolls, totals)
		})
	}
}

// Earn each of the 72 new upgrades with a genuine, deterministic fountain
// roll. The helper also tries an invalid slot, replays a claim and reconnects
// between purchases; none can mint a second upgrade or change the loadout.
func Test46AAllExpandedUpgradesEarned(t *testing.T) {
	old := map[p.SkillID]bool{p.Cleave: true, p.Aegis: true, p.Shout: true, p.Avatar: true, p.PowerShot: true, p.Snare: true, p.Rain: true, p.Hunters: true, p.Heal: true, p.HolyFire: true, p.Wave: true, p.Sanctuary: true}
	count := 0
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, id := range config.UpgradeableSkills[class] {
			if old[id] {
				continue
			}
			count++
			t.Run(string(id), func(t *testing.T) {
				_, hero := collectUpgrades(t, class, id)
				for _, rar := range config.UpgradeRarities {
					if !hero.Upgrades[p.Upgrade{Ability: id, Rarity: rar}] {
						t.Fatal("missing", id, rar)
					}
				}
			})
		}
	}
	if count != 18 {
		t.Fatal("expected 18 additions", count)
	}
}

// Cross-cutting legality checks use the same ActionAbility and swap paths
// as real clients. Class-specific tests cover the contact mechanics.
func Test46AExpandedSkillCostsAndCooldowns(t *testing.T) {
	for _, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, id := range config.UpgradeableSkills[cl][4:] {
			t.Run(string(id), func(t *testing.T) {
				w, h := newTestWorld(t, cl)
				h.Position = p.Vec2{}
				h.RoomID = w.Dungeon.FindRoom(h.Position)
				h.Skills[p.SlotR] = id
				e := &Enemy{ID: 40, Radius: .5, HP: 900, MaxHP: 900, Position: p.Vec2{Y: 1.75}, RoomID: h.RoomID}
				w.Enemies[e.ID] = e
				var seq uint32
				send := func(a p.Action) error { seq++; a.Sequence = seq; return w.ApplyAction(h.ID, a) }
				cast := p.Action{Kind: p.ActionAbility, Slot: p.SlotR, HasAim: true, AimPoint: e.Position}
				a := config.Classes[cl].Abilities[id]
				full := h.Resources
				h.Resources.Mana, h.Resources.Ordinary, h.Resources.Heavy = 0, 0, 0
				empty := h.Resources
				if send(cast) == nil || h.Resources != empty || len(h.Cooldowns) != 0 || len(w.Areas) > 0 || e.HP != 900 {
					t.Fatal("cast without resources")
				}
				h.Resources = full
				for _, x := range []float32{float32(math.NaN()), float32(math.Inf(1)), 2000} {
					bad := cast
					bad.AimPoint.X = x
					if send(bad) == nil || h.Resources != full || len(h.Cooldowns) != 0 || len(w.Areas) > 0 || e.HP != 900 {
						t.Fatal("malformed aim")
					}
				}
				if err := send(cast); err != nil {
					t.Fatal("legal cast:", err)
				}
				paid := h.Resources
				if full.Mana-paid.Mana != a.Mana || full.Ordinary-paid.Ordinary != a.Ordinary || full.Heavy-paid.Heavy != a.Heavy || h.Cooldowns[id] != a.Cooldown || len(w.Areas) != 1 {
					t.Fatalf("resource/cooldown/contact: %+v -> %+v; cd %v; effects %d", full, paid, h.Cooldowns, len(w.Areas))
				}
				if err := send(p.Action{Kind: p.ActionSwapSkills, Slot: p.SlotR, TargetSlot: p.SlotE}); err != nil {
					t.Fatal(err)
				}
				cast.Slot = p.SlotE
				if send(cast) == nil || h.Resources != paid || len(w.Areas) != 1 {
					t.Fatal("swapping reset a skill's cooldown")
				}
				for _, rar := range config.UpgradeRarities {
					if config.SkillStats(id, a, p.Upgrades{p.Upgrade{Ability: id, Rarity: rar}: true}) == a {
						t.Fatal("inert upgrade", rar)
					}
				}
			})
		}
	}
}

// Cast each maxed skill into the real Morgrave encounter and the Lich's
// live crystal phase. A crowd-control skill must not replace boss AI; the
// authoritative ward must protect even against delayed/secondary contacts.
func Test46AExpandedSkillsRespectBosses(t *testing.T) {
	for _, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, id := range config.UpgradeableSkills[cl][4:] {
			for _, kind := range []p.EnemyKind{p.Morgrave, p.Lich} {
				t.Run(string(kind)+"/"+string(id), func(t *testing.T) {
					var w *World
					var boss *Enemy
					if kind == p.Lich {
						w = lichArena(t, cl)
						boss = w.lich.boss
						w.damageEnemy(boss, boss.HP-boss.MaxHP*config.LichSecond, 1)
						lichUntilEnd(w)
						if !w.lichShield() {
							t.Fatal("crystal phase not active")
						}
						// Ward clerics may heal: start at max to make any loss unambiguous.
						boss.HP = boss.MaxHP
					} else {
						w = kingArena(t, cl)
						boss = w.king.boss
					}
					h := w.Players[1]
					h.Position = boss.Position.Add(p.Vec2{Y: 1.75})
					h.RoomID = boss.RoomID
					h.Skills[p.SlotQ] = id
					for _, rar := range config.UpgradeRarities {
						h.Upgrades[p.Upgrade{Ability: id, Rarity: rar}] = true
					}
					h.InvulnerableUntil = w.Time + 20 // Keep the witness alive during the full effect lifetime.
					origin := boss.Position
					if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: 1, Slot: p.SlotQ, HasAim: true, AimPoint: origin}); err != nil {
						t.Fatal(err)
					}
					if boss.Position != origin {
						t.Fatal("instant displacement", origin, boss.Position)
					}
					for n := 0; n < 10*p.TickRate; n++ {
						if boss.State == "stunned" || boss.RootUntil > w.Time || boss.SlowUntil > w.Time {
							t.Fatal("boss was controlled", w.Tick, boss.State, boss.RootUntil, boss.SlowUntil)
						}
						if kind == p.Lich && w.lichShield() && boss.HP < boss.MaxHP {
							t.Fatal("bypassed Lich crystal immunity", boss.HP, boss.MaxHP)
						}
						w.Step(config.FixedDelta)
					}
					for _, z := range w.Areas {
						if z.Skill == id {
							t.Fatal("one cast persisted after its bound", id, z.Until, w.Time)
						}
					}
				})
			}
		}
	}
}
