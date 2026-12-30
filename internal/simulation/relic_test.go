package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"reflect"
	"slices"
	"testing"
)

// Historical immediate-collection policy for balance reports only.
func grantRelic(r *p.Relics, seed int64, id p.RoomID) {
	receiveRelic(r, rollRelic(seed, id), slices.Index(r.Slots[:], 0))
}

func TestRelicRoute(t *testing.T) {
	m := studyMaze(15)
	w := layoutWorld(t, 15, m.layout)
	checkStudy(w.AddPlayer(1, "Mira", p.Ranger))
	h := w.Players[1]
	for _, id := range []p.RoomID{"m01", "m02", "m06", "m07", "m09", "m10", "m09", "m12", "m14", "m12", "m09", "m07", "m06", "m08", "m11", "m19", "m21"} {
		room := w.Dungeon.Room(id)
		mazeCross(t, w, h, room)
		collectNow(t, w, h)
	}
	if err := w.equip(h, p.Action{Choice: 1, Relic: p.Feather, RelicRevision: h.Relics.Revision}); err != nil {
		t.Fatal(err)
	}
	r := h.Relics
	if r.Shards != 1 || improveRelic(&h.Relics, p.WindSpurs, config.RelicUpgradeCost) || h.Relics.Complete() || h.Relics.Slots != r.Slots {
		t.Fatal(h.Relics)
	}
	r = h.Relics
	if r.Slots != [3]p.Relic{p.Fang, p.Feather, p.Cloak} || r.Best[p.WindSpurs] != 1 {
		t.Fatal(r)
	}
	if err := w.ApplyAction(1, p.Action{Kind: p.ActionEquip, Sequence: 1, Relic: p.WindSpurs, Choice: 1, RelicRevision: r.Revision}); err != nil {
		t.Fatal(err)
	}
	if h.bonus(p.Feather) != 0 || h.bonus(p.WindSpurs) == 0 {
		t.Fatal(h.Relics)
	}
}

func TestRelicRanks(t *testing.T) {
	var r p.Relics
	for rank := uint8(1); rank <= 3; rank++ {
		if rank == 1 {
			grantRelic(&r, 15, "m01")
		} else if !improveRelic(&r, p.Fang, config.RelicUpgradeCost) {
			t.Fatal(r)
		}
		check := func(shards int, delta int) {
			d := r.History[len(r.History)-1]
			if len(r.History) != int(rank-1)*4+1+shards || d.Kind != p.Fang || d.ShardDelta != delta || r.Shards != shards || r.Best[p.Fang] != rank || r.Slots != [3]p.Relic{p.Fang} || config.RelicBonus(&r, p.Fang) != []float32{0, .08, .14, .20}[rank] {
				t.Fatal(r)
			}
		}
		delta := 0
		if rank > 1 {
			delta = -3
		}
		check(0, delta)
		if d := r.History[len(r.History)-1]; d.Rank != rank || d.Previous != rank-1 || d.Equipped != (rank == 1) {
			t.Fatal(d)
		}
		for i := 1; i <= 3; i++ {
			grantRelic(&r, 15, "m01")
			check(i, 1)
			if d := r.History[len(r.History)-1]; d.Rank != 1 || d.Previous != rank {
				t.Fatal(d)
			}
		}
	}
}

func TestRelicEquipment(t *testing.T) {
	w, h := newTestWorld(t, p.Ranger)
	r := &h.Relics
	for k := p.Feather; k < p.RelicCount; k++ {
		r.Best[k] = 3
	}
	r.Slots = [3]p.Relic{p.Feather, p.Cloak, p.Fang}
	h.DashCooldown = 1.5
	a := p.Action{Kind: p.ActionEquip, Relic: p.Sundial, Choice: 2, Sequence: 1}
	room := w.Dungeon.Rooms[1]
	room.State = d.RoomActive
	if w.ApplyAction(1, a) == nil {
		t.Fatal("combat")
	}
	room.State = d.RoomCleared
	for _, bad := range []p.Action{{Choice: -1, Relic: p.Sundial}, {Choice: 3, Relic: p.Sundial}, {Relic: p.Cloak}, {Relic: 99}, {Relic: p.Sundial, RelicRevision: 9}} {
		if w.equip(h, bad) == nil {
			t.Fatal(bad)
		}
	}
	r.Best[p.Sundial] = 0
	if w.equip(h, a) == nil {
		t.Fatal("unowned")
	}
	r.Best[p.Sundial] = 3
	a.Sequence++
	if w.ApplyAction(1, a) != nil || w.ApplyAction(1, a) == nil || r.Slots[2] != p.Sundial || h.DashCooldown != 1.5 || h.bonus(p.Fang) != 0 || r.Best[p.Fang] != 3 {
		t.Fatal(r)
	}
	if w.equip(h, p.Action{Choice: 2, Relic: p.Fang, RelicRevision: r.Revision}) != nil || w.equip(h, a) == nil {
		t.Fatal("stale revision")
	}
}

func TestRelicSecondaryEffects(t *testing.T) {
	for _, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		w, h := newTestWorld(t, c)
		h.Position = p.Vec2{}
		h.Aim = p.Vec2{X: 1}
		h.Resources.HP = 50
		h.Relics.Slots = [3]p.Relic{p.Feather, p.Fang}
		h.Relics.Best[p.Feather], h.Relics.Best[p.Fang] = 3, 3
		giveBasic(h, "Epic", "Legendary")
		target := dummyTarget(w, 40, 1.8, 0)
		target.HP = 200
		switch c {
		case p.Guardian:
			h.BasicProgress.Epic = config.SwordHealEvery - 1
			h.BasicProgress.Legendary = config.SwordWaveEvery - 1
			basicStrike(t, w, h)
			checkValue(t, h.Resources.HP, 50+config.SwordHeal)
			checkValue(t, 200-target.HP, 18*1.3+config.SwordWaveDamage)
		case p.Ranger:
			h.BasicProgress.Legendary = config.FanEvery - 1
			basicStrike(t, w, h)
			if len(w.Projectiles) != 3 {
				t.Fatal("fan")
			}
			for _, shot := range w.Projectiles {
				if shot.Velocity.Y != 0 && (shot.feather != 0 || shot.fang != 0) {
					t.Fatal("side arrow")
				}
			}
		case p.Cleric:
			h.BasicProgress.Epic = config.BoltHealEvery - 1
			basicStrike(t, w, h)
			for _, shot := range w.Projectiles {
				target.Position.Y = shot.Position.Y
			}
			w.updateProjectiles(.3)
			checkValue(t, h.Resources.HP, 50+config.BoltHeal)
		}
	}
}

func TestRelicDamage(t *testing.T) {
	for rank := uint8(1); rank <= 3; rank++ {
		feather := [4]float32{0, .04, .07, .10}[rank]
		fang := [4]float32{0, .08, .14, .20}[rank]
		for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
			for _, hp := range []float32{1000, 999, 301, 300, 200} {
				w, h := newTestWorld(t, class)
				h.Position = p.Vec2{}
				h.Aim = p.Vec2{X: 1}
				giveBasic(h, "Common", "Epic", "Legendary")
				h.Relics.Slots = [3]p.Relic{p.Feather, p.Fang, p.HunterTip}
				h.Relics.Best[p.Feather], h.Relics.Best[p.Fang], h.Relics.Best[p.HunterTip] = rank, rank, rank
				target := dummyTarget(w, 40, 1.8, 0)
				target.HP = hp
				basicStrike(t, w, h)
				base := config.Classes[class].AttackDamage * config.BasicDamage
				if class == p.Guardian {
					base = 18 * config.BasicDamage
				}
				if class != p.Guardian {
					for _, shot := range w.Projectiles {
						target.Position.Y = shot.Position.Y
					}
					other := dummyTarget(w, 41, 3, target.Position.Y)
					w.updateProjectiles(.3)
					if class == p.Ranger {
						checkValue(t, 1000-other.HP, base*config.PierceDamage)
					}
					if class == p.Cleric {
						checkValue(t, 1000-other.HP, config.BoltChainDamage)
					}
				}
				bonus := feather
				if hp == 1000 {
					bonus += [4]float32{0, .2, .3, .4}[rank]
				}
				if hp <= 300 {
					bonus += fang
				}
				checkValue(t, hp-target.HP, base*(1+bonus))
				h.Relics.Slots[2] = p.Sundial
				h.Relics.Best[p.Sundial] = rank
				grantDash(h, "Common")
				_, cd := config.DashStats(class, h.Upgrades)
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
				checkValue(t, h.DashCooldown, cd*(1-feather))
			}
		}
		w, h := newTestWorld(t, p.Guardian)
		h.Relics.Slots[0] = p.Cloak
		h.Relics.Best[p.Cloak] = rank
		before := h.Resources.HP
		w.spawnProjectile(p.Arrow, 40, true, h.Position, p.Vec2{X: 1}, 10, 20, .1, 1)
		w.updateProjectiles(.05)
		checkValue(t, before-h.Resources.HP, 20*(1-[4]float32{0, .05, .09, .13}[rank]))
		before = h.Resources.HP
		w.enemyHit(40, h, 20)
		checkValue(t, before-h.Resources.HP, 20)
	}
}

func TestRelicParticipants(t *testing.T) {
	m := studyMaze(15)
	w := layoutWorld(t, 15, m.layout)
	for i, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		checkStudy(w.AddPlayer(p.EntityID(i+1), string(c), c))
	}
	w.RemovePlayer(3)
	h := w.Players[2]
	r := w.Dungeon.Room("m01")
	w.startRoom(r)
	h.Relics.Shards = 2
	h.Relics.Slots[2] = p.StoneSeal
	h.Relics.Best[p.StoneSeal] = 3
	h.spursUntil = w.Time + 2
	w.damagePlayer(h, 1000)
	if !h.sealUsed || h.spursUntil != 0 {
		t.Fatal("death state")
	}
	w.RemovePlayer(2)
	clear(w.Enemies)
	w.checkCombatEnd()
	w.checkCombatEnd()
	checkStudy(w.AddPlayer(4, string(p.Ranger), p.Ranger))
	checkStudy(w.AddPlayer(5, string(p.Cleric), p.Cleric))
	if !h.Dead || len(h.pending) != 1 || len(w.Players[5].pending) != 0 || w.combatClears != 1 {
		t.Fatal("participants")
	}
	w.discoverFountain(w.Dungeon.Room("m02"))
	collectNow(t, w, h)
	if h.sealUsed || h.Relics.Shards != 2 || h.Dead || h.bonus(p.Fang) != .08 || w.combatClears != 1 {
		t.Fatal("revive")
	}
	for _, room := range w.Dungeon.Rooms {
		if len(room.Waves) == 0 {
			continue
		}
		// The maze horde qualifies without modifying the encounter.
		if z, err := room.InitialDanger(); err != nil || z.Band != d.High {
			t.Fatal(z, err)
		}
		h.Position = room.Bounds.Center()
		h.RoomID = room.ID
		w.startRoom(room)
		hp := h.Resources.HP
		w.damagePlayer(h, 10)
		checkValue(t, hp-h.Resources.HP, 6)
		w.RemovePlayer(h.ID)
		checkStudy(w.AddPlayer(6, string(p.Ranger), p.Ranger))
		w.damagePlayer(w.Players[6], 10)
		checkValue(t, hp-w.Players[6].Resources.HP, 16)
		for i := 0; i < 30 && room.State == d.RoomActive; i++ {
			if !h.sealUsed || len(h.Relics.History) != 1 || w.combatClears != 1 {
				t.Fatal("early wave")
			}
			clear(w.Enemies)
			w.Tick = max(w.Tick+1, w.wave.NextTick)
			w.checkCombatEnd()
		}
		if w.wave.Phase != p.WaveComplete || len(h.pending) != 1 || w.combatClears != 2 {
			t.Fatal("horde", w.wave)
		}
		return
	}
	t.Fatal("no heavy horde")
}

func TestRelicDeal(t *testing.T) {
	for seed := int64(1); seed <= 100; seed++ {
		m := studyMaze(seed)
		if m.hints[m.curse].Bones != 3 {
			continue
		}
		w := layoutWorld(t, seed, m.layout)
		w.EnableCurse(true)
		checkStudy(w.AddPlayer(1, "Hero", p.Guardian))
		h := w.Players[1]
		h.Position, h.RoomID = w.curse.Position, m.curse
		w.startRoom(w.Dungeon.Room(m.curse))
		clear(w.Enemies)
		w.checkCombatEnd()
		if len(h.pending) != 1 || !w.curse.Open {
			t.Fatal("missing reward")
		}
		if _, token := w.nearbyDrop(h); token != 0 {
			t.Fatal("overlapping interactions")
		}
		before := h.Resources.MaxHP
		deal := w.dealFor(h)
		collectNow(t, w, h)
		if w.dealFor(h) != deal || h.Resources.MaxHP != before || !w.curse.Open {
			t.Fatal("chest changed deal")
		}
		if err := w.chooseDeal(h, p.Action{Choice: 1, OfferToken: w.dealFor(h).Token}); err != nil || before-h.Resources.MaxHP != 20 {
			t.Fatal(err)
		}
		t.Log(seed, m.curse)
		return
	}
	t.Fatal("no heavy curse")
}

func TestRelicUpgrade(t *testing.T) {
	w, h := newTestWorld(t, p.Ranger)
	r := &h.Relics
	r.Slots = [3]p.Relic{p.Feather, p.Cloak, p.Fang}
	r.Best[p.Feather], r.Best[p.Cloak], r.Best[p.Fang] = 3, 3, 3
	r.Shards = 2
	h.DashCooldown = 1.5
	a := p.Action{Kind: p.ActionImproveRelic, Relic: p.Sundial}
	reject := func() {
		t.Helper()
		before := *r
		before.History = slices.Clone(r.History)
		a.Sequence++
		if w.ApplyAction(1, a) == nil || !reflect.DeepEqual(before, *r) {
			t.Fatal(a, r)
		}
	}
	r.Best[p.Sundial] = 1
	reject()
	r.Shards = 10
	for _, k := range []p.Relic{0, 99, p.Feather} {
		a.Relic = k
		reject()
	}
	a.Relic = p.Sundial
	r.Best[p.Sundial] = 0
	reject()
	r.Best[p.Sundial] = 1
	room := w.Dungeon.Rooms[1]
	room.State = d.RoomActive
	reject()
	room.State = d.RoomCleared
	for _, flag := range []*bool{&w.Victory, &w.Defeat, &h.Dead} {
		*flag = true
		reject()
		*flag = false
	}
	slots := r.Slots
	a.Sequence++
	if w.ApplyAction(1, a) != nil || w.ApplyAction(1, a) == nil || r.Best[p.Sundial] != 2 || r.Shards != 7 || r.Revision != 1 || len(r.History) != 1 || r.History[0].ShardDelta != -3 || r.Slots != slots || h.bonus(p.Sundial) != 0 {
		t.Fatal(r)
	}
	reject()
	swap := p.Action{Kind: p.ActionEquip, Relic: p.Sundial, Sequence: a.Sequence + 1}
	if w.ApplyAction(1, swap) == nil || r.Slots != slots {
		t.Fatal("stale swap")
	}
	swap.Sequence++
	swap.RelicRevision = r.Revision
	a.RelicRevision = r.Revision
	if w.ApplyAction(1, swap) != nil {
		t.Fatal("equip")
	}
	a.Sequence = swap.Sequence
	reject()
	a.RelicRevision = r.Revision
	a.Sequence++
	if w.ApplyAction(1, a) != nil || r.Complete() || h.bonus(p.Sundial) != .1 || h.DashCooldown != 1.5 || r.Shards != 4 || r.Revision != 3 || len(r.History) != 2 {
		t.Fatal(r)
	}
	a.RelicRevision = r.Revision
	reject()
	grantRelic(r, 15, "m01")
	if r.Shards != 5 || r.History[2].ShardDelta != 1 {
		t.Fatal(r)
	}
	for k := p.StoneSeal; k < p.RelicCount; k++ {
		r.Best[k] = 3
	}
	grantRelic(r, 15, "m01")
	if !r.Complete() || r.Shards != 5 || r.Revision != 5 || len(r.History) != 4 || r.History[3].ShardDelta != 0 {
		t.Fatal(r)
	}
}

func TestRelicCombatBonuses(t *testing.T) {
	for rank := uint8(1); rank <= 3; rank++ {
		w, h := newTestWorld(t, p.Cleric)
		h.Position = p.Vec2{}
		h.Relics.Slots = [3]p.Relic{p.StoneSeal, p.WindSpurs, p.AmberVessel}
		for _, k := range h.Relics.Slots {
			h.Relics.Best[k] = rank
		}
		w.participants = map[*Player]bool{h: true}
		b := [4]float32{0, .1, .15, .2}[rank]
		hp := h.Resources.HP
		h.InvulnerableUntil = w.Time + 1
		w.damagePlayer(h, 100)
		h.InvulnerableUntil = 0
		h.AvatarUntil = w.Time + 3
		h.ShieldUntil = h.AvatarUntil
		h.TemporaryHP = 10
		w.damagePlayer(h, 10)
		if h.sealUsed || h.TemporaryHP != 6 {
			t.Fatal("absorbed")
		}
		w.damagePlayer(h, 40)
		checkValue(t, hp-h.Resources.HP, 10*(1-2*b))
		w.damagePlayer(h, 25)
		checkValue(t, hp-h.Resources.HP, 20-20*b)
		h.Input.Move = p.Vec2{X: 1}
		if err := w.dash(h); err != nil {
			t.Fatal(err)
		}
		first := h.spursUntil
		w.Time += .5
		if w.dash(h) == nil || h.spursUntil != first {
			t.Fatal("failed dash")
		}
		h.DashCooldown = 0
		h.Input.Move.X = -1
		if w.dash(h) != nil || h.spursUntil != w.Time+2 {
			t.Fatal("refresh")
		}
		h.Resources.Mana = 10
		h.SlowUntil = w.Time + 1
		w.updatePlayers(.05)
		checkValue(t, h.Resources.Mana, 10+.05*config.Classes[h.Class].ManaRegen*(1+b))
		checkValue(t, h.Velocity.Length(), config.PlayerSpeed*.45*(1+b))
		h.RootedUntil = h.SlowUntil
		w.updatePlayers(.05)
		checkValue(t, h.Velocity.Length(), 0)
		w.Time = h.spursUntil
		w.updatePlayers(.05)
		checkValue(t, h.Velocity.Length(), config.PlayerSpeed)
		h.spursUntil = w.Time + 1
		w.rewardCombat(&d.Room{})
		if h.sealUsed || h.spursUntil != 0 {
			t.Fatal("end combat")
		}
		h.Resources.Mana = 10
		w.updatePlayers(.05)
		checkValue(t, h.Resources.Mana, 10+.05*config.Classes[h.Class].ManaRegen)
	}
}

func TestSealEnemyHit(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		temporaryHP, damage, loss float32
	}{
		{"invulnerable", 0, 10, 0},
		{"fully absorbed", 10, 10, 0},
		{"partially absorbed", 10, 20, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h := newTestWorld(t, p.Guardian)
			w.participants = map[*Player]bool{h: true}
			h.Relics.Slots[0] = p.StoneSeal
			h.Relics.Best[p.StoneSeal] = 3
			if tc.temporaryHP > 0 {
				h.AvatarUntil = w.Time + 1
				h.TemporaryHP = tc.temporaryHP
			} else {
				h.InvulnerableUntil = w.Time + 1
			}

			const attacker p.EntityID = 42
			var losses []float32
			w.onEnemyHit = func(source, target p.EntityID, loss float32) {
				if source != attacker || target != h.ID {
					t.Errorf("hit from %d to %d, want %d to %d", source, target, attacker, h.ID)
				}
				losses = append(losses, loss)
			}
			hit := func(damage, wantLoss float32) {
				t.Helper()
				losses = nil
				before := h.Resources.HP
				w.enemyHit(attacker, h, damage)
				if loss := before - h.Resources.HP; loss != wantLoss {
					t.Errorf("lost %g HP, want %g", loss, wantLoss)
				}
				var want []float32
				if wantLoss > 0 {
					want = []float32{wantLoss}
				}
				if !slices.Equal(losses, want) {
					t.Errorf("onEnemyHit losses %v, want %v", losses, want)
				}
			}

			hit(tc.damage, tc.loss)
			if h.TemporaryHP != 0 || h.sealUsed != (tc.loss > 0) {
				t.Errorf("temporary HP %g, sealUsed %t", h.TemporaryHP, h.sealUsed)
			}
			w.Time++
			if tc.loss == 0 {
				hit(10, 6)
			}
			if !h.sealUsed {
				t.Error("seal unused after HP loss")
			}
			hit(10, 10)
		})
	}
}

func TestSealKingPhases(t *testing.T) {
	w := kingArena(t, p.Guardian)
	h := w.Players[1]
	h.Relics.Slots[0] = p.StoneSeal
	h.Relics.Best[p.StoneSeal] = 3
	hp := h.Resources.HP
	w.damagePlayer(h, 10)
	w.damageEnemy(w.king.boss, 270, 1)
	kingSteps(w, 1)
	w.damagePlayer(h, 10)
	w.damageEnemy(w.king.boss, w.king.boss.HP-310, 1)
	w.damagePlayer(h, 10)
	checkValue(t, hp-h.Resources.HP, 26)
}

func TestHunterTipPerTarget(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	h.Relics.Slots[0] = p.HunterTip
	h.Relics.Best[p.HunterTip] = 3
	h.Position = p.Vec2{}
	h.AttackRange = 3
	h.AttackAim = p.Vec2{X: 1}
	a, b := dummyTarget(w, 40, 1.5, 0), dummyTarget(w, 41, 1.5, 1)
	b.HP--
	w.swing(h, 10)
	checkValue(t, a.HP, 986)
	checkValue(t, b.HP, 989)
}

func TestRelicRepeatsByLocation(t *testing.T) {
	for k := p.Feather; k < p.RelicCount; k++ {
		for rank := uint8(1); rank <= 3; rank++ {
			for _, equipped := range []bool{false, true} {
				var r p.Relics
				r.Best[k] = rank
				if equipped {
					r.Slots[0] = k
				}
				before := r
				receiveRelic(&r, p.RelicDrop{Kind: k, Rank: 1}, -1)
				if r.Slots != before.Slots || r.Best != before.Best || r.Shards != 1 || r.Revision != 1 || len(r.History) != 1 || r.History[0].Previous != rank || r.History[0].ShardDelta != 1 {
					t.Fatal(k, rank, equipped, r)
				}
			}
		}
	}
}
