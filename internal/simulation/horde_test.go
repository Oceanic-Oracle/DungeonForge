package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"reflect"
	"slices"
	"testing"
)

func hordeFight(t *testing.T) (*World, *dungeon.Room, *Player) {
	t.Helper()
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 42, g.Layout)
	if err := w.AddPlayer(1, "Hero", protocol.Cleric); err != nil {
		t.Fatal(err)
	}
	p := w.Players[1]
	r := w.Dungeon.Room("r07")
	p.Position = protocol.Vec2{Y: r.Bounds.Min.Y + 2}
	w.Step(config.FixedDelta)
	if w.wave.Phase != protocol.WaveWarning {
		t.Fatal(w.wave)
	}
	return w, r, p
}

func TestHordePhases(t *testing.T) {
	w, r, p := hordeFight(t)
	if err := w.AddPlayer(2, "Ally", protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	w.Players[2].Dead = true
	p.Resources.Ordinary, p.Resources.MaxOrdinary, p.Resources.Heavy = 0, 5, 0
	p.Offer = w.rollOffer(p, "fountain_1")
	check := func(phase protocol.WavePhase, number int) {
		t.Helper()
		v := w.Snapshot().Wave
		if v.Phase != phase || v.Number != number || v.Total != 3 || v.RoomID != r.ID {
			t.Fatal(v)
		}
		w.RemovePlayer(1)
		if err := w.AddPlayer(1, "Hero", protocol.Cleric); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(w.Snapshot().Wave, v) || !w.Players[2].Dead {
			t.Fatal("reconnect changed combat")
		}
		if phase == protocol.WaveComplete {
			return
		}
		if r.State != dungeon.RoomActive || p.Resources.Ordinary != 0 || w.Snapshot().WaitingForReward {
			t.Fatal("premature clear")
		}
		for _, d := range w.Dungeon.RoomDoors(r) {
			if !d.Blocked() {
				t.Fatal("open gate")
			}
		}
		a := protocol.Action{Choice: 1, OfferToken: p.Offer.Token}
		if p.Offer.Choices[0].Skill != "" {
			a.Slot = protocol.SlotQ
		}
		if w.ChooseUpgrade(1, a) == nil {
			t.Fatal("reward during combat")
		}
	}
	starts, ends := 0, 0
	for i, n := range []int{4, 6, 8} {
		check(protocol.WaveWarning, i+1)
		if len(w.wave.Warnings) != n || w.wave.NextTick != w.Tick+30 {
			t.Fatal(w.wave)
		}
		swarmSteps(w, 29)
		check(protocol.WaveWarning, i+1)
		swarmSteps(w, 1)
		check(protocol.WaveActive, i+1)
		rats, skulls := 0, 0
		for _, e := range w.Enemies {
			if e.Dead {
				continue
			}
			switch e.Kind {
			case protocol.BoneRat:
				rats++
			case protocol.ExplodingSkull:
				skulls++
			}
			w.damageEnemy(e, 1000, 1)
		}
		if rats != 4+i || skulls != i || len(w.wave.Warnings) != 0 || p.Resources.HP != p.Resources.MaxHP {
			t.Fatal(rats, skulls)
		}
		swarmSteps(w, 1)
		if i < 2 {
			check(protocol.WavePause, i+2)
			if w.wave.NextTick != w.Tick+60 || len(w.wave.Warnings) != 0 {
				t.Fatal(w.wave)
			}
			swarmSteps(w, 59)
			check(protocol.WavePause, i+2)
			swarmSteps(w, 1)
		} else {
			swarmSteps(w, 5)
			check(protocol.WaveComplete, 3)
			if p.Resources.Ordinary != 2 || p.Resources.MaxOrdinary != 5 || p.Resources.Heavy != 0 || r.State != dungeon.RoomCleared {
				t.Fatal("missing recovery")
			}
			chooseFirstReward(t, w, p)
			for _, d := range w.Dungeon.RoomDoors(r) {
				if d.Blocked() {
					t.Fatal("locked")
				}
			}
		}
		for _, e := range w.DrainEvents() {
			switch e.Kind {
			case protocol.EventCombatStart:
				starts++
			case protocol.EventCombatEnd:
				ends++
			}
		}
		wantEnds := 0
		if i == 2 {
			wantEnds = 1
		}
		if starts != 1 || ends != wantEnds {
			t.Fatal(starts, ends)
		}
	}
}

func TestHordeBlockedWarnings(t *testing.T) {
	w, _, p := hordeFight(t)
	for i := 0; i < config.HordeRetries; i++ {
		p.Position = w.wave.Warnings[0]
		swarmSteps(w, config.HordeWarning)
		if w.wave.Phase != protocol.WaveWarning || slices.Contains(w.wave.Warnings, p.Position) || len(w.Enemies) > 0 {
			t.Fatal(w.wave)
		}
	}
	points := w.wave.Warnings
	if len(points) != 4+protocol.MaxParty {
		t.Fatal(points)
	}
	for i, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian} {
		if err := w.AddPlayer(protocol.EntityID(i+2), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	for id, hero := range w.Players {
		hero.Position = points[id-1]
	}
	swarmSteps(w, config.HordeWarning)
	if len(w.Enemies) != 4 || w.wave.Phase != protocol.WaveActive {
		t.Fatal("blocked forever")
	}
	for _, e := range w.Enemies {
		if !slices.Contains(points[protocol.MaxParty:], e.Position) {
			t.Fatal("unsafe or unannounced")
		}
	}
}

func TestHordeLastBlastWipe(t *testing.T) {
	w, r, p := hordeFight(t)
	swarmSteps(w, 30)
	for range 2 {
		for _, e := range w.Enemies {
			if !e.Dead {
				w.damageEnemy(e, 1000, 1)
			}
		}
		swarmSteps(w, 91)
	}
	var last *Enemy
	for _, e := range w.Enemies {
		if e.Dead {
			continue
		}
		if last == nil && e.Kind == protocol.ExplodingSkull {
			last = e
			continue
		}
		w.damageEnemy(e, 1000, 1)
	}
	if last == nil {
		t.Fatal("missing skull")
	}
	p.Position = last.Position.Add(protocol.Vec2{X: 1})
	p.Resources.HP = 1
	swarmSteps(w, 1+config.SkullWindupTicks)
	if !last.Dead || !w.Defeat || r.State == dungeon.RoomCleared {
		t.Fatal(last, w.Defeat)
	}
	for _, e := range w.DrainEvents() {
		if e.Kind == protocol.EventCombatEnd {
			t.Fatal("clear on wipe")
		}
	}
}

func TestMazeHordeReserves(t *testing.T) {
	g, err := dungeon.GenerateMaze(1)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 1, g.Layout)
	r := w.Dungeon.Room("m46")
	for i, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric} {
		if err := w.AddPlayer(protocol.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	w.startRoom(r)
	w.wave.Number = 3
	points := r.Waves[2].Points
	for id, h := range w.Players {
		h.Position = points[id-1]
	}
	w.warnWave(r, config.HordeRetries)
	if len(w.wave.Warnings) != 11+protocol.MaxParty {
		t.Fatal(w.wave)
	}
	for id, h := range w.Players {
		h.Position = w.wave.Warnings[id-1]
	}
	w.Tick = w.wave.NextTick
	w.advanceWave(r)
	if len(w.Enemies) != 11 {
		t.Fatal(w.wave)
	}
	for _, e := range w.Enemies {
		if !slices.Contains(points[2*protocol.MaxParty:], e.Position) {
			t.Fatal(e.Position)
		}
	}
	clear(w.Enemies)
	w.checkCombatEnd()
	w.startRoom(w.Dungeon.Room("m03"))
	if w.Snapshot().Wave.Phase != "" {
		t.Fatal("false wave signal")
	}
}
