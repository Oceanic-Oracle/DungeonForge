package simulation

import (
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func hordeFight(t *testing.T, size int) (*World, *dungeon.Room, *Player) {
	t.Helper()
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	for i, c := range []p.ClassID{p.Cleric, p.Ranger, p.Guardian}[:size] {
		if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	h := w.Players[1]
	r := w.Dungeon.Room("r07")
	h.Position = p.Vec2{Y: r.Bounds.Min.Y + 2}
	w.Step(config.FixedDelta)
	if w.wave.Phase != p.WaveActive || w.wave.Number != 1 {
		t.Fatal(w.wave)
	}
	return w, r, h
}

func TestHordePhases(t *testing.T) {
	w, r, h := hordeFight(t, 1)
	h.Resources.Ordinary, h.Resources.MaxOrdinary, h.Resources.Heavy = 0, 5, 0
	h.Offer = w.rollOffer(h, "fountain_1")
	check := func(phase p.WavePhase, number int) {
		t.Helper()
		v := w.wave
		if v.Phase != phase || v.Number != number || v.Total != len(r.Waves) || v.RoomID != r.ID {
			t.Fatal(v)
		}
		w.RemovePlayer(1)
		if err := w.AddPlayer(1, string(p.Cleric), p.Cleric); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(w.wave, v) || w.Players[1] != h {
			t.Fatal("reconnect changed combat")
		}
		if phase == p.WaveComplete {
			return
		}
		if r.State != dungeon.RoomActive || h.Resources.Ordinary != 0 || w.Snapshot().WaitingForReward || len(h.pending) != 0 {
			t.Fatal("premature clear")
		}
		if w.ChooseUpgrade(h.ID, p.Action{Choice: 1, Slot: p.SlotQ, OfferToken: h.Offer.Token}) == nil {
			t.Fatal("reward during combat")
		}
		if got := w.Snapshot().Wave; !reflect.DeepEqual(got, p.WaveState{RoomID: r.ID, Phase: p.WaveActive}) {
			t.Fatal("public schedule", got)
		}
		for _, d := range w.Dungeon.RoomDoors(r) {
			if !d.Blocked() {
				t.Fatal("open gate")
			}
		}
	}
	for i, plan := range r.Waves {
		check(p.WaveActive, i+1)
		start := w.Tick
		stepTo(w, start+config.HordeRise-1)
		count := 0
		for _, e := range w.Enemies {
			if e.Dead {
				continue
			}
			count++
			if e.State != p.Emerging || e.ImpactTick != 0 || e.targetable() || e.PhaseTick != start {
				t.Fatal(e)
			}
		}
		if count != plan.Count[0] || h.Resources.HP != h.Resources.MaxHP {
			t.Fatal(i, count)
		}
		w.Step(config.FixedDelta)
		for _, e := range w.Enemies {
			w.damageEnemy(e, 1000, 1)
		}
		w.Step(config.FixedDelta)
		if i+1 < len(r.Waves) {
			check(p.WavePause, i+1)
			end := w.Tick + plan.Pause
			if w.wave.NextTick != end {
				t.Fatal(w.wave)
			}
			stepTo(w, end-1)
			check(p.WavePause, i+1)
			w.Step(config.FixedDelta)
		}
	}
	swarmSteps(w, 5)
	check(p.WaveComplete, len(r.Waves))
	if h.Resources.Ordinary != 2 || h.Resources.Heavy != 0 || r.State != dungeon.RoomCleared {
		t.Fatal("missing recovery")
	}
	chooseFirstReward(t, w, h)
	for _, d := range w.Dungeon.RoomDoors(r) {
		if d.Blocked() {
			t.Fatal("locked")
		}
	}
	starts, ends := 0, 0
	for _, e := range w.DrainEvents() {
		switch e.Kind {
		case p.EventCombatStart:
			starts++
		case p.EventCombatEnd:
			ends++
		}
	}
	if starts != 1 || ends != 1 {
		t.Fatal(starts, ends)
	}
}

func TestHordeFullOverlap(t *testing.T) {
	for seed := int64(1); ; seed++ {
		// Classic hordes still allow all packs to overlap.
		g, err := dungeon.Generate(seed)
		if err != nil {
			t.Fatal(err)
		}
		w := layoutWorld(t, seed, g.Layout)
		var r *dungeon.Room
		for _, room := range w.Dungeon.Rooms {
			if len(room.Waves) > 0 {
				r = room
				break
			}
		}
		if len(r.Waves) < 5 {
			if seed > 100 {
				t.Fatal("no long horde")
			}
			continue
		}
		for i, c := range []p.ClassID{p.Cleric, p.Ranger, p.Guardian} {
			id := p.EntityID(i + 1)
			if err := w.AddPlayer(id, string(c), c); err != nil {
				t.Fatal(err)
			}
			w.Players[id].Position = r.Waves[0].Points[i]
			w.Players[id].RoomID = r.ID
		}
		w.startRoom(r)
		count := 0
		for i, plan := range r.Waves {
			count += plan.Count[2]
			if len(w.Enemies) != count || w.wave.Number != i+1 || r.State != dungeon.RoomActive {
				t.Fatal(w.wave, count)
			}
			for _, e := range w.Enemies {
				if e.Dead {
					t.Fatal("removed survivor")
				}
				for _, h := range w.Players {
					if e.Position.Distance(h.Position) < config.PlayerRadius+e.Radius {
						t.Fatal("blocked spawn")
					}
				}
				for _, a := range w.Enemies {
					if e != a && e.Position.Distance(a.Position) < a.Radius+e.Radius {
						t.Fatal("stacked")
					}
				}
			}
			if i == 0 {
				w.RemovePlayer(3)
			}
			if i+1 == len(r.Waves) {
				break
			}
			w.Tick += plan.Interval - 1
			w.checkCombatEnd()
			if len(w.Enemies) != count {
				t.Fatal("early release")
			}
			w.Tick++
			w.checkCombatEnd()
		}
		if _, err := p.EncodeSnapshotPackets(w.Snapshot()); err != nil {
			t.Fatal(err)
		}
		return
	}
}

func TestHordeDeadlineTies(t *testing.T) {
	for _, delta := range []uint64{0, 1, config.HordeMinPause, config.HordeMaxPause + 1} {
		w, r, _ := hordeFight(t, 1)
		deadline := w.wave.NextTick
		r.Waves[0].Pause = config.HordeMinPause
		w.Tick = deadline - delta
		w.updateEnemies(config.FixedDelta)
		for _, e := range w.Enemies {
			w.damageEnemy(e, 1000, 1)
		}
		release := min(deadline, w.Tick+r.Waves[0].Pause)
		w.checkCombatEnd()
		if release > w.Tick && w.wave.NextTick != release {
			t.Fatal("deadline moved", w.wave)
		}
		stepTo(w, release)
		w.checkCombatEnd()
		if w.wave.Number != 2 || len(w.Enemies) != r.Waves[0].Count[0]+r.Waves[1].Count[0] || r.State != dungeon.RoomActive {
			t.Fatal(w.wave)
		}
	}
}

func TestHordeInfectionTeamKills(t *testing.T) {
	w, r, h := hordeFight(t, 3)
	for _, id := range []p.EntityID{1, 2} {
		w.applyCondition(w.Players[id], p.Infection, 99, 45*p.TickRate)
	}
	ally := w.Players[2]
	w.RemovePlayer(2)
	w.Tick += 12 * p.TickRate
	end := h.conditions[p.Infection].End
	for _, tc := range []struct {
		k       p.EnemyKind
		seconds uint64
	}{{p.BoneRat, 1}, {p.ExplodingSkull, 3}, {p.Ghoul, 5}, {p.Spearman, 3}, {p.Spirit, 0}} {
		e := w.spawnEnemy(r, dungeon.Spawn{Kind: tc.k, Position: r.Bounds.Center()})
		w.damageEnemy(e, 1000, 3)
		w.damageEnemy(e, 1000, 3)
		end += tc.seconds * p.TickRate
		for _, hero := range []*Player{h, ally} {
			if got := hero.conditions[p.Infection]; got.End != end || got.Start != 1 || got.Source != 99 {
				t.Fatal(tc, got, end)
			}
		}
	}
	if err := w.AddPlayer(6, string(p.Ranger), p.Ranger); err != nil {
		t.Fatal(err)
	}
	if w.Players[6].conditions[p.Infection].End != end {
		t.Fatal("lost bonus")
	}
	clear(w.Enemies)
	w.checkCombatEnd()
	stepTo(w, w.wave.NextTick)
	if h.conditions[p.Infection].End != end {
		t.Fatal("wave bonus or early cure")
	}
}

func TestHordeZombieDuringPause(t *testing.T) {
	w, r, h := hordeFight(t, 2)
	w.applyCondition(h, p.Infection, 99, 2)
	clear(w.Enemies)
	w.Step(config.FixedDelta)
	due := w.wave.NextTick
	stepTo(w, due-1)
	if !w.hasZombie(h) || w.wave.NextTick != due || r.State != dungeon.RoomActive {
		t.Fatal("lost deadline on transformation", w.wave)
	}
	w.Step(config.FixedDelta)
	if !w.hasZombie(h) || w.wave.Number != 2 || len(w.Enemies) != 1+r.Waves[1].Count[1] {
		t.Fatal("zombie delayed release", w.wave)
	}
}

func TestHordeLastBlastWipe(t *testing.T) {
	w, r, h := hordeFight(t, 1)
	for w.wave.Number < w.wave.Total {
		clear(w.Enemies)
		w.Tick = w.wave.NextTick
		w.checkCombatEnd()
	}
	clear(w.Enemies)
	last := w.spawnEnemy(r, dungeon.Spawn{Kind: p.ExplodingSkull, Position: r.Bounds.Center()})
	h.Position = last.Position.Add(p.Vec2{X: 1})
	h.Resources.HP = 1
	swarmSteps(w, 1+config.SkullWindupTicks)
	if !last.Dead || !w.Defeat || r.State == dungeon.RoomCleared {
		t.Fatal(last, w.Defeat)
	}
	for _, e := range w.DrainEvents() {
		if e.Kind == p.EventCombatEnd {
			t.Fatal("clear on wipe")
		}
	}
}
