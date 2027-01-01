package simulation

import (
	c "dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

// A controlled prior victory and equipped relic; combat and damage are all
// actual World.Step / normal ApplyAction after room setup.
func TestMimicSealResetsForNextCombat(t *testing.T) {
	w := newDraft47(t, 42, 1)
	h := w.Players[1]
	acceptDraft47(t, w, h, 1)
	w.LockExpeditionParty()
	receiveRelic(&h.Relics, p.RelicDrop{Kind: p.StoneSeal, Rank: 3}, 0)
	var mr *d.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Mimic {
			mr = r
			break
		}
	}
	if mr == nil {
		t.Fatal("no generated mimic")
	}
	mr.Visited = true
	mr.State = d.RoomCleared
	h.Position = mr.Bounds.Center()
	h.RoomID = mr.ID
	w.placeLure(mr)
	found := false
	for _, dir := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		pos := w.lure.Position.Add(dir.Mul(1.35))
		if w.Dungeon.CanOccupy(pos, c.PlayerRadius) && w.Dungeon.LineClear(pos, w.lure.Position) && w.clearOfDoors(pos, mr) {
			h.Position = pos
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no inspect point")
	}
	start := h.Resources.HP
	footAction(t, w, h, p.ActionInspect)
	m := w.mimic
	if m == nil {
		t.Fatal("normal Inspect did not start mimic")
	}
	t.Logf("mimic room=%s pos=%v hp=%.1f, monster=%.1f, seal bonus=%.2f", mr.ID, h.Position, start, m.HP, h.bonus(p.StoneSeal))
	// Deliberately receive the bite once; then approach and use ordinary swings.
	var sawSeal bool
	for i := 0; i < 1800 && w.inCombat() && !h.Dead; i++ {
		aim := m.Position.Sub(h.Position).Normalize()
		var move p.Vec2
		if sawSeal && h.Position.Distance(m.Position) > 2.25 {
			move = aim
		}
		footInput(t, w, h, move, aim)
		if sawSeal && !w.incapacitated(h) && h.AttackCooldown <= 0 && h.Position.Distance(m.Position) < 3.05 {
			footAction(t, w, h, p.ActionAttack)
		}
		w.Step(c.FixedDelta)
		if !sawSeal && h.sealUsed {
			sawSeal = true
			t.Logf("first real mimic hit tick=%d HP=%.3f loss=%.3f", w.Tick, h.Resources.HP, start-h.Resources.HP)
		}
	}
	if !sawSeal || h.Dead || w.inCombat() || !m.Dead {
		t.Fatalf("fight fixture failed: sawSeal=%v hero=%v HP=%f mimic=%f active=%v", sawSeal, h.Dead, h.Resources.HP, m.HP, w.inCombat())
	}
	t.Logf("real mimic death tick=%d hero HP=%.3f sealUsed=%v shard balance=%d pending=%d", w.Tick, h.Resources.HP, h.sealUsed, h.Relics.Shards, len(h.pending))
	if h.sealUsed {
		t.Errorf("Stone Seal still spent after actual completed Mimic fight")
	}
	// Next distinct combat. Ordinary archer at a clear position, no modified hit/HP.
	var nr *d.Room
	var hp, enemyPos p.Vec2
	for _, r := range w.Dungeon.Rooms {
		if r == mr || r.Role != d.RoleCombat || len(r.Waves) != 0 || r.State != d.RoomIdle {
			continue
		}
		for _, dir := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			a, b := r.Bounds.Center().Sub(dir.Mul(2.5)), r.Bounds.Center().Add(dir.Mul(2.5))
			if w.Dungeon.CanOccupy(a, c.PlayerRadius) && w.Dungeon.CanOccupy(b, c.Monsters[p.SkeletonArcher].Radius) && w.Dungeon.LineClear(a, b) && w.clearOfDoors(a, r) && r.GroundAt(a) != d.Chapel {
				nr = r
				hp = a
				enemyPos = b
				break
			}
		}
		if nr != nil {
			break
		}
	}
	if nr == nil {
		t.Fatal("no normal room")
	}
	h.Position, h.RoomID = hp, nr.ID
	nr.Visited = true
	nr.Spawns = []d.Spawn{{Kind: p.SkeletonArcher, Position: enemyPos}}
	w.startRoom(nr)
	// Face away from archer to avoid incidental Guardian weapon guard.
	var enemy *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.SkeletonArcher && !e.Dead && e.RoomID == nr.ID {
			enemy = e
		}
	}
	if enemy == nil {
		t.Fatal("no archer")
	}
	before := h.stats.Taken
	for i := 0; i < 600 && h.stats.Taken == before && !h.Dead; i++ {
		footInput(t, w, h, p.Vec2{}, h.Position.Sub(enemy.Position).Normalize())
		w.Step(c.FixedDelta)
	}
	loss := h.stats.Taken - before
	t.Logf("distinct room=%s first actual incoming HP damage=%.3f raw archer=%.3f expected seal=%.3f heroHP=%.3f", nr.ID, loss, enemy.Damage, enemy.Damage*(1-h.bonus(p.StoneSeal)), h.Resources.HP)
	if loss <= 0 {
		t.Fatal("next foe never damaged hero")
	}
	if loss < enemy.Damage*(1-h.bonus(p.StoneSeal))-.01 || loss > enemy.Damage*(1-h.bonus(p.StoneSeal))+.01 {
		t.Errorf("next fight received %.3f; expected %.3f from first archer arrow with fresh Seal", loss, enemy.Damage*(1-h.bonus(p.StoneSeal)))
	}
}

// Test combat-end bookkeeping separately from the real solo Step duel above.
// A hero disconnected after Inspect is still a participant, while someone
// who left before the fight is not entitled to its reset or rewards.
func TestMimicCombatEffectsParticipants(t *testing.T) {
	w, h, room := expeditionFight(t, "mimic")
	if err := w.AddPlayer(2, "Tank", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(3, "Absent", p.Cleric); err != nil {
		t.Fatal(err)
	}
	outsider := w.Players[3]
	outsider.sealUsed = true
	outsider.spursUntil = 100
	outsider.passive = passiveCombat{hits: 2, until: 100}
	w.RemovePlayer(3)
	if err := w.AddPlayer(4, "Cleric", p.Cleric); err != nil {
		t.Fatal(err)
	}
	tank, fallen := w.Players[2], w.Players[4]
	for _, a := range []*Player{h, tank, fallen} {
		receiveRelic(&a.Relics, p.RelicDrop{Kind: p.StoneSeal, Rank: 3}, 0)
		receiveRelic(&a.Relics, p.RelicDrop{Kind: p.WindSpurs, Rank: 3}, 1)
	}
	tank.awakening.Current = p.Passive{ID: c.Rush, Level: 1}
	h.Position = w.lure.Position.Add(p.Vec2{Y: 1.35})
	footAction(t, w, h, p.ActionInspect)
	m := w.mimic
	if m == nil || len(w.participants) != 3 || w.participants[outsider] {
		t.Fatal("wrong mimic participants")
	}
	w.damagePlayer(tank, 10)
	checkValue(t, tank.Resources.MaxHP-tank.Resources.HP, 6)
	footInput(t, w, tank, p.Vec2{X: 1}, p.Vec2{X: 1})
	footAction(t, w, tank, p.ActionDash)
	if !tank.sealUsed || tank.spursUntil <= w.Time || tank.passive.until <= w.Time {
		t.Fatal("did not charge real combat effects")
	}
	spurs, passive := tank.spursUntil, tank.passive
	w.RemovePlayer(tank.ID)
	if err := w.AddPlayer(8, "Tank", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if w.Players[8] != tank || !tank.sealUsed || tank.spursUntil != spurs || tank.passive != passive {
		t.Fatal("reconnected within combat reset effects")
	}
	w.RemovePlayer(tank.ID)
	w.damagePlayer(fallen, 10000)
	if !fallen.Dead || !fallen.sealUsed {
		t.Fatal("dead participant did not spend seal")
	}
	w.damagePlayer(h, 10)
	if !h.sealUsed {
		t.Fatal("current participant did not spend seal")
	}
	// Unit-level terminal damage, not the real combat controller in the
	// other regression. Assert no duplicate recovery/reward after completion.
	w.damageEnemy(m, 9999, h.ID)
	beforeResources := map[*Player]p.Resources{h: h.Resources, tank: tank.Resources, fallen: fallen.Resources, outsider: outsider.Resources}
	beforeStats := w.totals
	beforeClears := w.combatClears
	w.checkCombatEnd()
	w.checkCombatEnd()
	if room.State != d.RoomCleared || w.inCombat() || w.combatClears != beforeClears || (w.totals.Rooms != beforeStats.Rooms || w.totals.Morgrave != beforeStats.Morgrave || w.totals.Lich != beforeStats.Lich) {
		t.Fatal("mimic completion duplicated room statistics or remained active")
	}
	for _, a := range []*Player{h, tank, fallen} {
		if a.Resources != beforeResources[a] || a.sealUsed || a.spursUntil != 0 || a.passive != (passiveCombat{}) || a.Relics.Shards != 2 || len(a.pending) != 1 || a.pending[0].Rank != 2 {
			t.Fatal("participant combat state or reward incorrect", a.Name, a.Resources, a.sealUsed, a.spursUntil, a.passive, a.Relics.Shards, a.pending)
		}
	}
	if !outsider.sealUsed || outsider.spursUntil != 100 || outsider.passive != (passiveCombat{hits: 2, until: 100}) || outsider.Relics.Shards != 0 || len(outsider.pending) != 0 || outsider.Resources != beforeResources[outsider] {
		t.Fatal("nonparticipant state changed")
	}
	if err := w.AddPlayer(9, "Tank", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if w.Players[9] != tank || tank.sealUsed || tank.passive != (passiveCombat{}) || tank.spursUntil != 0 || tank.Relics.Shards != 2 || len(tank.pending) != 1 {
		t.Fatal("saved participant did not retain reset and personal reward")
	}
	if !fallen.Dead || len(w.chests) != 1 || h.stats.Mimics != 1 {
		t.Fatal("mimic bookkeeping changed", fallen.Dead, len(w.chests), h.stats.Mimics)
	}
}
