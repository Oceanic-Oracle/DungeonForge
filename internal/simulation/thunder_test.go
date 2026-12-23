package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestThunderParty(t *testing.T) {
	for count := 1; count <= 3; count++ {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		w.Dungeon.Props = nil
		e.trait = p.ThunderMark
		h.Position = e.Position
		for i, class := range []p.ClassID{p.Ranger, p.Cleric}[:count-1] {
			id := p.EntityID(i + 2)
			if err := w.AddPlayer(id, string(class), class); err != nil {
				t.Fatal(err)
			}
			w.Players[id].Position = h.Position
		}
		seen := map[uint64]p.StormStrike{}
		for w.Tick = 120; w.Tick <= 330; w.Tick++ {
			w.resolveTraits()
			if w.Tick == 177 {
				w.RemovePlayer(h.ID)
				if err := w.AddPlayer(88, h.Name, h.Class); err != nil {
					t.Fatal(err)
				}
				h = w.Players[88]
				h.Position = e.Position
				e.State = "stunned"
			}
			if len(e.areas) == 0 {
				continue
			}
			a := e.areas[0]
			if a.Locked != (w.Tick >= 138) || a.Active != (w.Tick >= 156) || a.CastID == 0 {
				t.Fatal(w.Tick, a)
			}
			for _, b := range a.Strikes {
				if old, ok := seen[b.Hit]; ok && old != b {
					t.Fatal("moved", b)
				}
				seen[b.Hit] = b
				if b.Position.Distance(a.Position) > 5.3001 || b.Warn+21 != b.Hit || (b.Hit-177)%14 > 2 || b.Hit > 305 {
					t.Fatal(b)
				}
				for _, other := range a.Strikes {
					if other.Hit > b.Hit && other.Warn <= b.Hit && other.Position.Distance(b.Position) < 2.4 {
						t.Fatal("overlap")
					}
				}
			}
		}
		if len(seen) != 30 || len(e.areas) > 0 || e.nextMark != 546 {
			t.Fatal(len(seen), e.nextMark)
		}
		for _, hero := range w.Players {
			if loss := hero.Resources.MaxHP - hero.Resources.HP; loss != 51 {
				t.Fatal(count, hero.ID, loss)
			}
		}
	}
}
func TestThunderForecast(t *testing.T) {
	w, h, e := swarmFight(t, p.SkeletonArcher)
	e.trait = p.ThunderMark
	w.Dungeon.Props = nil
	c := h.Position
	h.Velocity = p.Vec2{X: 5.2}
	w.resolveTraits()
	if d := e.areas[0].Position.Distance(c); math.Abs(float64(d-1.56)) > .001 {
		t.Fatal(d)
	}
	w.Dungeon.Props = []dungeon.Prop{{Position: c.Add(p.Vec2{X: 1.2}), Radius: .25}}
	w.Tick++
	w.resolveTraits()
	if d := e.areas[0].Position.Distance(c); d > .41 || d < .3 {
		t.Fatal(d)
	}
	w.Dungeon.Doors["block"] = &dungeon.Door{Position: c.Sub(p.Vec2{X: .5}), Inward: p.Vec2{X: 1}, Width: 3, Closed: true}
	w.Tick++
	w.resolveTraits()
	if len(e.areas) > 0 {
		t.Fatal("tracked through door")
	}
}

func TestThunderCover(t *testing.T) {
	for _, kind := range []string{"door", "column", "narrow", "wall", "corner"} {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		w.Dungeon.Props = nil
		c := e.Position
		switch kind {
		case "door":
			w.Dungeon.Doors["block"] = &dungeon.Door{Position: c.Add(p.Vec2{X: 3}), Inward: p.Vec2{X: 1}, Width: 3, Closed: true}
		case "column":
			w.Dungeon.Props = []dungeon.Prop{{Position: c.Add(p.Vec2{X: 3}), Radius: .45}}
		case "corner":
			w.Dungeon.Room(e.RoomID).Bounds.Max = c.Add(p.Vec2{X: 1, Y: 1})
		case "wall":
			w.Dungeon.Room(e.RoomID).Bounds.Max.X = 3
		case "narrow":
			for _, y := range []float32{-.96, .96} {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: c.Add(p.Vec2{X: 3, Y: y}), Half: p.Vec2{X: 2, Y: .2}})
			}
		}

		h.Position = c
		if !w.markExit(h, []dangerDisk{{c, 2, w.Tick + 18}}) {
			t.Fatal(kind)
		}
		h.Position = c.Add(p.Vec2{X: 4})
		if kind != "narrow" && w.groundClear(c, h.Position) {
			t.Fatal(kind, "through cover")
		}
	}
}

func TestThunderControl(t *testing.T) {
	t.Run("own net", func(t *testing.T) {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		e.trait = p.ThunderMark
		w.throwNet(e.ID, e.Position, h.Position)
		for range 70 {
			w.Tick++
			w.Time = float32(w.Tick) * config.FixedDelta
			w.updateProjectiles(config.FixedDelta)
			w.resolveTraits()
			if len(e.areas) > 0 {
				if len(w.Projectiles) > 0 || h.RootedUntil == 0 || h.RootedUntil-w.Time > .25 {
					t.Fatal("net overlap", w.Time, h.RootedUntil)
				}
				return
			}
		}
		t.Fatal("no charge after net")
	})
	t.Run("dash before lock", func(t *testing.T) {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		w.Dungeon.Props = nil
		e.trait = p.ThunderMark
		w.resolveTraits()
		if err := w.ApplyInput(h.ID, p.Input{Sequence: 1, Move: p.Vec2{Y: 1}}); err != nil {
			t.Fatal(err)
		}
		if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionDash, Sequence: 1}); err != nil {
			t.Fatal(err)
		}
		w.Tick++
		w.updatePlayers(config.FixedDelta)
		w.resolveTraits()
		if math.Abs(float64(e.areas[0].Position.Distance(h.Position)-1.56)) > .001 {
			t.Fatal("dash contaminated lead", h.Position, e.areas)
		}
	})

	for _, mode := range []string{"net", "trap", "dash", "immune", "kill", "exit"} {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		e.trait = p.ThunderMark
		w.Tick = 100
		w.resolveTraits()
		w.Tick += config.MarkAim
		w.resolveTraits()
		a := e.areas[0]

		h.Position = a.Position.Add(p.Vec2{X: 2.5})
		w.Tick = a.Until
		w.resolveTraits()
		h.Position = e.areas[0].Strikes[0].Position
		want := float32(9)
		switch mode {
		case "net":
			w.applyCondition(h, p.Root, 50, p.TickRate)
			want = 0
		case "trap":
			w.Traps[1] = &Trap{Position: h.Position, Life: 3, Hostile: true}
			w.updateTraps(config.FixedDelta)
		case "dash":
			h.Aim = p.Vec2{Y: 1}
			if err := w.dash(h); err != nil {
				t.Fatal(err)
			}
			want = 0
		case "immune":
			h.InvulnerableUntil = 2
			want = 0
		case "kill":
			w.damageEnemy(e, 999, h.ID)
			want = 0
		case "exit":
			w.Dungeon.Room(e.RoomID).State = dungeon.RoomCleared
			want = 0
		}
		slow, root := h.SlowUntil, h.RootedUntil
		if mode == "net" && root == 0 || mode == "trap" && slow == 0 {
			t.Fatal("control not applied")
		}
		for range config.StormWarning + 2 {
			w.Tick++
			w.resolveTraits()
		}
		if h.Resources.HP != h.Resources.MaxHP-want || h.SlowUntil != slow || h.RootedUntil != root || h.StunnedUntil != 0 {
			t.Fatal(mode, h.Resources.HP)
		}
		if (mode == "kill" || mode == "exit") && len(e.areas) > 0 {
			t.Fatal("not cleared")
		}
	}
}
func TestThunderSourcesAndTrainingReset(t *testing.T) {
	w, h, e := swarmFight(t, p.SkeletonArcher)
	e.trait = p.ThunderMark
	other := w.spawnEnemy(w.Dungeon.Room(e.RoomID), dungeon.Spawn{Kind: p.SkeletonArcher, Trait: p.ThunderMark, Position: e.Position.Add(p.Vec2{Y: 1})})
	fire := w.spawnEnemy(w.Dungeon.Room(e.RoomID), dungeon.Spawn{Kind: p.SkeletonWarrior, Trait: p.BurningTrail, Position: e.Position})
	w.Tick = 121
	fire.leaveTrail(e.Position.Add(p.Vec2{Y: 1.6}), w.Tick)
	w.resolveTraits()
	if len(w.Snapshot().TraitAreas) != 2+len(fire.areas) || fire.areas[0].Source != fire.ID || other.areas[0].Source == e.areas[0].Source {
		t.Fatal("mixed sources")
	}
	w.Tick += config.MarkAim
	w.resolveTraits()
	if e.areas[0].CastID == other.areas[0].CastID {
		t.Fatal("shared cast")
	}
	w.Tick = e.areas[0].Until
	w.resolveTraits()
	if h.Resources.HP != h.Resources.MaxHP-48 {
		t.Fatal(h.Resources.HP)
	}
	for _, active := range []bool{false, true} {
		world, err := NewWorldWithLayout(260026, dungeon.TrainingLayout(260026))
		if err != nil {
			t.Fatal(err)
		}
		world.EnableTraining("off")
		if err = world.AddPlayer(1, "Hero", p.Guardian); err != nil {
			t.Fatal(err)
		}
		hero := world.Players[1]
		hero.Position = world.Dungeon.Room("thunder").Bounds.Center().Add(p.Vec2{Y: 1})
		swarmSteps(world, 121)
		if active {
			swarmSteps(world, 50)
		}
		if len(world.Snapshot().TraitAreas) != 1 {
			t.Fatal("missing training mark")
		}
		if err = world.resetTraining(hero, "center", hero.Class); err != nil {
			t.Fatal(err)
		}
		if len(world.Snapshot().TraitAreas) != 0 {
			t.Fatal("stale mark")
		}
	}
}

func TestStormPlacement(t *testing.T) {
	w, h, e := swarmFight(t, p.SkeletonArcher)
	w.Dungeon.Props = nil
	if err := w.AddPlayer(2, "Ranger", p.Ranger); err != nil {
		t.Fatal(err)
	}
	c := e.Position
	h.Position = c.Add(p.Vec2{X: -2})
	w.Players[2].Position = c.Add(p.Vec2{X: 2})
	a := p.TraitArea{Position: c, Active: true, CastID: 42}
	for group := uint64(0); group < 2; group++ {
		w.Tick = 156 + group*14
		w.stormGroup(&a, group)
		if len(a.Strikes) != 3 || a.Strikes[0].Position != w.Players[p.EntityID(group+1)].Position {
			t.Fatal(group, a)
		}
		a.Strikes = nil
	}
	for _, hero := range w.Players {
		hero.Position = c.Add(p.Vec2{Y: 8})
	}
	w.Dungeon.Props = []dungeon.Prop{{Position: c.Add(p.Vec2{X: 1}), Half: p.Vec2{X: .2, Y: 6}}}
	w.stormGroup(&a, 2)
	if len(a.Strikes) == 0 {
		t.Fatal("empty storm")
	}
	for _, b := range a.Strikes {
		if b.Position.X >= c.X+1 || !w.groundClear(c, b.Position) || b.Position.Distance(c) > 5.3 {
			t.Fatal("blocked strike", b)
		}
	}
	// A new obstruction between the announced point and hero must stop damage.
	w.Tick = 200
	e.areas = []p.TraitArea{a}
	e.markHit = make(map[*Player]stormHits)
	h.Position = c.Add(p.Vec2{X: 1.75})
	w.stormDamage(e, c.Add(p.Vec2{X: .6}), false)
	if h.Resources.HP != h.Resources.MaxHP {
		t.Fatal("hit through cover")
	}
	w.Dungeon.Props = nil
	w.stormDamage(e, c.Add(p.Vec2{X: .6}), false)
	if h.Resources.HP != h.Resources.MaxHP-9 {
		t.Fatal("missed exposed hero")
	}
}
