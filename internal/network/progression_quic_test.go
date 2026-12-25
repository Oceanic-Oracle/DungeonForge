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

// The tests use a real final encounter (with the new authoritative intro),
// but fixture entry and boss HP shorten the entire campaign. All completion
// evidence follows the actual action, weapon hit, room-clear and victory
// pipeline, not a forged Victory snapshot or an arbitrary bonus.
func waitLichStationary(t *testing.T, q *spearQAClock, boss *simulation.Enemy) {
	t.Helper()
	for range 600 {
		l := q.w.Snapshot().Lich
		if l != nil && q.w.Tick >= l.IntroEnd && !l.Immune && !boss.Dead &&
			(l.Action == p.LichVolley || l.Action == p.LichGrasp || l.Action == p.LichCurse || l.Action == p.LichReap || l.Action == p.LichIdle) && l.End >= q.w.Tick+12 {
			return
		}
		q.w.Step(config.FixedDelta)
	}
	t.Fatal("no real targetable stationary Lich contact")
}
func heroAttackPosition(t *testing.T, q *spearQAClock, i int, boss *simulation.Enemy, distance float32) p.Vec2 {
	t.Helper()
	hero := q.player(i)
	for _, dir := range []p.Vec2{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
		pos := boss.Position.Sub(dir.Mul(distance))
		if q.w.Dungeon.CanOccupy(pos, config.PlayerRadius) && q.w.Dungeon.FindRoom(pos) == q.arena.ID && q.w.Dungeon.LineClear(pos, boss.Position) {
			q.move(hero, pos)
			aim := dir
			if hero.Class != p.Guardian {
				side := float32(config.BowSide)
				if hero.Class == p.Cleric {
					side = config.StaffSide
				}
				aim = boss.Position.Sub(pos.Add(dir.Perp().Mul(-side))).Normalize()
			}
			return aim
		}
	}
	t.Fatal("no legitimate finishing attack position")
	return p.Vec2{}
}
func finishProgressionLich(t *testing.T, q *spearQAClock, i int, boss *simulation.Enemy) {
	t.Helper()
	waitLichStationary(t, q, boss)
	hero := q.player(i)
	aim := heroAttackPosition(t, q, i, boss, 2)
	boss.HP = 1
	// Reset no resource or attack cooldown; use the actual starter strike.
	epoch := q.w.Snapshot().Training.Epoch
	if epoch == 0 {
		q.input(i, p.Vec2{}, aim)
		w := q.w
		w.Step(config.FixedDelta) // ordinary aim application on the next authoritative tick
	} else {
		hero.Aim = aim
		hero.Input.Aim = aim
		hero.Input.Move = p.Vec2{}
	}
	q.action(i, p.Action{Kind: p.ActionAttack, Epoch: epoch})
	for range 35 {
		if boss.Dead && q.w.Victory {
			break
		}
		q.w.Step(config.FixedDelta)
	}
	if !boss.Dead || !q.w.Victory || q.w.Defeat {
		t.Fatal("actual class finisher failed", hero.Class, boss.HP, boss.Position, hero.Position)
	}
}
func readProgressionVictory(t *testing.T, c *Client, expected bool) (p.Event, bool) {
	t.Helper()
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	var completion p.Event
	victory := false
	for !victory || (expected && completion.Kind == "") {
		select {
		case e := <-c.Events():
			if e.Kind == p.EventVictory {
				victory = true
			}
			if e.Kind == p.EventClassCompleted {
				completion = e
			}
		case err := <-c.Errors():
			t.Fatal(err)
		case <-timeout.C:
			t.Fatal("missing reliable victory/completion", victory, expected, completion)
		}
	}
	if !expected {
		if completion.Kind != "" {
			t.Fatal("unexpected personal completion before victory", completion)
		}
		// Both event types use the same reliable stream and the victory is
		// published first. A spectator must not receive a later personal stamp.
		until := time.NewTimer(90 * time.Millisecond)
		defer until.Stop()
		for {
			select {
			case e := <-c.Events():
				if e.Kind == p.EventClassCompleted {
					t.Fatal("spectator got class completion", e)
				}
			case <-until.C:
				return p.Event{}, false
			}
		}
	}
	if completion.CompletedClass != c.Run.Class || completion.RunID != c.Run.RunID || completion.PlayerID != c.PlayerID() || completion.TargetID != c.PlayerID() {
		t.Fatal("wrong personal completion event", completion, c.Run)
	}
	return completion, true
}
func snapshotCompletion(t *testing.T, q *spearQAClock, i int, expected bool) p.Snapshot {
	t.Helper()
	c := q.clients[i]
	s := waitSnapshot(t, c, func(n p.Snapshot) bool { return n.RunID == c.Run.RunID && n.Victory })
	if s.Defeat {
		t.Fatal("victory/defeat simultaneously")
	}
	completion, ok := config.CompletionFromSnapshot(c.Run, s)
	if ok != expected || expected && completion.Class != c.Run.Class || !expected && s.CompletedClass != "" {
		t.Fatal("wrong personalized victory snapshot", s.CompletedClass, c.Run, expected)
	}
	return s
}

// Finished lobbies are intentionally omitted from the public discovery list.
// The actual client's reconnect path enters its saved lobby ID explicitly.
func reconnectFinished(t *testing.T, q *spearQAClock, i int, name string, class p.ClassID) p.Snapshot {
	t.Helper()
	old := q.clients[i].PlayerID()
	if q.w.Players[old] != nil {
		q.clients[i].Close()
		q.pump(func() bool { return q.w.Players[old] == nil })
	}
	type result struct {
		client *Client
		err    error
	}
	ready := make(chan result, 1)
	go func() {
		l, err := Dial(q.ctx, q.s.Addr())
		if err != nil {
			ready <- result{err: err}
			return
		}
		if _, err = l.Request(q.ctx, p.MessageEnter, name, p.LobbyInfo{ID: q.room.id}, ""); err != nil {
			l.Close()
			ready <- result{err: err}
			return
		}
		c, err := l.Join(q.ctx, name, class)
		if err != nil {
			l.Close()
		}
		ready <- result{client: c, err: err}
	}()
	q.pump(func() bool {
		select {
		case r := <-ready:
			if r.err != nil {
				t.Fatal(r.err)
			}
			q.clients[i] = r.client
			return true
		default:
			return false
		}
	})
	t.Cleanup(q.clients[i].Close)
	if q.clients[i].PlayerID() == old || q.clients[i].Run.RunID != q.room.meta.RunID {
		t.Fatal("did not return to same finished campaign")
	}
	return waitSnapshot(t, q.clients[i], func(v p.Snapshot) bool { return v.Victory && v.RunID == q.room.meta.RunID })
}

func TestMainMazeActualClassProgressionQUIC(t *testing.T) {
	dir := config.ProgressionPath(t.TempDir() + "/client.json")
	q, boss := lichCueQA(t, p.Guardian, p.Ranger, p.Cleric)
	w := q.w
	g := q.player(0)
	// A real discovered attack skill and productive combat action before the
	// guardian falls. The cleric merely joins this fight, and never acts.
	waitLichStationary(t, q, boss)
	g.Skills[p.SlotQ] = p.Cleave
	aim := heroAttackPosition(t, q, 0, boss, 2.1)
	q.input(0, p.Vec2{}, aim)
	hp := boss.HP
	q.action(0, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: boss.Position})
	if boss.HP >= hp {
		t.Fatal("guardian didn't genuinely participate", hp, boss.HP)
	}
	for i := range q.clients {
		if w.CompletedClass(q.player(i).ID) != "" {
			t.Fatal("pre-victory credit")
		}
	}
	// A real hostile collision kills this co-op contributor. The party still
	// has a living fighter, so their later shared victory can be credited.
	q.move(g, q.arena.Bounds.Center().Add(p.Vec2{X: -8}))
	g.InvulnerableUntil = 0
	w.Projectiles[999991] = &simulation.Projectile{ID: 999991, OwnerID: boss.ID, Kind: p.Bolt, Hostile: true, Position: g.Position, Damage: g.Resources.HP + 100, Radius: .1, Life: 1}
	w.Step(config.FixedDelta)
	if !g.Dead || w.Defeat || w.Victory {
		t.Fatal("test co-op death missing or premature terminal state", g.Dead, w.Defeat, w.Victory)
	}
	q.player(1).InvulnerableUntil, q.player(2).InvulnerableUntil = w.Time+600, w.Time+600
	finishProgressionLich(t, q, 1, boss)
	q.s.broadcastEvents(q.room)
	q.s.broadcastSnapshot(q.room)
	for i, c := range q.clients {
		expected := i != 2
		event, received := readProgressionVictory(t, c, expected)
		if received {
			completion, ok := config.CompletionFromEvent(c.Run, event)
			if !ok {
				t.Fatal("legitimate event rejected", event, c.Run)
			}
			if _, err := config.RecordCompletion(dir, completion); err != nil {
				t.Fatal(err)
			}
		}
		snapshot := snapshotCompletion(t, q, i, expected)
		if completion, ok := config.CompletionFromSnapshot(c.Run, snapshot); ok {
			if _, err := config.RecordCompletion(dir, completion); err != nil {
				t.Fatal(err)
			}
		}
	}
	local, err := config.LoadProgression(dir)
	if err != nil || local.Count() != 2 || local.TrainingUnlocked(0) || !local.Completed(p.Guardian) || !local.Completed(p.Ranger) || local.Completed(p.Cleric) {
		t.Fatal("co-op/mere-join progression wrong", local, err)
	}
	// Original dead and idle identities both reconnect to the finished party;
	// only the authoritative contributor's completion persists.
	old := q.clients[0].PlayerID()
	resumed := reconnectFinished(t, q, 0, g.Name, g.Class)
	if c, ok := config.CompletionFromSnapshot(q.clients[0].Run, resumed); !ok || c.Class != p.Guardian || q.clients[0].PlayerID() == old || !q.player(0).Dead {
		t.Fatal("finished run reconnect lost rightful dead contribution", resumed.CompletedClass)
	}
	idleHero := q.player(2)
	idle := reconnectFinished(t, q, 2, idleHero.Name, idleHero.Class)
	if _, ok := config.CompletionFromSnapshot(q.clients[2].Run, idle); ok || idle.CompletedClass != "" {
		t.Fatal("idle identity acquired completion by rejoin")
	}
	// New names cannot enter a completed campaign merely to collect a class.
	late, err := Dial(q.ctx, q.s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	lateReply := make(chan error, 1)
	go func() {
		_, e := late.Request(q.ctx, p.MessageEnter, "late player", p.LobbyInfo{ID: q.room.id}, "")
		lateReply <- e
	}()
	q.pump(func() bool {
		select {
		case e := <-lateReply:
			if e == nil {
				t.Fatal("late join admitted into completed run")
			}
			return true
		default:
			return false
		}
	})

	// Third actual class wins a separate main run. All three now unlock the
	// local profile after a cold read, even without the admin convenience.
	next, nextBoss := lichCueQA(t, p.Cleric)
	finishProgressionLich(t, next, 0, nextBoss)
	next.s.broadcastEvents(next.room)
	next.s.broadcastSnapshot(next.room)
	e, _ := readProgressionVictory(t, next.clients[0], true)
	c, ok := config.CompletionFromEvent(next.clients[0].Run, e)
	if !ok || c.Class != p.Cleric {
		t.Fatal(e, c, ok)
	}
	if _, err = config.RecordCompletion(dir, c); err != nil {
		t.Fatal(err)
	}
	snapshotCompletion(t, next, 0, true)
	restarted, err := config.LoadProgression(dir)
	if err != nil || restarted.Count() != 3 || !restarted.TrainingUnlocked(0) {
		t.Fatal("third genuine class did not unlock after reload", restarted, err)
	}
}

func TestCompletionWithDisconnectedFinalParticipantQUIC(t *testing.T) {
	q, boss := lichCueQA(t, p.Guardian, p.Ranger)
	w := q.w
	waitLichStationary(t, q, boss)
	ranger := q.player(1)
	aim := heroAttackPosition(t, q, 1, boss, 3)
	q.input(1, p.Vec2{}, aim)
	w.Step(config.FixedDelta)
	q.action(1, p.Action{Kind: p.ActionAttack})
	hp := boss.HP
	for range 30 {
		if boss.HP < hp {
			break
		}
		w.Step(config.FixedDelta)
	}
	if boss.HP >= hp {
		t.Fatal("disconnected hero never actually fought")
	}
	old := q.clients[1].PlayerID()
	q.clients[1].Close()
	q.pump(func() bool { return w.Players[old] == nil })
	finishProgressionLich(t, q, 0, boss)
	q.s.broadcastEvents(q.room)
	q.s.broadcastSnapshot(q.room)
	readProgressionVictory(t, q.clients[0], true)
	snapshotCompletion(t, q, 0, true)
	// The reliable event was lost with the old connection. Initial personal
	// snapshot of the same original participant retrieves the durable server
	// stamp, with the new transport identity and actual locked class.
	connected := reconnectFinished(t, q, 1, ranger.Name, ranger.Class)
	c, ok := config.CompletionFromSnapshot(q.clients[1].Run, connected)
	if !ok || c.Class != p.Ranger || connected.CompletedClass != p.Ranger || w.Players[q.clients[1].PlayerID()] != ranger {
		t.Fatal("brief disconnect erased real final contribution", connected.CompletedClass, c, ok)
	}
}

func TestCompletionExcludesTrainingAndStandardQUIC(t *testing.T) {
	for _, training := range []bool{false, true} {
		name := "legacy arena"
		if training {
			name = "training"
		}
		t.Run(name, func(t *testing.T) {
			seed := int64(15)
			if training {
				seed = p.TrainingSeed
			}
			q := &spearQAClock{t: t, s: NewServer("127.0.0.1:0", seed)}
			if training {
				q.s.UseMaze(false)
			} else {
				q.s.layout = dungeon.TrainingLayout(seed)
			}
			if err := q.s.Listen(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(q.s.Close)
			var cancel context.CancelFunc
			q.ctx, cancel = context.WithTimeout(context.Background(), 25*time.Second)
			t.Cleanup(cancel)
			go q.s.acceptLoop(q.ctx)
			q.clients = []*Client{q.connect(p.Guardian)}
			q.room = q.s.membership[q.clients[0].PlayerID()]
			if err := q.clients[0].SendAction(p.Action{Kind: p.ActionStart, Sequence: 1}); err != nil {
				t.Fatal(err)
			}
			q.pump(func() bool { return q.room.started })
			q.w = q.room.world
			q.arena = q.w.Dungeon.Room("lich")
			if training {
				q.action(0, p.Action{Kind: p.ActionTraining, Epoch: q.w.Snapshot().Training.Epoch, Command: "lich", Choice: 1})
			} else {
				q.player(0).Position = q.arena.Bounds.Center().Add(p.Vec2{Y: 6})
			}
			q.w.Step(config.FixedDelta)
			h := q.player(0)
			h.InvulnerableUntil = q.w.Time + 600
			l := q.w.Snapshot().Lich
			if l == nil {
				t.Fatal("no real non-main Lich")
			}
			boss := q.w.Enemies[l.ID]
			finishProgressionLich(t, q, 0, boss)
			q.s.broadcastEvents(q.room)
			q.s.broadcastSnapshot(q.room)
			readProgressionVictory(t, q.clients[0], false)
			snapshotCompletion(t, q, 0, false)
			if q.w.CompletedClass(h.ID) != "" {
				t.Fatal("training/test arena fabricated main completion")
			}
		})
	}
}

func TestLastParticipantCompletionReconnectQUIC(t *testing.T) {
	q, boss := lichCueQA(t, p.Cleric)
	hero := q.player(0)
	finishProgressionLich(t, q, 0, boss)
	if q.w.CompletedClass(hero.ID) != p.Cleric {
		t.Fatal("authoritative stamp missing before any network delivery")
	}
	// The only transport disconnects just after simulation victory, BEFORE
	// broadcasting either the reliable event or the first terminal snapshot.
	old := q.clients[0].PlayerID()
	q.clients[0].Close()
	q.pump(func() bool { return q.w.Players[old] == nil })
	if q.s.rooms[q.room.id] != q.room || len(q.room.members) != 0 || q.room.emptySince.IsZero() {
		t.Fatal("last disconnect destroyed recoverable completion", q.room.id)
	}
	// It stays private: no public listing even for the returning name, and
	// no unrelated identity may enter by guessing the old lobby ID.
	l, err := Dial(q.ctx, q.s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	type listResult struct {
		msg p.Message
		err error
	}
	listed := make(chan listResult, 1)
	go func() {
		m, e := l.Request(q.ctx, p.MessageList, hero.Name, p.LobbyInfo{}, "")
		listed <- listResult{m, e}
	}()
	q.pump(func() bool {
		select {
		case r := <-listed:
			if r.err != nil {
				t.Fatal(r.err)
			}
			for _, v := range r.msg.Lobbies {
				if v.ID == q.room.id {
					t.Fatal("finished lobby leaked into public list", v)
				}
			}
			return true
		default:
			return false
		}
	})
	entered := make(chan error, 1)
	go func() {
		_, e := l.Request(q.ctx, p.MessageEnter, "late outsider", p.LobbyInfo{ID: q.room.id}, "")
		entered <- e
	}()
	q.pump(func() bool {
		select {
		case e := <-entered:
			if e == nil {
				t.Fatal("unknown identity entered finished private lobby")
			}
			return true
		default:
			return false
		}
	})
	// Correct original class/name recovers via normal Ready acknowledgement.
	s := reconnectFinished(t, q, 0, hero.Name, hero.Class)
	c, ok := config.CompletionFromSnapshot(q.clients[0].Run, s)
	if !ok || c.Class != p.Cleric || q.w.Players[q.clients[0].PlayerID()] != hero {
		t.Fatal("solo completion lost on transport outage", s.CompletedClass, c, ok)
	}
	dir := config.ProgressionPath(t.TempDir() + "/client.json")
	for range 2 {
		if _, e := config.RecordCompletion(dir, c); e != nil {
			t.Fatal(e)
		}
	}
	pr, e := config.LoadProgression(dir)
	if e != nil || pr.Count() != 1 || !pr.Completed(p.Cleric) || pr.TrainingUnlocked(0) {
		t.Fatal("reconnected completion not persistent/idempotent", pr, e)
	}
}
