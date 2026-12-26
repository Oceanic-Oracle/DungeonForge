package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func TestGuardianRewardSample(t *testing.T) {
	sampleRewards(t, protocol.Guardian)
}
func TestRangerRewardSample(t *testing.T) { sampleRewards(t, protocol.Ranger) }
func sampleRewards(t *testing.T, class protocol.ClassID) {
	w, p := newTestWorld(t, class)
	for n := 0; n <= 3; n++ {
		if n > 0 {
			p.Skills[[]protocol.AbilitySlot{"Q", "E", "R"}[n-1]] = config.UpgradeableSkills[class][n-1]
		}
		for _, enabled := range []bool{false, true} {
			skills, upgrades, active, basic, dash := 0, 0, 0, 0, 0
			firstSkill, firstActive := 0, 0
			bySkill := map[protocol.SkillID]int{}
			for i := range 10000 {
				id := fmt.Sprint(i)
				offer := w.rollWithActive(p, id, nil)
				if enabled {
					before := offer
					offer = w.rollOffer(p, id)
					if n == 0 && offer != before || i < 100 && offer != w.rollOffer(p, id) {
						t.Fatal("unstable")
					}
				}
				seenSkill, seenUpgrade, seenActive := false, false, false
				first := offer.Choices[0]
				if first.Skill != "" {
					firstSkill++
				} else if first.Upgrade.Ability != "" && p.equipped(first.Upgrade.Ability) {
					firstActive++
				}
				seen := map[protocol.Reward]bool{}
				for _, o := range offer.Choices {
					if seen[o] || o == (protocol.Reward{}) {
						t.Fatal("invalid offer", offer)
					}
					seen[o] = true
					if o.Skill != "" {
						seenSkill = true
						if p.equipped(o.Skill) {
							t.Fatal(o)
						}
					}
					if k := o.Upgrade.Ability; k != "" {
						seenUpgrade = true
						switch k {
						case protocol.Dash:
							dash++
						case protocol.BasicAttack:
							basic++
						default:
							if seenActive || !enabled || !p.equipped(k) {
								t.Fatal(offer)
							}
							seenActive = true
							bySkill[k]++
						}
					}
				}
				if seenSkill {
					skills++
				}
				if seenUpgrade {
					upgrades++
				}
				if seenActive {
					active++
				}
			}
			t.Logf("slots=%d enabled=%v skill=%d any=%d active=%d basic=%d dash=%d %v", n, enabled, skills, upgrades, active, basic, dash, bySkill)
			if enabled && n > 0 {
				// Only the first draw has the full pool. Subsequent cards
				// remove upgrade categories but can repeat skill rarities.
				wantSkill := [...]int{0, 85, 65, 40}[n]
				wantActive := [...]int{0, 50, 75, 100}[n]
				total := 160 + wantSkill + wantActive
				for i, got := range []int{firstSkill, firstActive} {
					weight := [...]int{wantSkill, wantActive}[i]
					want := 10000 * weight / total
					if got < want-250 || got > want+250 {
						t.Fatalf("slots=%d first card count %d, want about %d", n, got, want)
					}
				}
				if len(bySkill) != n {
					t.Fatal("missing active skill")
				}
				for _, count := range bySkill {
					if count < active/n-200 || count > active/n+200 {
						t.Fatal("skill weight")
					}
				}
			}
		}
	}
}
func TestGuardianReplacement(t *testing.T) {
	checkReplacement(t, protocol.Guardian, protocol.Shout, protocol.Aegis, protocol.Avatar, protocol.Cleave, 10, 40)
}
func TestRangerReplacement(t *testing.T) {
	checkReplacement(t, protocol.Ranger, protocol.Snare, protocol.Rain, protocol.Hunters, protocol.PowerShot, 8, 20)
}
func checkReplacement(t *testing.T, class protocol.ClassID, original, second, third, replacement protocol.SkillID, cd, mana float32) {
	w, p := newTestWorld(t, class)
	p.Skills["Q"], p.Skills["E"], p.Skills["R"] = original, second, third
	grantSkill(p, original, "Common")
	if err := w.useAbility(p, "Q"); err != nil {
		t.Fatal(err)
	}
	choose := func(id protocol.SkillID, slot protocol.AbilitySlot) {
		t.Helper()
		for i := range 500 {
			offer := w.rollOffer(p, fmt.Sprintf("replace-%s-%d", id, i))
			for j, r := range offer.Choices {
				if r.Upgrade.Ability == original && !p.equipped(original) {
					t.Fatal("unequipped")
				}
				if r.Skill != id {
					continue
				}
				p.Offer = offer
				if err := w.ChooseUpgrade(p.ID, protocol.Action{OfferToken: offer.Token, Choice: j + 1, Slot: slot}); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatal("missing skill")
	}
	choose(replacement, "Q")
	if err := w.useAbility(p, "Q"); err != nil {
		t.Fatal(err)
	}
	choose(original, "E")
	if w.useAbility(p, "E") == nil || w.Snapshot().Players[0].Cooldowns["E"] != cd {
		t.Fatal("cooldown")
	}
	p.tickSkills(11)
	before := p.Resources.Mana
	if err := w.useAbility(p, "E"); err != nil || p.Cooldowns[original] != cd || before-p.Resources.Mana != mana {
		t.Fatal("upgrade lost", err)
	}
	for _, id := range p.Skills {
		grantSkill(p, id, config.UpgradeRarities[:]...)
	}
	giveBasic(p, config.UpgradeRarities[:]...)
	grantDash(p, config.UpgradeRarities[:]...)
	for i := range 50 {
		for _, r := range w.rollOffer(p, fmt.Sprint(i)).Choices {
			if r.Upgrade.Ability != "" {
				t.Fatal("exhausted", r)
			}
		}
	}
	delete(p.Upgrades, protocol.Upgrade{Ability: original, Rarity: "Rare"})
	for i := range 500 {
		for _, r := range w.rollOffer(p, fmt.Sprint(i)).Choices {
			if r.Upgrade.Ability != "" {
				if r.Upgrade.Ability != original || r.Upgrade.Rarity != "Rare" {
					t.Fatal(r)
				}
				return
			}
		}
	}
	t.Fatal("remaining rarity missing")
}
func TestClericRewardSample(t *testing.T) { sampleRewards(t, protocol.Cleric) }
func TestClericReplacement(t *testing.T) {
	checkReplacement(t, protocol.Cleric, protocol.HolyFire, protocol.Heal, protocol.Sanctuary, protocol.Wave, 6, 25)
}
