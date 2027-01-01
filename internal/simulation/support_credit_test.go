package simulation

import (
	"testing"

	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func supportResult(t *testing.T, w *World, hero p.EntityID) p.HeroStats {
	t.Helper()
	w.Defeat = true // Read the same end-of-run statistics contract as the UI.
	s := w.Snapshot().Stats
	if s == nil {
		t.Fatal("missing run report")
	}
	for _, v := range s.Heroes {
		if v.ID == hero {
			return v
		}
	}
	t.Fatalf("hero %d missing from run report", hero)
	return p.HeroStats{}
}

func TestEpicBoltHealingCreditsItsCleric(t *testing.T) {
	w, h := newTestWorld(t, p.Cleric)
	h.Position, h.Aim = p.Vec2{}, p.Vec2{X: 1}
	h.RoomID = w.Dungeon.FindRoom(h.Position)
	if err := w.AddPlayer(2, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	a := w.Players[2]
	a.Position, a.RoomID = p.Vec2{Y: 1}, h.RoomID
	a.Resources.HP = 40
	giveBasic(h, "Epic")
	h.BasicProgress.Epic = c.BoltHealEvery - 1
	e := dummyTarget(w, 60, 2, 0)
	before := e.HP
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		w.Step(c.FixedDelta)
	}
	if e.HP >= before {
		t.Fatal("ordinary bolt missed")
	}
	checkValue(t, a.Resources.HP, 40+c.BoltHeal)
	checkValue(t, h.Resources.HP, h.Resources.MaxHP)
	hStats, aStats := supportResult(t, w, h.ID), supportResult(t, w, a.ID)
	checkValue(t, hStats.Skills[p.BasicAttack].Healing, c.BoltHeal)
	checkValue(t, hStats.Healing, c.BoltHeal)
	checkValue(t, aStats.Skills[p.BasicAttack].Healing, 0)
	checkValue(t, aStats.Healing, 0)
}

// Simulate an actual ordinary enemy shot after the player has earned an
// Aegis shield from a standard ability or an upgraded dash.
func supportShot(t *testing.T, w *World, target *Player) {
	t.Helper()
	if target.ShieldUntil <= w.Time || target.InvulnerableUntil > w.Time {
		t.Fatal("no usable shield", target.ShieldUntil, target.InvulnerableUntil, w.Time)
	}
	before := target.Resources.HP
	shot := w.spawnProjectile(p.Arrow, 90, true, target.Position.Sub(p.Vec2{X: .8}), p.Vec2{X: 1}, c.ArcherArrowSpeed, 10, .18, 2)
	w.Step(c.FixedDelta)
	if w.Projectiles[shot.ID] != nil {
		t.Fatal("projectile did not hit")
	}
	checkValue(t, before-target.Resources.HP, 4)
}

func TestDashShieldCreditsItsCaster(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Cleric} {
		t.Run(string(class), func(t *testing.T) {
			w, h := newTestWorld(t, class)
			h.Position, h.Aim = p.Vec2{}, p.Vec2{X: 1}
			h.RoomID = w.Dungeon.FindRoom(h.Position)
			target := h
			if class == p.Guardian {
				grantSkill(h, p.Dash, "Rare")
			} else {
				grantSkill(h, p.Dash, "Epic")
				if err := w.AddPlayer(2, "Ally", p.Guardian); err != nil {
					t.Fatal(err)
				}
				target = w.Players[2]
				target.Position, target.RoomID = p.Vec2{X: 1}, h.RoomID
			}
			if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionDash, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			for w.Time < target.InvulnerableUntil {
				w.Step(c.FixedDelta)
			}
			supportShot(t, w, target)
			stats := supportResult(t, w, h.ID)
			checkValue(t, stats.Skills[p.Dash].Blocked, 6)
			checkValue(t, stats.Blocked, 6)
			if target != h {
				checkValue(t, supportResult(t, w, target.ID).Blocked, 0)
			}
		})
	}
}

func TestDashShieldCreditFollowsLongestActiveWard(t *testing.T) {
	for _, delayed := range []bool{false, true} {
		name := "shorter_dash"
		if delayed {
			name = "extending_dash"
		}
		t.Run(name, func(t *testing.T) {
			w, cleric := newTestWorld(t, p.Cleric)
			cleric.Position, cleric.Aim = p.Vec2{}, p.Vec2{X: 1}
			cleric.RoomID = w.Dungeon.FindRoom(cleric.Position)
			if err := w.AddPlayer(2, "Guard", p.Guardian); err != nil {
				t.Fatal(err)
			}
			guard := w.Players[2]
			guard.Position, guard.RoomID = p.Vec2{X: 1}, cleric.RoomID
			guard.Skills[p.SlotQ] = p.Aegis
			if err := w.ApplyAction(guard.ID, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			originalEnd := guard.ShieldUntil
			if delayed {
				for w.Time < originalEnd-1 {
					w.Step(c.FixedDelta)
				}
			}
			grantSkill(cleric, p.Dash, "Epic")
			if err := w.ApplyAction(cleric.ID, p.Action{Kind: p.ActionDash, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			wantEnd := max(originalEnd, w.Time+c.AllyShieldSeconds)
			checkValue(t, guard.ShieldUntil, wantEnd)
			if (guard.ShieldUntil > originalEnd) != delayed {
				t.Fatal("invalid overlap fixture")
			}
			supportShot(t, w, guard)
			cStats, gStats := supportResult(t, w, cleric.ID), supportResult(t, w, guard.ID)
			if delayed {
				checkValue(t, cStats.Skills[p.Dash].Blocked, 6)
				checkValue(t, gStats.Skills[p.Aegis].Blocked, 0)
			} else {
				checkValue(t, cStats.Skills[p.Dash].Blocked, 0)
				checkValue(t, gStats.Skills[p.Aegis].Blocked, 6)
			}
		})
	}
}
