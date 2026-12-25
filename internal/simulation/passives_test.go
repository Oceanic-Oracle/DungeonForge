package simulation

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func passiveArena(t *testing.T, class p.ClassID, id p.PassiveID, level int) (*World, *Player) {
	w, h := newTestWorld(t, class)
	h.Position = p.Vec2{}
	h.Aim = p.Vec2{X: 1}
	h.AttackRange, h.AttackAim = 3, h.Aim
	h.awakening.Current = p.Passive{ID: id, Level: level}
	if w.passive(h, id) != 0 {
		t.Fatal("outside combat")
	}
	w.participants = map[*Player]bool{h: true}
	return w, h
}
func TestPassiveGuardian(t *testing.T) {
	for i, bonus := range []float32{.25, .4, .55} {
		w, h := passiveArena(t, p.Guardian, c.Counter, i+1)
		h.InvulnerableUntil = 1
		w.damagePlayer(h, 10)
		h.InvulnerableUntil = 0
		h.AvatarUntil = 1
		h.TemporaryHP = 10
		w.enemyHit(40, h, 10)
		if h.passive.until != 0 {
			t.Fatal("absorbed")
		}
		w.damagePlayer(h, 1)
		w.Time = 1
		w.enemyHit(40, h, 1)
		w.swing(h, 20)
		if h.passive.until != 5 {
			t.Fatal("refresh/miss")
		}
		a, b := dummyTarget(w, 40, 1, 0), dummyTarget(w, 41, 2, 0)
		h.Relics.Slots = [3]p.Relic{p.Feather, p.Fang, p.HunterTip}
		for _, k := range h.Relics.Slots {
			h.Relics.Best[k] = 3
		}
		b.HP = 250
		w.swing(h, 20)
		checkValue(t, 1000-a.HP, 20*(1.5+bonus))
		checkValue(t, 250-b.HP, 20*(1.3+bonus))
		t.Logf("Counter %d with Feather III + Tip III: %.2f", i+1, 1000-a.HP)
		before := a.HP
		w.swing(h, 20)
		checkValue(t, before-a.HP, 22)
		w.damagePlayer(h, 1)
		w.Time += 4
		before = a.HP
		w.swing(h, 20)
		checkValue(t, before-a.HP, 22)

		w, h = passiveArena(t, p.Guardian, c.Resolve, i+1)
		h.Resources.MaxHP = 100
		h.Resources.HP = 41
		w.damagePlayer(h, 1)
		checkValue(t, h.Resources.HP, 40)
		h.sealUsed = false
		h.Relics.Slots[0] = p.StoneSeal
		h.Relics.Best[p.StoneSeal] = 3
		h.ShieldUntil = 1
		h.AvatarUntil = 1
		h.TemporaryHP = 6
		w.damagePlayer(h, 40)
		checkValue(t, 40-h.Resources.HP, 6*(1-[]float32{.10, .15, .20}[i]))

		w, h = passiveArena(t, p.Guardian, c.Crowd, i+1)
		h.Resources.Mana = 0
		dummyTarget(w, 40, 1, 0)
		w.swing(h, 1)
		checkValue(t, h.Resources.Mana, 0)
		dummyTarget(w, 41, 2, 0)
		dummyTarget(w, 42, 2, 1)
		w.swing(h, 1)
		checkValue(t, h.Resources.Mana, []float32{3, 5, 7}[i])
		h.Resources.Mana = h.Resources.MaxMana - 1
		w.swing(h, 1)
		checkValue(t, h.Resources.Mana, h.Resources.MaxMana)

		w, h = passiveArena(t, p.Guardian, c.Rush, i+1)
		h.DashCooldown = 1
		if w.dash(h) == nil || h.passive.until != 0 {
			t.Fatal("failed dash")
		}
		h.DashCooldown = 0
		if err := w.dash(h); err != nil {
			t.Fatal(err)
		}
		a = dummyTarget(w, 40, h.Position.X+1, h.Position.Y)
		w.swing(h, 10)
		checkValue(t, 1000-a.HP, 10*(1+[]float32{.12, .18, .24}[i]))
		w.Time = 2
		before = a.HP
		w.swing(h, 10)
		checkValue(t, before-a.HP, 10)
	}
}
func TestPassiveRanger(t *testing.T) {
	for i, bonus := range []float32{.18, .27, .36} {
		w, h := passiveArena(t, p.Ranger, c.Prey, i+1)
		giveBasic(h, "Epic")
		a, b := dummyTarget(w, 40, 2, 0), dummyTarget(w, 41, 3, 0)
		w.releaseShot(h, 20)
		for _, s := range w.Projectiles {
			a.Position.Y = s.Position.Y
			b.Position.Y = s.Position.Y
		}
		a.SlowUntil = 1
		a.RootUntil = 1
		b.RootUntil = 1
		w.updateProjectiles(.3)
		checkValue(t, 1000-a.HP, 20*(1+bonus))
		checkValue(t, 1000-b.HP, 20*c.PierceDamage)
		t.Logf("Prey %d slowed + rooted: %.2f", i+1, 1000-a.HP)
		a.SlowUntil = 0
		checkValue(t, w.shotBonus(h, a), bonus)
		a.SlowUntil = 1
		a.RootUntil = 0
		checkValue(t, w.shotBonus(h, a), bonus)
		w.Time = 1
		checkValue(t, w.shotBonus(h, a), 0)

		w, h = passiveArena(t, p.Ranger, c.FarAim, i+1)
		a = dummyTarget(w, 40, 6, 0)
		checkValue(t, w.shotBonus(h, a), []float32{.10, .15, .20}[i])
		h.Position.X = .01
		checkValue(t, w.shotBonus(h, a), 0)

		w, h = passiveArena(t, p.Ranger, c.Roll, i+1)
		h.Skills[p.SlotQ] = p.PowerShot
		h.Cooldowns[p.PowerShot] = 2
		h.RootedUntil = 1
		if w.dash(h) == nil {
			t.Fatal("rooted")
		}
		checkValue(t, h.Cooldowns[p.PowerShot], 2)
		h.RootedUntil = 0
		if err := w.dash(h); err != nil {
			t.Fatal(err)
		}
		checkValue(t, h.Cooldowns[p.PowerShot], 2-[]float32{.5, .75, 1}[i])
		h.Cooldowns[p.PowerShot] = .2
		w.passiveDash(h)
		checkValue(t, h.Cooldowns[p.PowerShot], 0)

		w, h = passiveArena(t, p.Ranger, c.Rhythm, i+1)
		h.Resources.Mana = 0
		w.shotBonus(h, a)
		w.releaseShot(h, 10)
		w.updateProjectiles(4)
		w.shotBonus(h, a)
		checkValue(t, h.Resources.Mana, 0)
		w.shotBonus(h, a)
		checkValue(t, h.Resources.Mana, []float32{4, 6, 8}[i])
		h.Resources.Mana = h.Resources.MaxMana - 1
		for range 3 {
			w.shotBonus(h, a)
		}
		checkValue(t, h.Resources.Mana, h.Resources.MaxMana)
	}
}
func TestPassiveCleric(t *testing.T) {
	for i, bonus := range []float32{.15, .25, .35} {
		w, h := passiveArena(t, p.Cleric, c.Blessing, i+1)
		h.Skills[p.SlotQ] = p.Heal
		if w.useAbility(h, p.SlotQ) == nil || h.passive.until != 0 {
			t.Fatal("full")
		}
		h.Resources.HP--
		if err := w.useAbility(h, p.SlotQ); err != nil {
			t.Fatal(err)
		}
		w.releaseShot(h, 10)
		w.updateProjectiles(4)
		if h.passive.until != 6 {
			t.Fatal("miss")
		}
		giveBasic(h, "Legendary")
		a, b := dummyTarget(w, 40, 2, 0), dummyTarget(w, 41, 3, 0)
		w.releaseShot(h, 20)
		for _, s := range w.Projectiles {
			a.Position.Y = s.Position.Y
		}
		w.updateProjectiles(.3)
		checkValue(t, 1000-a.HP, 20*(1+[]float32{.35, .55, .75}[i]))
		t.Logf("Blessing %d: %.2f", i+1, 1000-a.HP)
		checkValue(t, 1000-b.HP, c.BoltChainDamage)
		checkValue(t, w.shotBonus(h, a), 0)
		h.passive.until = 6
		w.Time = 6
		checkValue(t, w.shotBonus(h, a), 0)

		w, h = passiveArena(t, p.Cleric, c.Hope, i+1)
		if err := w.AddPlayer(2, "Ally", p.Ranger); err != nil {
			t.Fatal(err)
		}
		ally := w.Players[2]
		ally.Position = h.Position
		h.Skills[p.SlotQ] = p.Heal
		h.Upgrades[p.Upgrade{Ability: p.Heal, Rarity: "Legendary"}] = true
		h.Resources.MaxHP = 200
		h.Resources.HP = 70
		ally.Resources.MaxHP = 200
		ally.Resources.HP = 71
		stats := c.SkillStats(p.Heal, c.Classes[p.Cleric].Abilities[p.Heal], h.Upgrades)
		if err := w.useAbility(h, p.SlotQ); err != nil {
			t.Fatal(err)
		}
		checkValue(t, h.Resources.HP-70, stats.Healing*(1+bonus))
		checkValue(t, ally.Resources.HP-71, stats.Healing/2)

		w, h = passiveArena(t, p.Cleric, c.Flame, i+1)
		a.Burner = 5
		a.BurnUntil = 1
		checkValue(t, w.shotBonus(h, a), bonus)
		w.Time = 1
		checkValue(t, w.shotBonus(h, a), 0)
		w, h = passiveArena(t, p.Cleric, c.Focus, i+1)
		h.Relics.Slots[0] = p.AmberVessel
		h.Relics.Best[p.AmberVessel] = 3
		h.Resources.Mana = 0
		h.Resources.Ordinary = 1
		h.Resources.Heavy = 0
		regen := c.Classes[h.Class].ManaRegen
		w.updatePlayers(1)
		checkValue(t, h.Resources.Mana, regen*1.2)
		h.Resources.Mana = 0
		h.Resources.Ordinary = 0
		h.Resources.Heavy = 1
		w.updatePlayers(1)
		checkValue(t, h.Resources.Mana, regen*(1.2+bonus))
	}
}
func TestPassiveLifetime(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	if err = w.AddPlayer(1, "Mira", p.Ranger); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.awakening.Current = p.Passive{ID: c.Rhythm, Level: 1}
	for _, room := range w.Dungeon.Rooms {
		if len(room.Waves) == 0 {
			continue
		}
		h.Position = room.Bounds.Center()
		h.RoomID = room.ID
		w.startRoom(room)
		h.passive.hits = 2
		w.RemovePlayer(1)
		if err = w.AddPlayer(2, "Mira", p.Ranger); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 30 && room.State == d.RoomActive; i++ {
			if w.Players[2].passive.hits != 2 {
				t.Fatal("early reset")
			}
			clear(w.Enemies)
			w.Tick = max(w.Tick+1, w.wave.NextTick)
			w.checkCombatEnd()
		}
		if w.wave.Phase != p.WaveComplete || h.passive.hits != 0 {
			t.Fatal("end")
		}
		break
	}
	h.passive.hits = 2
	w.damagePlayer(h, 10000)
	if !h.Dead || h.passive.hits != 0 || h.awakening.Current.ID != c.Rhythm {
		t.Fatal("death")
	}
	w.discoverFountain(w.Dungeon.Room("m02"))
	if h.Dead || h.awakening.Current.ID != c.Rhythm {
		t.Fatal("revive")
	}
	h.passive.hits = 2
	h.RoomID = "altar1"
	clearedAltarGuardFixture(t, w, w.Dungeon.Room(h.RoomID))
	h.Position = w.Dungeon.Room(h.RoomID).Bounds.Center()
	h.awakening.Used[0] = "altar2"
	a := w.awakeningFor(h)
	choice := a.Offer
	choice.ID = a.Options[1].ID
	if w.awaken(h, choice) != nil || h.passive.hits != 0 {
		t.Fatal("swap")
	}
	w = kingArena(t, p.Ranger)
	h = w.Players[1]
	h.awakening.Current = p.Passive{ID: c.Rhythm, Level: 1}
	h.passive.hits = 2
	w.damageEnemy(w.king.boss, 270, 1)
	kingSteps(w, 1)
	w.damageEnemy(w.king.boss, w.king.boss.HP-310, 1)
	if h.passive.hits != 2 {
		t.Fatal("phase")
	}
}
