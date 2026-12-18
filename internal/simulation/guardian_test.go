package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func grantSkill(p *Player, id protocol.SkillID, rs ...string) {
	for _, r := range rs {
		p.Upgrades[protocol.Upgrade{Ability: id, Rarity: r}] = true
	}
}

func TestGuardianEffects(t *testing.T) {
	for _, id := range config.GuardianSkills {
		for _, r := range []string{"base", "Common", "Rare", "Epic", "Legendary", "all"} {
			t.Run(string(id)+"/"+r, func(t *testing.T) {
				w, p := newTestWorld(t, protocol.Guardian)
				if r == "all" {
					w, p = collectUpgrades(t, protocol.Guardian, id)
				} else if r != "base" {
					grantSkill(p, id, r)
				}
				p.Skills["Q"] = id
				p.Position = protocol.Vec2{}
				p.Aim = protocol.Vec2{X: 1}
				has := func(k string) bool { return r == "all" || k == r }
				bonus := func(k string, n float32) float32 {
					if has(k) {
						return n
					}
					return 0
				}
				mana, cd := float32(20), float32(5)
				radius := float32(3.5) + bonus("Rare", 1)
				switch id {
				case protocol.Aegis:
					mana, cd, radius = 30-bonus("Common", 5), 8, 4+bonus("Rare", 2)
				case protocol.Shout:
					mana, cd, radius = 40, 12-bonus("Common", 2), 5+bonus("Rare", 1)
				case protocol.Avatar:
					mana, cd = 70-bonus("Common", 10), 35
				}
				ally := &Player{ID: 2, Position: protocol.Vec2{X: radius}, SlowUntil: 8, RootedUntil: 8}
				outside := &Player{ID: 3, Position: protocol.Vec2{X: radius + .01}}
				w.Players[2], w.Players[3] = ally, outside
				p.SlowUntil, p.RootedUntil = 8, 8
				edge := dummyTarget(w, 10, 0, radius)
				far := dummyTarget(w, 11, radius+.01, 0)
				back := dummyTarget(w, 12, -1, 0)
				front := dummyTarget(w, 13, 1, 0)
				longer := dummyTarget(w, 14, 2, 0)
				longer.State, longer.StateLeft = "stunned", 7
				p.Resources.Mana = mana - 1
				if w.useAbility(p, "Q") == nil || p.Cooldowns[id] != 0 || p.Resources.Mana != mana-1 {
					t.Fatal("cost")
				}
				p.Resources.Mana = mana
				if err := w.useAbility(p, "Q"); err != nil {
					t.Fatal(err)
				}
				checkValue(t, p.Cooldowns[id], cd)
				if id != protocol.Cleave {
					checkValue(t, p.Resources.Mana, 0)
				}
				if id != protocol.Avatar {
					checkValue(t, w.Areas[0].Radius, radius)
				}
				if far.HP != 1000 || far.State == "stunned" || outside.ShieldUntil+outside.HasteUntil != 0 || longer.StateLeft != 7 {
					t.Fatal("boundary or stun")
				}
				switch id {
				case protocol.Cleave:
					dmg := 45 + bonus("Common", 9)
					checkValue(t, edge.HP, 1000-dmg)
					checkValue(t, front.HP, 1000-dmg)
					checkValue(t, back.HP, 1000-bonus("Legendary", dmg))
					checkValue(t, p.Resources.Mana, bonus("Epic", 10))
					if (w.Areas[0].Direction == (protocol.Vec2{})) != has("Legendary") {
						t.Fatal("sector")
					}
				case protocol.Aegis:
					checkValue(t, ally.ShieldUntil, 4+bonus("Epic", 1))
					checkValue(t, p.ShieldUntil, ally.ShieldUntil)
					if p.SlowUntil != 0 || p.RootedUntil != 8-bonus("Legendary", 8) || ally.RootedUntil != p.RootedUntil || ally.SlowUntil != p.RootedUntil {
						t.Fatal("cleanse")
					}
				case protocol.Shout:
					checkValue(t, edge.StateLeft, 1.5+bonus("Epic", .5))
					checkValue(t, p.HasteUntil, 4)
					checkValue(t, ally.HasteUntil, bonus("Legendary", 4))
				case protocol.Avatar:
					checkValue(t, p.TemporaryHP, 40+bonus("Rare", 20))
					front.HP = 1
					basicStrike(t, w, p)
					checkValue(t, p.AvatarUntil, 10+bonus("Epic", 2)+bonus("Legendary", 1))
				}
			})
		}
	}
}
func TestGuardianAvatarSources(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	grantSkill(p, protocol.Avatar, "Legendary")
	giveBasic(p, "Legendary", "Common", "Rare")
	w.applySkill(p, protocol.Avatar, p.Aim, p.Position)
	p.TemporaryHP = 7
	p.BasicProgress.Legendary = 2
	wave := dummyTarget(w, 20, 5, 0)
	wave.HP = 1
	near := dummyTarget(w, 21, 1, 0)
	basicStrike(t, w, p)
	checkValue(t, near.HP, 1000-22*1.5*1.15-15)
	if !wave.Dead || p.AvatarUntil != 10 {
		t.Fatal("wave")
	}
	near.HP = 1
	w.applySkill(p, protocol.Cleave, p.Aim, p.Position)
	w.damageEnemy(dummyTarget(w, 22, 1, 0), 1000, 2)
	if !near.Dead || p.AvatarUntil != 10 {
		t.Fatal("indirect")
	}
	for i := range 7 {
		dummyTarget(w, protocol.EntityID(30+i), 2, 0).HP = 1
	}
	basicStrike(t, w, p)
	if p.AvatarUntil != 15 || p.TemporaryHP != 7 {
		t.Fatal("limit")
	}
	w.Time = 15
	dummyTarget(w, 41, 1, 0).HP = 1
	basicStrike(t, w, p)
	checkValue(t, p.AvatarUntil, 15)
	w.applySkill(p, protocol.Avatar, p.Aim, p.Position)
	dummyTarget(w, 42, 1, 0).HP = 1
	basicStrike(t, w, p)
	checkValue(t, p.AvatarUntil, 26)
}
func TestGuardianObstaclesAndDash(t *testing.T) {
	w, p := newTestWorld(t, protocol.Guardian)
	for _, id := range config.GuardianSkills {
		grantSkill(p, id, config.UpgradeRarities[:]...)
	}
	ally := &Player{ID: 2, RootedUntil: 8}
	w.Players[2] = ally
	w.Dungeon.Doors["warrior_in"].Closed = true
	for _, pair := range [][2]protocol.Vec2{{{X: 3, Y: 5.8}, {X: 1.8, Y: 7}}, {{Y: 13}, {Y: 15}}} {
		p.Position, ally.Position = pair[0], pair[1]
		e := dummyTarget(w, 40, ally.Position.X, ally.Position.Y)
		p.Resources.Mana = 0
		dummyTarget(w, 41, p.Position.X, p.Position.Y)
		for _, id := range config.GuardianSkills[:3] {
			w.applySkill(p, id, p.Aim, p.Position)
		}
		if e.HP != 1000 || e.State == "stunned" || ally.HasteUntil+ally.ShieldUntil != 0 || ally.RootedUntil == 0 || p.Resources.Mana != 0 {
			t.Fatal("blocked", pair)
		}
	}
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	p.Resources.Mana = 99
	a := dummyTarget(w, 50, 1, 0)
	dummyTarget(w, 51, 2, 0)
	p.ShieldUntil, p.HasteUntil = 9, 9
	for _, id := range config.GuardianSkills[:3] {
		w.applySkill(p, id, p.Aim, p.Position)
	}
	checkValue(t, p.Resources.Mana, 100)
	grantDash(p, "Rare", "Epic")
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if p.ShieldUntil != 9 || p.HasteUntil != 9 || a.StateLeft != 2 {
		t.Fatal("shortened")
	}
}
