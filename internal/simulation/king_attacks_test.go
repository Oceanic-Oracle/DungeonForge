package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestKingTransformation(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Cleric, p.Ranger)
	k, a, b, c := w.king, w.Players[1], w.Players[2], w.Players[3]
	b.setCondition(p.ControlImmunity, p.ConditionTimer{Start: w.Tick, End: w.Tick + 90})
	w.damageEnemy(k.boss, k.boss.MaxHP*.51, 1)
	if k.Phase != 2 || k.Action != p.Roar || k.End-k.Start != config.KingRoarTicks {
		t.Fatal("no roar", k)
	}
	kingSteps(w, config.KingRoarTicks-1)
	if w.incapacitated(a) {
		t.Fatal("early roar")
	}
	c.Input.Move = p.Vec2{X: 1}
	if err := w.dash(c); err != nil {
		t.Fatal(err)
	}
	kingSteps(w, 1)
	impact := w.Tick
	if !w.incapacitated(a) || a.conditions[p.Stun] != (p.ConditionTimer{Source: k.ID, Start: impact, End: impact + config.KingStun}) || w.incapacitated(b) || w.incapacitated(c) {
		t.Fatal("room stun, immunity, dodge", a.conditions, b.conditions, c.conditions)
	}
	planted, hp := k.boss.Position, a.Resources.HP
	if k.Action != p.Recover || k.LastAction != p.Roar || k.Contact != impact || k.End-impact != config.KingRoarRecover {
		t.Fatal("missing scream hold", k)
	}
	kingSteps(w, config.KingStun-1)
	if !w.incapacitated(a) || k.Action != p.Recover || k.Pass != 0 || k.boss.Position != planted || a.Resources.HP != hp {
		t.Fatal("stun too short or contact during scream", k, a.conditions)
	}
	kingSteps(w, 1)
	if w.Tick != impact+config.KingStun || w.incapacitated(a) || !w.immune(a) || k.Action != p.Recover || k.End-w.Tick != 24 {
		t.Fatal("no exact escape window", k)
	}
	// Player actually regains movement before first attack; no contact
	// during the final 0.8 seconds while the boss picks up the sword.
	pos := a.Position
	a.Input.Move = w.Dungeon.Room(a.RoomID).Bounds.Center().Sub(pos).Normalize()
	a.InputAge = 0
	kingSteps(w, 1)
	if a.Position.Distance(pos) < .05 {
		t.Fatal("input not restored at stun deadline", a.Position, pos)
	}
	a.Input.Move = p.Vec2{}
	kingSteps(w, 22)
	if k.Action != p.Recover || k.Pass != 0 || k.boss.Position != planted || a.Resources.HP != hp {
		t.Fatal("attack before pickup completed", k)
	}
	kingSteps(w, 1)
	if k.Action != p.Pounce || k.Pass != 1 || k.Start != impact+config.KingRoarRecover || k.boss.Position != planted || a.Resources.HP != hp {
		t.Fatal("first dash launched before recovery or damaged at launch", k)
	}
	start := k.PhaseStart
	// Healing/low health cannot restart the roar or reintroduce a third phase.
	k.boss.HP = k.boss.MaxHP
	w.damageEnemy(k.boss, k.boss.MaxHP*.92, 1)
	for i := 0; i < 300; i++ {
		if k.PhaseStart != start || k.Phase != 2 || k.Action == p.Roar || k.Altar != 0 || k.Wave != nil {
			t.Fatal("reentered phase", k)
		}
		kingSteps(w, 1)
	}
}

func TestKingHew(t *testing.T) {
	for _, tc := range []struct {
		name     string
		offset   p.Vec2
		obstacle bool
		want     float32
	}{
		{"in front", p.Vec2{X: 4.7}, false, config.KingHewDamage},
		{"wide flank at 40 degrees", p.Vec2{X: 5, Y: 4.2}, false, config.KingHewDamage},
		{"outside fan", p.Vec2{X: 3, Y: 2.8}, false, 0},
		{"behind", p.Vec2{X: -1}, false, 0}, {"beyond radial end", p.Vec2{X: 8, Y: 4.7}, false, 0},
		{"wall placed after cue", p.Vec2{X: 4}, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := kingArena(t, p.Guardian)
			k, h := w.king, w.Players[1]
			o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
			k.boss.Position = o
			k.End = w.Tick
			h.Position = o.Add(p.Vec2{X: 4.5})
			w.kingApproach()
			if k.Action != p.KingHew || k.Direction != (p.Vec2{X: 1}) || k.Length != config.KingHewReach {
				t.Fatal("windup", k)
			}
			h.Position = o.Add(tc.offset)
			h.InvulnerableUntil = 0
			if tc.obstacle {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: 2}), Half: p.Vec2{X: .3, Y: 1}})
			}
			kingSteps(w, config.KingHewTicks-1)
			if h.Resources.HP != h.Resources.MaxHP || k.boss.Position != o || k.Direction != (p.Vec2{X: 1}) {
				t.Fatal("early impact or follow lock")
			}
			kingSteps(w, 1)
			if h.Resources.MaxHP-h.Resources.HP != tc.want || k.LastAction != p.KingHew || k.Contact != w.Tick {
				t.Fatal(h.Resources, k)
			}
		})
	}
}

func startTestHunt(t *testing.T, w *World) {
	t.Helper()
	k := w.king
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	h := w.Players[1]
	h.Position = o.Add(p.Vec2{X: 5})
	h.InvulnerableUntil = 0
	k.boss.TargetID = h.ID
	k.Phase = 2
	k.boss.HP = k.boss.MaxHP * .4
	k.set(p.Approach, w.Tick, 0)
	w.kingApproach()
	if k.Action != p.Pounce || k.Direction.X < .9 {
		t.Fatal("no hunt lock", k)
	}
}

func TestKingPounce(t *testing.T) {
	for _, mode := range []string{"hit", "sidestep", "past-end", "behind-start", "outside-end", "outside-start", "dash", "shield", "wall", "disconnect", "death"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, p.Guardian, p.Ranger)
			k, h := w.king, w.Players[1]
			startTestHunt(t, w)
			dir, origin := k.Direction, k.boss.Position
			h.Position = origin.Add(dir.Mul(5))
			if mode == "past-end" {
				h.Position = origin.Add(dir.Mul(k.Length + .1))
			}
			if mode == "behind-start" {
				h.Position = origin.Sub(dir.Mul(.1))
			}
			if mode == "outside-end" {
				h.Position = origin.Add(dir.Mul(k.Length + config.KingPounceHalf + .1))
			}
			if mode == "outside-start" {
				h.Position = origin.Sub(dir.Mul(config.KingPounceHalf + .1))
			}
			if mode == "sidestep" {
				h.Position = h.Position.Add(dir.Perp().Mul(1.3))
			}
			if mode == "wall" {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: origin.Add(dir.Mul(3)), Half: p.Vec2{X: .2, Y: 2}, Yaw: -float32(math.Atan2(float64(dir.Y), float64(dir.X)))})
			}
			switch mode {
			case "disconnect":
				w.RemovePlayer(h.ID)
			case "death":
				w.damageEnemy(k.boss, 9999, 2)
			case "shield":
				h.ShieldUntil = w.Time + 2
			case "dash":
				h.Input.Move = dir.Perp()
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
				h.Input.Move = p.Vec2{}
			}
			for i := 0; k.Pass == 1 && w.king != nil && i < 45; i++ {
				kingSteps(w, 1)
				if !w.Dungeon.CanOccupy(k.boss.Position, k.boss.Radius) || math.Abs(float64(k.boss.Position.Sub(origin).Dot(dir.Perp()))) > .001 {
					t.Fatal("crossed wall or steered")
				}
			}
			want := float32(0)
			if mode == "hit" || mode == "past-end" || mode == "behind-start" {
				want = config.KingPounceDamage
			}
			if mode == "shield" {
				want = config.KingPounceDamage * .4
			}
			checkValue(t, h.Resources.MaxHP-h.Resources.HP, want)
			if mode == "death" && (!w.Victory || w.Snapshot().King != nil) {
				t.Fatal("stale pounce after death")
			}
		})
	}
}

func TestKingHuntCycle(t *testing.T) {
	w := kingArena(t, p.Guardian)
	k, h := w.king, w.Players[1]
	startTestHunt(t, w)
	h.InvulnerableUntil = w.Time + 20
	for n := 0; n < 200 && k.Action != p.Exposed; n++ {
		pass, end, pos := k.Pass, k.End, k.boss.Position
		kingSteps(w, 1)
		if k.Action == p.Exposed {
			break
		}
		if k.Action != p.Pounce || k.boss.Position.Distance(pos) < .2 {
			t.Fatal("interrupted active streak", k)
		}
		if k.Pass != pass && (k.Pass != pass+1 || k.Start != end) {
			t.Fatal("non-contiguous lane", k)
		}
	}
	if k.Action != p.Exposed || k.Pass != config.KingPounceCount || k.End-k.Start != config.KingExposed || k.LastAction != p.Pounce {
		t.Fatal("no exhaustion after four-leg burst", k)
	}
	before, pos, start := k.boss.HP, k.boss.Position, k.Start
	w.damageEnemy(k.boss, 10, 1)
	checkValue(t, before-k.boss.HP, 10*config.KingMultiplier)
	kingSteps(w, config.KingExposed-1)
	if k.Action != p.Exposed || k.boss.Position != pos || k.boss.Velocity != (p.Vec2{}) {
		t.Fatal("interrupted recovery", k)
	}
	kingSteps(w, 1)
	if k.Pass != config.KingPounceCount+1 || k.Action != p.Pounce || k.Start != start+config.KingExposed || k.LastAction != p.Exposed || k.Contact != k.Start || k.boss.Position != pos {
		t.Fatal("bad burst restart", k)
	}
	before = k.boss.HP
	w.damageEnemy(k.boss, 10, 1)
	checkValue(t, before-k.boss.HP, 10)
}

func TestPounceSweptContact(t *testing.T) {
	a, b := p.Vec2{}, p.Vec2{X: .66}
	for _, tc := range []struct {
		name       string
		start, end p.Vec2
		hit        bool
	}{
		{"walking across at contact", p.Vec2{X: .30, Y: config.KingPounceHalf - .01}, p.Vec2{X: .30, Y: config.KingPounceHalf - .01}, true},
		{"just outside", p.Vec2{X: .30, Y: config.KingPounceHalf + .001}, p.Vec2{X: .30, Y: config.KingPounceHalf + .001}, false},
		{"separating fast", p.Vec2{X: 1.04, Y: .23}, p.Vec2{X: 2, Y: .23}, false},
	} {
		_, hit := rushContact(a, b, tc.start, tc.end)
		if hit != tc.hit {
			t.Error(tc.name)
		}
	}
}

func TestKingRoarRoomAndWipe(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger)
	k := w.king
	w.damageEnemy(k.boss, k.boss.MaxHP*.6, 1)
	w.Players[2].Position = w.Dungeon.Start
	kingSteps(w, config.KingRoarTicks)
	if w.incapacitated(w.Players[2]) {
		t.Fatal("roar affected hero outside room")
	}
	for _, h := range w.Players {
		h.Dead = true
	}
	kingSteps(w, 1)
	if !w.Defeat || w.Victory || w.king != nil {
		t.Fatal("wipe not resolved")
	}
}

func TestKingChoosesHeroInArena(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger)
	k, a, b := w.king, w.Players[1], w.Players[2]
	a.Position = w.Dungeon.Start
	a.RoomID = w.Dungeon.FindRoom(a.Position)
	b.Position = k.boss.Position.Add(p.Vec2{X: 2})
	b.RoomID = k.boss.RoomID
	k.boss.TargetID = a.ID
	k.boss.TargetCooldown = 10
	k.boss.Taunter = a.ID
	k.boss.TauntUntil = w.Time + 10
	k.boss.Threat[a.ID] = 99999
	k.End = w.Tick
	w.kingApproach()
	if k.boss.TargetID != b.ID || k.Action != p.Sweep {
		t.Fatal("out-of-arena target froze encounter", k.boss.TargetID, k)
	}
}

func TestKingSolo(t *testing.T) {
	for _, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		t.Run(string(c), func(t *testing.T) { playKing(t, kingArena(t, c)) })
	}
}

func TestKingRoarScreamWholeRoom(t *testing.T) {
	w := kingArena(t, p.Guardian, p.Ranger, p.Cleric)
	k := w.king
	o := w.Dungeon.Room(k.boss.RoomID).Bounds.Center()
	k.boss.Position = o
	for i, h := range w.sortedPlayers() {
		// Different distances and sides, including behind a piece of
		// scenery: the transition's scream controls the entire room.
		h.Position = o.Add([]p.Vec2{{X: -6}, {Y: 7}, {X: 6, Y: 5}}[i])
		h.RoomID = k.boss.RoomID
		h.InvulnerableUntil = 0
	}
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: -3}), Half: p.Vec2{X: .2, Y: 1}})
	w.damageEnemy(k.boss, k.boss.MaxHP*.51, 1)
	kingSteps(w, config.KingRoarTicks)
	impact := w.Tick
	for n := 0; n < config.KingStun; n++ {
		for _, h := range w.sortedPlayers() {
			if !w.incapacitated(h) || h.conditions[p.Stun] != (p.ConditionTimer{Source: k.ID, Start: impact, End: impact + config.KingStun}) || h.Resources.HP != h.Resources.MaxHP {
				t.Fatal("whole-room stun duration or damaging scream", n, h.ID, h.conditions, h.Resources)
			}
		}
		if k.Action != p.Recover || k.LastAction != p.Roar || k.Pass != 0 || k.boss.Position != o || k.boss.Velocity != (p.Vec2{}) {
			t.Fatal("moving or attacking during scream", k)
		}
		kingSteps(w, 1)
	}
	for _, h := range w.sortedPlayers() {
		if w.incapacitated(h) || !w.immune(h) {
			t.Fatal("controls not restored exactly at deadline", h.ID)
		}
	}
	if k.End-w.Tick != 24 || k.Action != p.Recover {
		t.Fatal("no pickup window", k)
	}
}
