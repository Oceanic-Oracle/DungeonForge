package simulation

import (
	"os"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func auditCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func auditMax(h *Player, ids ...p.SkillID) {
	for _, id := range ids {
		for _, r := range config.UpgradeRarities {
			h.Upgrades[p.Upgrade{Ability: id, Rarity: r}] = true
		}
	}
}

func auditDummy(w *World, pos p.Vec2) *Enemy {
	e := &Enemy{ID: w.newID(), Position: pos, RoomID: "start", Kind: p.SkeletonWarrior, HP: 10000, MaxHP: 10000, Radius: config.Monsters[p.SkeletonWarrior].Radius}
	w.Enemies[e.ID] = e
	return e
}

func TestBalanceDamage(t *testing.T) {
	if os.Getenv("DF_BALANCE") != "1" {
		t.Skip("DF_BALANCE=1")
	}
	priority := map[p.ClassID][]p.SkillID{
		p.Guardian: {p.Avatar, p.Cleave, p.Shout},
		p.Ranger:   {p.Hunters, p.Rain, p.PowerShot},
		p.Cleric:   {p.Sanctuary, p.HolyFire, p.Wave},
	}
	for _, c := range auditClasses {
		for build := 0; build < 3; build++ {
			for _, size := range []int{1, 3} {
				w, h := auditWorld(t, 1, c)
				if build == 1 {
					auditRun(t, w, h, 0, 6, &[2]auditStats{})
					if size == 1 {
						t.Log(c, h.RewardHistory)
					}
				}
				if build == 2 {
					for j, id := range priority[c] {
						h.Skills[auditKeys[j]] = id
					}
					auditMax(h, p.BasicAttack, p.Dash)
					auditMax(h, priority[c]...)
				}
				h.Position = p.Vec2{Y: -2}
				anchors := map[*Enemy]p.Vec2{}
				for _, x := range []float32{0, -1.2, 1.2}[:size] {
					pos := p.Vec2{X: x}
					anchors[auditDummy(w, pos)] = pos
				}
				casts := map[p.SkillID]int{}
				var mana float32
				for tick := 0; tick < 600; tick++ {
					for _, skill := range priority[c] {
						if skill == p.Shout || !h.equipped(skill) || h.Cooldowns[skill] > 0 {
							continue
						}
						for key, id := range h.Skills {
							if id != skill {
								continue
							}
							a := config.SkillStats(id, config.Classes[c].Abilities[id], h.Upgrades)
							if h.Resources.Mana < a.Mana || h.Resources.Heavy < a.Heavy {
								continue
							}
							auditCheck(t, w.cast(h, p.Action{Slot: key, HasAim: true}))
							casts[id]++
							mana += a.Mana
							for e, pos := range anchors {
								e.Position = pos
							}
						}
					}
					if h.AttackCooldown <= 0 {
						auditCheck(t, w.attack(h))
						casts[p.BasicAttack]++
					}
					w.Step(config.FixedDelta)
					for e, pos := range anchors {
						e.Position = pos
					}
				}
				var damage float32
				for e := range anchors {
					damage += e.MaxHP - e.HP
				}
				t.Logf("%s %d x%d %.2f %v paid %.0f end %.2f cells %d/%d", c, build, size, damage, casts, mana, h.Resources.Mana, h.Resources.Ordinary, h.Resources.Heavy)
			}
		}
	}
}

func TestBalanceSupport(t *testing.T) {
	if os.Getenv("DF_BALANCE") != "1" {
		t.Skip("DF_BALANCE=1")
	}
	for mask := 0; mask < 4; mask++ {
		w, h := auditWorld(t, 1, p.Guardian)
		auditCheck(t, w.AddPlayer(2, "Ally", p.Cleric))
		ally := w.Players[2]
		h.Skills[p.SlotQ] = p.Aegis
		ally.Skills[p.SlotQ] = p.Sanctuary
		if mask&1 != 0 {
			auditCheck(t, w.useAbility(h, p.SlotQ))
		}
		if mask&2 != 0 {
			auditCheck(t, w.useAbility(ally, p.SlotQ))
		}
		w.damagePlayer(h, 100)
		t.Log("defense", mask, 180-h.Resources.HP)
	}
	for _, full := range []bool{false, true} {
		for _, hp := range []float32{1, 115} {
			w, h := auditWorld(t, 1, p.Cleric)
			h.Resources.HP = hp
			h.Skills[p.SlotQ] = p.Heal
			if full {
				auditMax(h, p.Heal)
			}
			auditCheck(t, w.useAbility(h, p.SlotQ))
			t.Log("heal", full, hp, h.Resources.HP-hp, h.Resources.Ordinary)
		}
		for _, c := range auditClasses {
			w, h := auditWorld(t, 1, c)
			if full {
				auditMax(h, p.Dash)
			}
			var spent float32
			n := 0
			for tick := 0; tick < 600; tick++ {
				if h.DashCooldown <= 0 {
					h.Aim = p.Vec2{Y: 1}
					if n%2 == 1 {
						h.Aim.Y = -1
					}
					before := h.Resources.Mana
					if w.dash(h) == nil {
						spent += before - h.Resources.Mana
						n++
					}
				}
				w.Step(config.FixedDelta)
			}
			t.Log("dash", full, c, n, spent, h.Resources.Mana)
		}
	}
	w, h := auditWorld(t, 1, p.Ranger)
	h.Position = p.Vec2{Y: -5}
	auditDummy(w, p.Vec2{Y: 4})
	h.Skills[p.SlotQ] = p.Hunters
	auditMax(h, p.Dash)
	auditCheck(t, w.useAbility(h, p.SlotQ))
	auditCheck(t, w.dash(h))
	auditCheck(t, w.attack(h))
	arrows := map[p.EntityID]float32{}
	for i := 0; i < 15; i++ {
		w.Step(config.FixedDelta)
		for _, s := range w.Projectiles {
			arrows[s.OwnerID] = s.Damage
		}
	}
	if len(w.Ghosts) != 3 || len(arrows) != 3 || arrows[h.ID] != 30 || h.EmpoweredArrow {
		t.Fatal(arrows, w.Ghosts)
	}
	for id, g := range w.Ghosts {
		if g.Decoy && arrows[id] != 0 || !g.Decoy && arrows[id] != 7.5 {
			t.Fatal(id, arrows)
		}
	}
	t.Log("arrows", arrows)
}

func TestBalanceHall(t *testing.T) {
	if os.Getenv("DF_BALANCE") != "1" {
		t.Skip("DF_BALANCE=1")
	}
	for _, dash := range []bool{false, true} {
		w, h := auditWorld(t, 1, p.Guardian)
		room := w.Dungeon.Room("hall")
		h.Position = p.Vec2{Y: room.Bounds.Min.Y + 1.1}
		w.Step(config.FixedDelta)
		var target *Enemy
		for _, e := range w.Enemies {
			if e.Kind == p.SkeletonArcher {
				target = e
			}
		}
		if target == nil || len(w.Enemies) != 3 {
			t.Fatal("hall encounter missing")
		}
		n := 0
		for i := 1; i <= 900 && !h.Dead && target.HP == target.MaxHP; i++ {
			delta := target.Position.Sub(h.Position)
			dir := delta.Normalize()
			move := dir
			if delta.Length() < 1.5 {
				move = p.Vec2{}
			}
			auditCheck(t, w.ApplyInput(h.ID, p.Input{Sequence: uint32(i), Move: move, Aim: dir}))
			if dash && delta.Length() > 4 && w.dash(h) == nil {
				n++
			}
			if h.Position.Distance(target.Position) <= 2.8 && h.StunnedUntil <= w.Time && h.AttackCooldown <= 0 {
				auditCheck(t, w.attack(h))
			}
			w.Step(config.FixedDelta)
		}
		t.Log("hall", dash, w.Tick-1, target.HP, h.Resources.HP, n, h.Resources.Mana)
	}
}
