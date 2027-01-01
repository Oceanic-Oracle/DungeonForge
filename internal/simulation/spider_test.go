package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"testing"
)

// A genuine training leaf entered through its ordinary activation gate. For
// two/three combatants use the identical layout without the SOLO training
// admission policy; the actual network test separately checks that policy.
func spiderFixture(t *testing.T, classes ...p.ClassID) (*World, *Enemy, []*Player) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) == 1 {
		w.EnableTraining("off")
	}
	r := w.Dungeon.Room("spider")
	var party []*Player
	for i, c := range classes {
		id := p.EntityID(i + 1)
		if err = w.AddPlayer(id, string(c), c); err != nil {
			t.Fatal(err)
		}
		h := w.Players[id]
		h.Position = r.Bounds.Center().Add(p.Vec2{X: -2.7, Y: 1.2 + float32(i)*.42})
		party = append(party, h)
	}
	w.Step(config.FixedDelta)
	for _, e := range w.Enemies {
		if e.Kind == p.CaveSpider {
			return w, e, party
		}
	}
	t.Fatal("no encounter")
	return nil, nil, nil
}
func spiderWait(t *testing.T, w *World, e *Enemy, state string, age, limit uint64) {
	t.Helper()
	for i := uint64(0); i <= limit; i++ {
		if e.State == state && w.Tick >= e.PhaseTick+age {
			return
		}
		w.Step(config.FixedDelta)
	}
	t.Fatalf("timeout %s age=%d, now %s tick=%d", state, age, e.State, w.Tick)
}
func spiderInput(t *testing.T, w *World, h *Player, move, aim p.Vec2) {
	t.Helper()
	ep := uint64(0)
	if w.practice != nil {
		ep = w.practice.Epoch
	}
	if err := w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: aim, Epoch: ep}); err != nil {
		t.Fatal(err)
	}
}
func TestSpiderPhases50B(t *testing.T) {
	for _, test := range []string{"take", "dodge", "lost"} {
		t.Run(test, func(t *testing.T) {
			w, e, hs := spiderFixture(t, p.Guardian)
			h := hs[0]
			initial := h.Resources.HP
			spiderWait(t, w, e, p.SpiderCrouch, 0, 180)
			goal := e.SwarmPoint
			spiderWait(t, w, e, p.SpiderLeap, 4, 50)
			if e.spider.pose.Lift < .4 || h.Resources.HP != initial {
				t.Fatal("bad flight, damage before landing")
			}
			switch test {
			case "dodge":
				spiderInput(t, w, h, p.Vec2{X: -1}, p.Vec2{X: -1})
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
			case "lost":
				delete(w.Players, h.ID)
				defer func() { w.Players[h.ID] = h }()
				w.practice = nil
			}
			// Direct enemy tick for the target-disappeared case: the solo training world
			// correctly pauses when its last client leaves. Other cases use full Step.
			if test == "lost" {
				for i := 0; i < 20; i++ {
					w.Tick++
					w.updateEnemies(config.FixedDelta)
				}
			} else {
				spiderWait(t, w, e, p.SpiderLand, 0, 45)
			}
			if e.State != p.SpiderLand || e.SwarmPoint != goal || e.spider.pose.Lift != 0 || e.Position.Distance(goal) > .03 {
				t.Fatal("lost destination", e.State, e.Position, goal)
			}
			loss := initial - h.Resources.HP
			if test == "take" && loss != 10 || test != "take" && loss != 0 {
				t.Fatal(test, loss)
			}
			t.Logf("%s landing loss %.1f, end %.2f/%.2f", test, loss, e.Position.X, e.Position.Y)
		})
	}
}
func TestSpiderWebFloorAndDash50B(t *testing.T) {
	for _, region := range []dungeon.Region{0, dungeon.Fortress, dungeon.Cistern} {
		w, _, hs := spiderFixture(t, p.Guardian)
		r := w.Dungeon.Room("spider")
		r.Region = region
		h := hs[0]
		pos := r.Bounds.Center()
		if region == dungeon.Cistern {
			q := dungeon.Pools(r.PoolLayout())[0]
			pos = pos.Add(p.Vec2{X: q.X, Y: q.Y * r.InlayScale()})
		}
		if r.GroundAt(pos) != region {
			t.Fatal("wrong inlay fixture")
		}
		base := func() float32 {
			h.Position = pos
			h.RoomID = r.ID
			spiderInput(t, w, h, p.Vec2{X: 1}, p.Vec2{X: 1})
			w.updatePlayers(config.FixedDelta)
			return h.Velocity.Length()
		}
		ordinary := base()
		for n := 1; n <= 3; n++ {
			o := w.spawnProjectile(p.SilkWad, 999, true, pos, p.Vec2{Y: 1}, 0, 0, .18, .4)
			o.silkRoom, o.NetFlight = r.ID, .4
			w.hasSpiderSilk = true
			w.advanceSilk(o, .4)
			if o.Kind != p.FloorWeb || o.Radius != config.SpiderWebRadius {
				t.Fatal("net never landed")
			}
			slowed := base()
			if math.Abs(float64(slowed/ordinary-config.SpiderWebSpeed)) > .001 {
				t.Fatal("stacked or wrong floor", region, n, slowed, ordinary)
			}
		}
		h.Position = pos.Add(p.Vec2{X: 2})
		if w.inSpiderWeb(h) {
			t.Fatal("slow lingers after exit")
		}
		h.Position = pos
		if !w.inSpiderWeb(h) {
			t.Fatal("return did not slow")
		}
		h.SlowUntil = 0
		if err := w.dash(h); err != nil || h.Position.Distance(pos) < 3 {
			t.Fatal("web blocked dash", err, h.Position.Distance(pos))
		}
		t.Logf("region %d ordinary=%.2f web=%.2f dash=%.2f", region, ordinary, ordinary*config.SpiderWebSpeed, h.Position.Distance(pos))
		for _, o := range w.Projectiles {
			w.advanceSilk(o, config.SpiderWebSeconds)
		}
		if len(w.Projectiles) != 0 {
			t.Fatal("expired net persisted")
		}
	}
}
func TestSpiderGeometry50B(t *testing.T) {
	w, e, _ := spiderFixture(t, p.Guardian)
	r := w.Dungeon.Room(e.RoomID)
	c := r.Bounds.Center()
	before := e.Position
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Kind: dungeon.Column, Radius: .43, Position: c})
	e.Position = c.Add(p.Vec2{X: -2})
	if w.spiderClear(e, e.Position, c.Add(p.Vec2{X: 2})) {
		t.Fatal("jump through column")
	}
	d := w.Dungeon.Opening(w.Dungeon.Neighbors(r.ID)[0])
	if w.spiderClear(e, d.Position.Add(d.Inward.Mul(2)), d.Position.Sub(d.Inward.Mul(2))) {
		t.Fatal("jump through door")
	}
	samples, success := 0, 0
	for _, dx := range []float32{-8.3, -4, 0, 4, 8.3} {
		for _, dz := range []float32{-8.3, -4, 0, 4, 8.3} {
			e.Position = c.Add(p.Vec2{X: dx, Y: dz})
			if !w.Dungeon.CanOccupy(e.Position, e.Radius) {
				continue
			}
			samples++
			if w.spiderWall(e) {
				success++
				sp := e.spider
				if !w.spiderClear(e, e.Position, sp.entry) || !w.spiderClear(e, sp.entry, sp.end) || !w.spiderClear(e, sp.end, sp.land) || sp.entry.Distance(sp.end) < 2.99 {
					t.Fatal("bad surface plan")
				}
				for i := 0; i <= 24; i++ {
					at := spiderBlend(sp.entry, sp.end, float32(i)/24)
					if math.Abs(float64(at.Sub(d.Position).Dot(d.Inward))) < .9 && math.Abs(float64(at.Sub(d.Position).Dot(d.Inward.Perp()))) < float64(d.Width/2+1) {
						t.Fatal("wall run crossed aperture")
					}
				}
			}
		}
	}
	if samples < 18 || success < samples-1 {
		t.Fatal(samples, success)
	}
	r.Bounds.Min, r.Bounds.Max = c.Sub(p.Vec2{X: 3, Y: 3}), c.Add(p.Vec2{X: 3, Y: 3})
	e.Position = before
	if w.spiderWall(e) {
		t.Fatal("no wall should fit")
	}
	e.spider.wallReady = w.Tick
	e.spider.ready = w.Tick + 30
	w.Step(config.FixedDelta)
	if e.State != p.SpiderCircle {
		t.Fatal("did not fall back", e.State)
	}
	t.Logf("%d corner/door/column routes, %d legal wall plans; narrow room stays grounded", samples, success)
}
func TestSpiderWallMeleeRepeat50B(t *testing.T) {
	for _, phase := range []string{p.SpiderTraverse, p.SpiderRest} {
		t.Run(phase, func(t *testing.T) {
			w, e, hs := spiderFixture(t, p.Guardian)
			h := hs[0]
			spiderWait(t, w, e, p.SpiderTraverse, 2, 400)
			if e.spider.pose.Grip != 1 || e.spider.pose.Lift > 1.0 || !e.targetable() {
				t.Fatal("wall hidden from melee")
			}
			start := w.Tick
			spiderWait(t, w, e, phase, 2, 130)
			if phase == p.SpiderRest && (e.spider.pose.Grip != 0 || e.spider.pose.Lift != 0 || w.Tick-start > 55) {
				t.Fatal("failed timely descent", w.Tick-start)
			}
			n := e.spider.pose.Normal
			h.Position = e.Position.Add(n.Mul(.93))
			h.RoomID = e.RoomID
			spiderInput(t, w, h, p.Vec2{}, n.Mul(-1))
			w.Step(config.FixedDelta)
			startHP := e.HP
			if err := w.attack(h); err != nil {
				t.Fatal(err)
			}
			for j := 0; j < 20 && e.HP == startHP; j++ {
				w.Step(config.FixedDelta)
			}
			if e.HP >= startHP {
				t.Fatal("normal guardian swing missed", phase, h.Position, e.Position)
			}
			if phase == p.SpiderRest && e.State != p.SpiderRest {
				t.Fatal("no recovery opening", e.State)
			}
			t.Logf("guardian basic %s HP %.1f -> %.1f", phase, startHP, e.HP)
			if err := w.resetTraining(h, "repeat", ""); err != nil {
				t.Fatal(err)
			}
			s := w.Snapshot()
			if len(s.Projectiles) != 0 || len(s.Enemies) != 0 {
				t.Fatal("stale epoch")
			}
			w.Step(config.FixedDelta)
			for _, q := range w.Enemies {
				if q.Kind == p.CaveSpider && (q.spiderPose().Grip != 0 || q.HP != q.MaxHP) {
					t.Fatal("encounter not fresh")
				}
			}
		})
	}
}
func TestSpiderParties50B(t *testing.T) {
	lineups := [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, {p.Guardian, p.Ranger}, {p.Guardian, p.Cleric}, {p.Ranger, p.Cleric}, {p.Guardian, p.Ranger, p.Cleric}}
	for _, party := range lineups {
		t.Run(fmt.Sprint(party), func(t *testing.T) {
			w, e, hs := spiderFixture(t, party...)
			var startHP float32
			for _, h := range hs {
				startHP += h.Resources.HP
			}
			// Same plain initiate/re-aim/approach policy; base attacks only, no RNG or
			// upgrades. Measured as a regression fixture, not a human balance verdict.
			for i := 0; i < 900 && !e.Dead; i++ {
				for _, h := range hs {
					if h.Dead {
						continue
					}
					f := e.Position.Sub(h.Position)
					move := p.Vec2{}
					if f.Length() > min(2.4, config.Classes[h.Class].AttackRange*.70) {
						move = f.Normalize()
					}
					spiderInput(t, w, h, move, f.Normalize())
					if f.Length() < config.Classes[h.Class].AttackRange+.35 && !h.AttackPending && h.AttackCooldown <= 0 {
						_ = w.attack(h)
					}
				}
				w.Step(config.FixedDelta)
			}
			var left float32
			for _, h := range hs {
				left += h.Resources.HP
			}
			if !e.Dead {
				t.Fatal("not killed", w.Tick, e.HP, startHP-left)
			}
			t.Logf("%v ticks=%d elapsed=%.2fs total HP lost=%.1f", party, w.Tick, w.Time, startHP-left)
		})
	}
}

func TestSpiderMeasuredControl50B(t *testing.T) {
	for _, kind := range []p.EnemyKind{p.CaveSpider, p.Ghoul, p.Spirit} {
		for _, style := range []string{"engage", "observe-and-counter"} {
			if style == "observe-and-counter" && kind != p.CaveSpider {
				continue
			}
			t.Run(string(kind)+"/"+style, func(t *testing.T) {
				l := dungeon.TrainingLayout(15)
				for _, room := range l.Rooms {
					if room.ID == "spider" {
						room.Spawns[0].Kind = kind
					}
				}
				w, err := NewWorldWithLayout(15, l)
				if err != nil {
					t.Fatal(err)
				}
				w.EnableTraining("off")
				if err = w.AddPlayer(1, "Scout", p.Guardian); err != nil {
					t.Fatal(err)
				}
				h := w.Players[1]
				r := w.Dungeon.Room("spider")
				h.Position = r.Bounds.Center().Add(p.Vec2{X: -2.7, Y: 1.2})
				start := h.Resources.HP
				w.Step(config.FixedDelta)
				var e *Enemy
				for _, it := range w.Enemies {
					if it.Kind == kind {
						e = it
					}
				}
				if e == nil {
					t.Fatal("missing comparison")
				}
				seenWeb, seenWall, beginAttack := false, false, style == "engage"
				maxLoss := float32(0)
				for i := 0; i < 1200 && !e.Dead; i++ {
					if e.State == p.SpiderTraverse {
						seenWall = true
					}
					for _, o := range w.Projectiles {
						if o.Kind == p.FloorWeb {
							seenWeb = true
						}
					}
					if !beginAttack && seenWeb && seenWall && e.State == p.SpiderRest {
						beginAttack = true
					}
					f := e.Position.Sub(h.Position)
					move := p.Vec2{}
					if beginAttack && f.Length() > min(2.4, config.Classes[h.Class].AttackRange*.70) {
						move = f.Normalize()
					}
					spiderInput(t, w, h, move, f.Normalize())
					if beginAttack && f.Length() < config.Classes[h.Class].AttackRange+.35 && !h.AttackPending && h.AttackCooldown <= 0 {
						_ = w.attack(h)
					}
					hp := h.Resources.HP
					w.Step(config.FixedDelta)
					maxLoss = max(maxLoss, hp-h.Resources.HP)
				}
				if !e.Dead || (style == "observe-and-counter" && (!seenWeb || !seenWall || maxLoss > e.Damage+.001)) {
					t.Fatalf("unresolved or spike: dead=%v web=%v wall=%v max=%.1f", e.Dead, seenWeb, seenWall, maxLoss)
				}
				t.Logf("same seed 15 Guardian, %s %s: %.2fs total lost %.1f, largest one tick %.1f, wall=%v web=%v", kind, style, w.Time, start-h.Resources.HP, maxLoss, seenWall, seenWeb)
			})
		}
	}
}

func TestSpiderWalkFromHub50B(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("off")
	if err = w.AddPlayer(1, "Walker", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	// Walk the two fountains on their east side: their stone basins are solid.
	path := []p.Vec2{{Y: -11}, {X: 2.4, Y: -14}, {X: 2.4, Y: -22}, {Y: -25}, {Y: -29}, {X: 2.4, Y: -32}, {X: 2.4, Y: -40}, {Y: -43}, {Y: -58}, {Y: -83}, {X: 14, Y: -83}}
	for _, goal := range path {
		arrived := false
		for i := 0; i < 240; i++ {
			if h.Position.Distance(goal) < .40 {
				arrived = true
				break
			}
			d := goal.Sub(h.Position).Normalize()
			spiderInput(t, w, h, d, d)
			w.Step(config.FixedDelta)
		}
		if !arrived {
			t.Fatalf("walk blocked toward %v at %s/%v", goal, h.RoomID, h.Position)
		}
	}
	if w.Dungeon.Room("spider").State != dungeon.RoomActive {
		t.Fatal("did not enter encounter")
	}

	start := w.Time
	before := h.Resources.HP
	maxLoss := float32(0)
	web, wall, counter := false, false, false
	for i := 0; i < 1000; i++ {
		var foe *Enemy
		for _, it := range w.Enemies {
			if it.Kind == p.CaveSpider {
				foe = it
			}
		}
		if foe == nil {
			t.Fatal("missing spider")
		}
		if foe.Dead {
			if !web || !wall || !counter || h.Dead {
				t.Fatal("incomplete encounter", web, wall, counter, h.Dead)
			}
			t.Logf("normal inputs from hub, %.2fs travel, %.2fs fight, %.1f lost, peak %.1f", start, w.Time-start, before-h.Resources.HP, maxLoss)
			return
		}
		for _, o := range w.Projectiles {
			if o.Kind == p.FloorWeb {
				web = true
			}
		}
		if foe.State == p.SpiderTraverse {
			wall = true
		}
		if web && wall && foe.State == p.SpiderRest {
			counter = true
		}
		d := foe.Position.Sub(h.Position)
		move := p.Vec2{}
		if d.Length() > 1.4 && (counter || !web) {
			move = d.Normalize()
		}
		spiderInput(t, w, h, move, d.Normalize())
		if counter && d.Length() < config.Classes[h.Class].AttackRange+.3 && !h.AttackPending && h.AttackCooldown <= 0 {
			if err = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Epoch: 1, Sequence: h.LastActionSequence + 1}); err != nil {
				t.Fatal(err)
			}
		}
		old := h.Resources.HP
		w.Step(config.FixedDelta)
		maxLoss = max(maxLoss, old-h.Resources.HP)
	}
	t.Fatal("no victory")
}
