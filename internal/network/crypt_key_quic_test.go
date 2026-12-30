package network

import (
	"context"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

func keyDoorSnapshot(t *testing.T, s p.Snapshot, id string) p.DoorState {
	t.Helper()
	for _, d := range s.Doors {
		if d.ID == id {
			return d
		}
	}
	t.Fatal("missing crypt door from wire", id)
	return p.DoorState{}
}

// A legal separated position in the actual 24m arena; no overlap with
// the final attack's corpse or the automatic pickup radius.
func keyFarPosition(t *testing.T, w *simulation.World, room *dungeon.Room, from p.Vec2) p.Vec2 {
	t.Helper()
	best, gap := room.Bounds.Center(), float32(-1)
	for _, offset := range []p.Vec2{{X: 8, Y: 8}, {X: -8, Y: -8}, {X: 8, Y: -8}, {X: -8, Y: 8}, {X: 8}, {X: -8}, {Y: 8}, {Y: -8}} {
		v := room.Bounds.Center().Add(offset)
		if d := v.Distance(from); d > gap && w.Dungeon.CanOccupy(v, config.PlayerRadius) && w.Dungeon.FindRoom(v) == room.ID {
			best, gap = v, d
		}
	}
	if gap < config.CryptKeyPickupRadius+2 {
		t.Fatal("no separated key fixture position", from, gap)
	}
	return best
}

func newKeyMazeQA(t *testing.T, classes ...p.ClassID) *spearQAClock {
	t.Helper()
	q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", 2)}
	q.s.UseMaze(false)
	if err := q.s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.s.Close)
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go q.s.acceptLoop(q.ctx)
	for _, class := range classes {
		q.clients = append(q.clients, q.connect(class))
	}
	q.room = q.s.membership[q.clients[0].PlayerID()]
	if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	q.pump(func() bool { return q.room.started })
	q.w = q.room.world
	finishOpeningOnStoppedClock(t, q.w)
	for _, h := range q.w.Players {
		h.InvulnerableUntil = q.w.Time + 600
	}
	return q
}
func keyCampaignRooms(t *testing.T, w *simulation.World) (mini, final, approach *dungeon.Room, gate *dungeon.Door) {
	t.Helper()
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleMiniboss {
			mini = r
		}
		if r.Role == dungeon.RoleFinal {
			final = r
		}
	}
	if mini == nil || final == nil || len(w.Dungeon.Neighbors(final.ID)) != 1 {
		t.Fatal("missing distinct key source or final entrance")
	}
	e := w.Dungeon.Neighbors(final.ID)[0]
	return mini, final, w.Dungeon.Room(e.To), w.Dungeon.Doors[e.Exit]
}
func beginKeyMorgrave(t *testing.T, q *spearQAClock, r *dungeon.Room) *simulation.Enemy {
	t.Helper()
	q.arena = r
	markBossApproachFixture(t, q.w, r)
	q.move(q.player(0), r.Bounds.Center())
	q.w.Step(config.FixedDelta)
	k := q.w.Snapshot().King
	if k == nil {
		t.Fatal("failed actual Morgrave spawn")
	}
	return q.w.Enemies[k.ID]
}
func killKeyMorgraveWithInput(t *testing.T, q *spearQAClock, boss *simulation.Enemy) p.CryptKeyState {
	t.Helper()
	w := q.w
	for range 600 {
		k := w.Snapshot().King
		if k != nil && k.Action == p.Recover && k.End >= w.Tick+15 {
			break
		}
		w.Step(config.FixedDelta)
	}
	if k := w.Snapshot().King; k == nil || k.Action != p.Recover || k.End < w.Tick+15 {
		t.Fatal("no stationary legitimate Morgrave finishing window", k)
	}
	for _, h := range w.Players {
		q.move(h, keyFarPosition(t, w, q.arena, boss.Position))
		h.Input.Move = p.Vec2{}
	}
	aim := heroAttackPosition(t, q, 0, boss, 4)
	q.input(0, p.Vec2{}, aim)
	w.Step(config.FixedDelta)
	boss.HP = 1
	q.action(0, p.Action{Kind: p.ActionAttack})
	for range 35 {
		if boss.Dead && q.arena.State == dungeon.RoomCleared {
			break
		}
		w.Step(config.FixedDelta)
	}
	s := w.Snapshot()
	if !boss.Dead || s.King != nil || s.Victory || s.Defeat || s.CryptKey == nil || s.CryptKey.Collected || s.CryptKey.RoomID != q.arena.ID || s.CryptKey.DropTick == 0 || s.CryptKey.CollectTick != 0 {
		t.Fatal("real Ranger hit did not produce visible drop", boss.Dead, s.CryptKey)
	}
	if !w.Dungeon.CanOccupy(s.CryptKey.Position, config.PlayerRadius) || w.Dungeon.FindRoom(s.CryptKey.Position) != q.arena.ID {
		t.Fatal("unreachable key floor", s.CryptKey)
	}
	return *s.CryptKey
}
func checkKeyWire(t *testing.T, q *spearQAClock, expected *p.CryptKeyState, gate *dungeon.Door, locked, closed bool) {
	t.Helper()
	v := q.room.snapshot()
	q.broadcast(v, func(n p.Snapshot) {
		if expected == nil && n.CryptKey != nil || expected != nil && (n.CryptKey == nil || *n.CryptKey != *expected) {
			t.Fatal("party key data changed over actual QUIC", n.CryptKey, expected)
		}
		d := keyDoorSnapshot(t, n, gate.ID)
		if d.KeyLocked != locked || d.Closed != closed {
			t.Fatal("wrong replicated independent gate locks", d, locked, closed)
		}
	})
}
func readKeyEvent(t *testing.T, c *Client, text string, picker p.EntityID) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case e := <-c.Events():
			if e.Kind == p.EventInfo && e.Text == text {
				if e.PlayerID != picker {
					t.Fatal("incorrect shared key event identity", e, picker)
				}
				return
			}
		case err := <-c.Errors():
			t.Fatal(err)
		case <-timer.C:
			t.Fatal("missing reliable key event", text)
		}
	}
}

func killKeyHero(t *testing.T, q *spearQAClock, i int) {
	t.Helper()
	h := q.player(i)
	h.InvulnerableUntil = 0
	q.w.Projectiles[999991] = &simulation.Projectile{ID: 999991, OwnerID: 999990, Kind: p.Bolt, Hostile: true, Position: h.Position, Life: 1, Damage: h.Resources.HP + 1000, Radius: .1}
	q.w.Step(config.FixedDelta)
	if !h.Dead {
		t.Fatal("expected actual heroic death", i, h.Resources)
	}
}

// Reverse order from TestMazeQUIC: acquire Morgrave's shared key FIRST,
// while the Lich approach is not cleared. Test true motion/lock, a drop
// surviving disconnect, a corpse failing to pick it up, one living peer
// walking into it, collector death/reconnect, and correct gate unlock.
func TestCryptKeyMandatoryCampaignQUIC(t *testing.T) {
	q := newKeyMazeQA(t, p.Ranger, p.Guardian, p.Cleric)
	w := q.w
	mini, final, approach, gate := keyCampaignRooms(t, w)
	if !gate.KeySealed() || !gate.Blocked() || w.Dungeon.CampaignBossReady(final) || w.Snapshot().CryptKey != nil {
		t.Fatal("new main run already owned key")
	}
	// Undiscovered wire does not identify which sealed door is the Lich.
	checkKeyWire(t, q, nil, gate, false, true)
	// Seed 2 has distinct actual combat predecessors for the two arenas.
	// Keep the Lich approach completely undiscovered here; the full route
	// test covers the opposite order and its discovered lock indicator.
	if approach.Role != dungeon.RoleCombat || approach.Visited || approach.State != dungeon.RoomIdle {
		t.Fatal("invalid independent approach fixture", approach)
	}
	boss := beginKeyMorgrave(t, q, mini)
	key := killKeyMorgraveWithInput(t, q, boss)
	q.s.broadcastEvents(q.room)
	checkKeyWire(t, q, &key, gate, false, true)
	for _, c := range q.clients {
		readKeyEvent(t, c, "Morgrave dropped the crypt key.", 0)
	}
	// Disconnect/rejoin without walking into the drop. Original identity,
	// the drop's tick/position, and the still-sealed gate stay unchanged.
	resumed := q.rejoin(1, q.room.snapshot())
	if resumed.CryptKey == nil || *resumed.CryptKey != key {
		t.Fatal("drop reset on reconnect", resumed.CryptKey)
	}
	// Keep the guardian and ranger separated; kill the third player away
	// from the key and place that corpse precisely at the drop. No pickup.
	q.move(q.player(0), keyFarPosition(t, w, mini, key.Position))
	// Different corners avoid projectile contacts on the wrong hero.
	q.move(q.player(2), mini.Bounds.Center().Add(p.Vec2{Y: -5}))
	q.move(q.player(1), keyFarPosition(t, w, mini, q.player(2).Position))
	if q.player(1).Position.Distance(key.Position) < 2 {
		t.Fatal("guardian too close to key")
	}
	killKeyHero(t, q, 2)
	q.move(q.player(2), key.Position)
	for range 120 {
		w.Step(config.FixedDelta)
	}
	if s := w.Snapshot(); s.Defeat || s.CryptKey == nil || *s.CryptKey != key {
		t.Fatal("corpse/time altered uncollected key", s.CryptKey)
	}
	checkKeyWire(t, q, &key, gate, false, true)
	// Real client input crosses the pickup radius from outside. No direct
	// collection call, no inventory action; an actual server-moved hero.
	var start, dir p.Vec2
	for _, d := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		pos := key.Position.Sub(d.Mul(2.5))
		if w.Dungeon.CanOccupy(pos, config.PlayerRadius) && w.Dungeon.GroundReach(mini.ID, pos, d, 2.5) >= 2.49 {
			start, dir = pos, d
			break
		}
	}
	if dir == (p.Vec2{}) {
		t.Fatal("no legal path to key")
	}
	q.move(q.player(1), start)
	q.input(1, dir, dir)
	for i := 0; i < 60 && !w.Snapshot().CryptKey.Collected; i++ {
		if i > 0 && i%5 == 0 {
			q.input(1, dir, dir)
		}
		w.Step(config.FixedDelta)
	}
	q.input(1, p.Vec2{}, dir)
	got := w.Snapshot().CryptKey
	if got == nil || !got.Collected || got.DropTick != key.DropTick || got.Position != key.Position || got.CollectTick <= key.DropTick || q.player(1).Position.Distance(start) < 1 {
		t.Fatal("real walking did not collect drop", got, q.player(1).Position, start)
	}
	collected := *got
	if !gate.KeySealed() || !gate.Blocked() || w.Dungeon.CampaignBossReady(final) || approach.Visited || approach.State != dungeon.RoomIdle {
		t.Fatal("key bypassed uncleared approach", gate.KeySealed(), gate.Blocked(), approach.Visited, approach.State)
	}
	q.s.broadcastEvents(q.room)
	checkKeyWire(t, q, &collected, gate, false, true)
	for _, c := range q.clients {
		readKeyEvent(t, c, "The party obtained the crypt key.", q.player(1).ID)
	}
	// Kill the real collector with the host surviving; key entitlement
	// stays with the run, not the carrier, and original identity rejoin
	// receives the exact same collected state.
	q.move(q.player(1), mini.Bounds.Center().Add(p.Vec2{X: -5}))
	killKeyHero(t, q, 1)
	if w.Defeat || *w.Snapshot().CryptKey != collected {
		t.Fatal("collector death revoked party key")
	}
	after := q.rejoin(1, q.room.snapshot())
	if !q.player(1).Dead || after.CryptKey == nil || *after.CryptKey != collected {
		t.Fatal("dead collector reconnect reset key")
	}
	// Even an illegal stale position beyond the still locked threshold
	// must not start the Lich before the preceding room has been cleared.
	q.player(0).Position = final.Bounds.Center()
	w.Step(config.FixedDelta)
	if w.Snapshot().Lich != nil || final.Visited {
		t.Fatal("key skipped final predecessor")
	}
	// Visit and clear that actual encounter (shorten its grind only).
	q.player(0).Position = approach.Bounds.Center()
	w.Step(config.FixedDelta)
	for i := 0; i < 400 && approach.State == dungeon.RoomActive; i++ {
		for _, e := range w.Enemies {
			if e.RoomID == approach.ID {
				e.Dead, e.HP = true, 0
			}
		}
		w.Step(config.FixedDelta)
	}
	if !approach.Visited || approach.State != dungeon.RoomCleared || !gate.Blocked() || w.Dungeon.CampaignBossReady(final) || *w.Snapshot().CryptKey != collected {
		t.Fatal("approach clear must preserve key lock", approach.State, gate.Blocked())
	}
	checkKeyWire(t, q, &collected, gate, true, true)
	// Actual player walking through the unlocked threshold starts the
	// Lich, rather than a synthetic gate state or direct arena assignment.
	h := q.player(0)
	h.Position = gate.Position.Sub(gate.Inward.Mul(1.3))
	q.action(0, p.Action{Kind: p.ActionOpenCrypt})
	w.Step(config.FixedDelta)
	checkKeyWire(t, q, &collected, gate, false, false)
	h.Input.Move = p.Vec2{}
	q.input(0, gate.Inward, gate.Inward)
	for i := 0; i < 50 && w.Snapshot().Lich == nil; i++ {
		if i > 0 && i%5 == 0 {
			q.input(0, gate.Inward, gate.Inward)
		}
		w.Step(config.FixedDelta)
	}
	if s := w.Snapshot(); s.Lich == nil || !final.Visited || s.CryptKey == nil || *s.CryptKey != collected || s.Victory || s.Defeat {
		t.Fatal("unlocked door did not permit real final entry", s.Lich, s.CryptKey)
	}
	checkKeyWire(t, q, &collected, gate, false, true) // battle lock, not the key
	q.s.broadcastEvents(q.room)
	for _, c := range q.clients {
		timer := time.NewTimer(60 * time.Millisecond)
	check:
		for {
			select {
			case e := <-c.Events():
				if e.Text == "Morgrave dropped the crypt key." || e.Text == "The party obtained the crypt key." {
					t.Fatal("duplicate key event on later tick/reconnect", e)
				}
			case <-timer.C:
				break check
			}
		}
	}
}

func TestCryptKeyAbsentOnOtherRoomAndWipeQUIC(t *testing.T) {
	q := newKeyMazeQA(t, p.Ranger, p.Guardian)
	w := q.w
	mini, _, _, gate := keyCampaignRooms(t, w)
	// Clear one unrelated normal room via the actual room progression.
	var ordinary *dungeon.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleCombat && len(r.Spawns) > 0 {
			ordinary = r
			break
		}
	}
	if ordinary == nil {
		t.Fatal("missing normal combat")
	}
	q.arena = ordinary
	q.move(q.player(0), ordinary.Bounds.Center())
	w.Step(config.FixedDelta)
	for i := 0; i < 400 && ordinary.State == dungeon.RoomActive; i++ {
		for _, e := range w.Enemies {
			if e.RoomID == ordinary.ID {
				e.Dead, e.HP = true, 0
			}
		}
		w.Step(config.FixedDelta)
	}
	if ordinary.State != dungeon.RoomCleared || w.Snapshot().CryptKey != nil {
		t.Fatal("ordinary clear fabricated key", ordinary.State, w.Snapshot().CryptKey)
	}
	boss := beginKeyMorgrave(t, q, mini)
	q.move(q.player(0), mini.Bounds.Center().Add(p.Vec2{X: 7}))
	q.move(q.player(1), mini.Bounds.Center().Add(p.Vec2{X: -7}))
	killKeyHero(t, q, 1)
	killKeyHero(t, q, 0)
	if s := w.Snapshot(); !s.Defeat || s.Victory || s.CryptKey != nil || boss.Dead || !gate.KeySealed() {
		t.Fatal("wipe manufactured key or unlocked final", s.Defeat, s.Victory, s.CryptKey, boss.Dead)
	}
	checkKeyWire(t, q, nil, gate, w.Dungeon.VisibleKeySeal(gate), true)
}

func TestCryptKeyNotRequiredOrAwardedInTrainingQUIC(t *testing.T) {
	q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", p.TrainingSeed)}
	q.s.UseMaze(false)
	if err := q.s.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.s.Close)
	var cancel context.CancelFunc
	q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	go q.s.acceptLoop(q.ctx)
	q.clients = []*Client{q.connect(p.Ranger)}
	q.room = q.s.membership[q.clients[0].PlayerID()]
	if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	q.pump(func() bool { return q.room.started })
	q.w = q.room.world
	w := q.w
	if q.room.meta.Mode != "training" || w.Dungeon.CampaignCryptKeyRequired() {
		t.Fatal("training incorrectly requires crypt key")
	}
	q.arena = w.Dungeon.Room("king")
	q.move(q.player(0), q.arena.Bounds.Center())
	w.Step(config.FixedDelta)
	k := w.Snapshot().King
	if k == nil {
		t.Fatal("missing training Morgrave")
	}
	boss := w.Enemies[k.ID]
	w.Projectiles[999989] = &simulation.Projectile{ID: 999989, Kind: p.Arrow, OwnerID: q.player(0).ID, Position: boss.Position, Damage: 99999, Radius: .1, Life: 1}
	w.Step(config.FixedDelta)
	if !boss.Dead || w.Snapshot().CryptKey != nil {
		t.Fatal("training Morgrave awarded campaign key", w.Snapshot().CryptKey)
	}
	// The ordinary training scene reset and Lich preset remain accessible
	// immediately without any item, including over actual QUIC input.
	q.action(0, p.Action{Kind: p.ActionTraining, Epoch: w.Snapshot().Training.Epoch, Command: "center"})
	q.action(0, p.Action{Kind: p.ActionTraining, Epoch: w.Snapshot().Training.Epoch, Command: "lich", Choice: 1})
	w.Step(config.FixedDelta)
	s := q.room.snapshot()
	if s.Lich == nil || s.CryptKey != nil || w.Dungeon.CampaignCryptKeyRequired() {
		t.Fatal("training Lich locked without key", s.Lich, s.CryptKey)
	}
	q.broadcast(s, func(v p.Snapshot) {
		if v.Lich == nil || v.CryptKey != nil {
			t.Fatal("training key leaked over network", v.CryptKey)
		}
		for _, gate := range v.Doors {
			if gate.KeyLocked {
				t.Fatal("training gate key-locked", gate)
			}
		}
	})
}
