package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func expeditionFight(t *testing.T, id p.RoomID) (*World, *Player, *d.Room) {
	t.Helper()
	w, err := NewWorldWithLayout(p.TrainingSeed, d.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room(id)
	h := w.Players[1]
	h.Position, h.RoomID = r.Bounds.Center().Add(p.Vec2{Y: -6}), id
	w.updateRoomActivation()
	return w, h, r
}
func graveFight(t *testing.T) (*World, *Player, *Enemy, *Enemy) {
	t.Helper()
	w, h, _ := expeditionFight(t, "necromancer")
	var caster, body *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.Necromancer {
			caster = e
		} else if body == nil || body.ID > e.ID {
			body = e
		}
	}
	if caster == nil || body == nil {
		t.Fatal("no group")
	}
	w.damageEnemy(body, 500, h.ID)
	w.updateEnemies(config.FixedDelta)
	if caster.State != p.RaiseDead || caster.HealTargetID != body.ID {
		t.Fatal(caster.State)
	}
	return w, h, caster, body
}
func TestNecromancerRaiseOnceAndDismiss(t *testing.T) {
	w, h, c, body := graveFight(t)
	w.Tick = c.ImpactTick
	w.resolveDarkCasts()
	var m *Enemy
	for _, e := range w.Enemies {
		if e.raisedBy == c.ID {
			m = e
		}
	}
	if m == nil || !body.consumed || m.HP != m.MaxHP*.7 || m.State != p.Emerging {
		t.Fatal("missing minion")
	}
	m.State = "move"
	w.damageEnemy(m, 500, h.ID)
	if next, _ := w.graveTarget(c, h); next != nil {
		t.Fatal("raised twice")
	}
	w, h, c, _ = graveFight(t)
	w.Tick = c.ImpactTick
	w.resolveDarkCasts()
	w.damageEnemy(c, 500, h.ID)
	for _, e := range w.Enemies {
		if e.raisedBy == c.ID && !e.Dead {
			t.Fatal("orphan")
		}
	}
}
func TestNecromancerInterruptDrainBlastShield(t *testing.T) {
	w, h, c, body := graveFight(t)
	w.Tick = c.ImpactTick
	w.damageEnemy(c, 1, h.ID)
	if c.ImpactTick == 0 {
		t.Fatal("chip damage interrupted the cast")
	}
	w.damageEnemy(c, config.DarkInterrupt-1, h.ID)
	w.resolveDarkCasts()
	if body.consumed || c.ImpactTick != 0 {
		t.Fatal("late interrupt")
	}
	c.HP = 94
	c.SwarmReadyTick = 0
	w.updateEnemies(config.FixedDelta)
	if c.State != p.LifeDrain {
		t.Fatal(c.State)
	}
	w.Tick = c.nextDrain
	hp := h.Resources.HP
	w.resolveDarkCasts()
	if c.HP != 94+config.DrainDamage || h.Resources.HP != hp-config.DrainDamage {
		t.Fatal(c.HP, h.Resources)
	}
	w.damageEnemy(c, config.DarkInterrupt, h.ID)
	if c.ImpactTick != 0 {
		t.Fatal("drain not interrupted")
	}
	w.damageEnemy(c, 35, h.ID)
	if c.boneShield != config.BoneShieldHP {
		t.Fatal(c.boneShield)
	}
	w.damageEnemy(c, config.BoneShieldHP+4, h.ID)
	if c.HP != 43 || c.boneShield != 0 {
		t.Fatal(c.HP, c.boneShield)
	}
	h.Position = body.Position
	c.HealCooldown = 0
	c.SwarmReadyTick = 0
	w.updateEnemies(config.FixedDelta)
	if c.State != p.CorpseBlast || c.ImpactTick-w.Tick != config.BlastTicks {
		t.Fatal(c.State)
	}
	hp = h.Resources.HP
	w.Tick = c.ImpactTick
	w.resolveDarkCasts()
	if !body.consumed || h.Resources.HP != hp-config.CorpseBlastDamage {
		t.Fatal(body.consumed, h.Resources)
	}
}
func TestMimicChoiceAndRescue(t *testing.T) {
	w, h, r := expeditionFight(t, "mimic")
	if w.lure == nil || w.inCombat() {
		t.Fatal("not optional")
	}
	h.Position = w.lure.Position.Add(p.Vec2{Y: 1.35})
	if err := w.AddPlayer(2, "Tank", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionInspect, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	e := w.mimic
	if e == nil || w.lure != nil || !w.inCombat() {
		t.Fatal("did not wake")
	}
	w.Tick = e.ImpactTick
	w.resolveDarkCasts()
	if e.captive != h || !w.incapacitated(h) {
		t.Fatal("no bite", e.State)
	}
	w.damageEnemy(e, config.MimicReleaseDamage, 2)
	if w.incapacitated(h) || e.captive != nil {
		t.Fatal("rescue")
	}
	w.damageEnemy(e, 999, 2)
	w.checkCombatEnd()
	w.checkCombatEnd()
	if len(w.chests) != 1 || r.State != d.RoomCleared || w.totals.Rooms != 0 || w.inCombat() {
		t.Fatal("duplicate reward")
	}
	for _, q := range w.Players {
		if q.Relics.Shards != 2 || len(q.pending) != 1 || q.pending[0].Rank != 2 {
			t.Fatal(q.pending, q.Relics.Shards)
		}
	}
	if err := w.awakenMimic(h, false); err == nil {
		t.Fatal("second wake")
	}
}
func TestMimicAttackFirst(t *testing.T) {
	w, h, _ := expeditionFight(t, "mimic")
	h.Position = w.lure.Position.Add(p.Vec2{Y: 3})
	h.Aim = p.Vec2{Y: -1}
	if err := w.attack(h); err != nil {
		t.Fatal(err)
	}
	if w.mimic == nil || w.mimic.State != "stunned" {
		t.Fatal("first strike")
	}
}
func TestExpeditionStatsEffectiveAndReconnect(t *testing.T) {
	w, h, r := expeditionFight(t, "warrior")
	var e *Enemy
	for _, a := range w.Enemies {
		e = a
	}
	e.HP = 5
	w.skillDamage(e, 123, h.ID, p.PowerShot)
	w.skillDamage(e, 123, h.ID, p.PowerShot)
	w.damagePlayer(h, 7)
	w.healSpell(h, h, 47)
	w.healSpell(h, h, 47)
	if w.Snapshot().Stats != nil {
		t.Fatal("early stats")
	}
	w.checkCombatEnd()
	if r.State != d.RoomCleared {
		t.Fatal("uncleared")
	}
	w.RemovePlayer(1)
	if err := w.AddPlayer(3, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	w.Defeat = true
	w.Time = 39
	a := w.Snapshot()
	w.Step(config.FixedDelta)
	b := w.Snapshot()
	if a.Stats == nil || len(a.Stats.Heroes) != 1 || a.Stats.Rooms != 1 || b.Stats.Seconds != 39 {
		t.Fatal(a.Stats)
	}
	s := a.Stats.Heroes[0]
	if s.ID != 3 || s.Damage != 5 || s.Taken != 7 || s.Healing != 7 || s.Kills != 1 || s.Skills[p.PowerShot].Damage != 5 {
		t.Fatal(s)
	}
	delete(s.Skills, p.PowerShot)
	if b.Stats.Heroes[0].Skills[p.PowerShot].Damage != 5 {
		t.Fatal("snapshot alias")
	}
}

func TestExpeditionBonusAndWire(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	w.Time = 60
	w.Tick = 60 * p.TickRate
	h.credit(p.BasicAttack, p.SkillStats{Casts: 2})
	w.StartRunStats()
	if h.stats.Casts != 0 {
		t.Fatal("lobby counted")
	}
	var room *d.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Mimic {
			room = r
			break
		}
	}
	if room == nil {
		t.Fatal("no mimic on seed 15")
	}
	t.Log("seed 15, bonus chest", room.ID)
	h.Position = room.Bounds.Center()
	h.RoomID = room.ID
	w.updateRoomActivation()
	if !w.inCombat() {
		t.Fatal("missing main fight")
	}
	for _, e := range w.Enemies {
		w.damageEnemy(e, 1000, h.ID)
	}
	w.checkCombatEnd()
	if w.inCombat() || w.lure == nil || len(w.chests) != 0 || w.totals.Rooms != 1 {
		t.Fatal("missing lure")
	}
	h.Position = w.lure.Position.Add(p.Vec2{Y: 1})
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionInspect, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 18; i++ {
		w.Step(config.FixedDelta)
	}
	if w.mimic.captive != h {
		t.Fatal(w.mimic.State, h.Resources.HP)
	}
	for i := 0; i < 64; i++ {
		w.Step(config.FixedDelta)
	}
	if w.mimic.captive != nil || w.incapacitated(h) {
		t.Fatal("trapped solo")
	}
	w.damageEnemy(w.mimic, 1000, h.ID)
	w.Step(config.FixedDelta)
	if len(w.chests) != 1 || w.inCombat() || w.totals.Rooms != 1 {
		t.Fatal("bonus chest", w.totals)
	}
	h.Position = w.chests[0].Position
	drop, token := w.nearbyDrop(h)
	if drop.Rank != 2 || token == 0 {
		t.Fatal(drop, token)
	}
	action := p.Action{Kind: p.ActionClaim, Sequence: 2, OfferToken: token, RelicRevision: h.Relics.Revision, Chest: room.ID, Choice: 0}
	if err = w.ApplyAction(h.ID, action); err != nil {
		t.Fatal(err)
	}
	action.Sequence++
	if err = w.ApplyAction(h.ID, action); err == nil {
		t.Fatal("repeated claim")
	}
	if h.stats.Relics != 1 || h.stats.Mimics != 1 || h.Relics.Shards != 2 {
		t.Fatal(h.stats)
	}
	w.damagePlayer(h, 1000)
	w.Step(config.FixedDelta)
	s := w.Snapshot()
	s.RunID = 912
	if !s.Defeat || s.Stats == nil || s.Stats.Seconds != 2 {
		t.Fatal("defeat time", s.Stats)
	}
	packets, err := p.EncodeSnapshotPackets(s)
	if err != nil {
		t.Fatal(err)
	}
	var recv *p.Snapshot
	var a p.SnapshotAssembler
	for _, b := range packets {
		packet, err := p.DecodeDatagram(b)
		if err != nil {
			t.Fatal(err)
		}
		if packet.Snapshot != nil {
			recv = packet.Snapshot
		} else if packet.Fragment != nil {
			recv, _, err = a.Push(*packet.Fragment)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if recv == nil || recv.RunID != s.RunID || recv.Stats == nil || len(recv.Stats.Heroes) != 1 {
		t.Fatal("stats lost")
	}
	v := recv.Stats.Heroes[0]
	if v.Deaths != 1 || v.Mimics != 1 || v.Relics != 1 || v.Skills[p.BasicAttack].Damage != v.Damage {
		t.Fatal(v)
	}
}

func TestExpeditionShieldAndGhostCredit(t *testing.T) {
	w, h, r := expeditionFight(t, "warrior")
	if err := w.AddPlayer(2, "Tank", p.Guardian); err != nil {
		t.Fatal(err)
	}
	tank := w.Players[2]
	tank.RoomID = h.RoomID
	tank.Position = h.Position.Add(p.Vec2{X: 1})
	w.applySkill(tank, p.Aegis, p.Vec2{Y: 1}, tank.Position)
	w.damagePlayer(h, 10)
	if tank.stats.Blocked != 6 || h.stats.Taken != 4 {
		t.Fatal(tank.stats, h.stats)
	}
	g := &Player{ID: 91, Owner: h.ID}
	w.Ghosts[g.ID] = g
	foe := w.spawnEnemy(r, d.Spawn{Kind: p.SkeletonWarrior, Position: r.Bounds.Center().Add(p.Vec2{X: 4})})
	start := foe.Position.Add(p.Vec2{Y: -1})
	w.spawnProjectile(p.Arrow, g.ID, false, start, p.Vec2{Y: 1}, 15, 10, .15, 2)
	delete(w.Ghosts, g.ID)
	for i := 0; i < 4; i++ {
		w.updateProjectiles(config.FixedDelta)
	}
	if h.stats.Skills[p.Hunters].Damage != 10 {
		t.Fatal(h.stats)
	}
}
