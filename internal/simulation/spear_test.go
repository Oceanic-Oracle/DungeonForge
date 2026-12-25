package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func spearArena(t *testing.T) (*World, *Player, *Enemy, *Enemy) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Ariadne", p.Ranger); err != nil {
		t.Fatal(err)
	}
	r := w.Dungeon.Room("spears")
	h := w.Players[1]
	h.RoomID, h.Position = r.ID, r.Bounds.Center().Add(p.Vec2{Y: 3.6})
	w.startRoom(r)
	s := w.Snapshot()
	if len(s.Enemies) != 2 || s.Enemies[0].HP != 70 || s.Enemies[0].Kind != p.Spearman {
		t.Fatal(s.Enemies)
	}
	return w, h, w.Enemies[s.Enemies[0].ID], w.Enemies[s.Enemies[1].ID]
}
func TestSpearContact(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		distance    float32
		hit         bool
	}{
		{"thrust", "thrust", 2.5, true}, {"side", "thrust", 2, false}, {"graze", "thrust", 2, true}, {"rear", "sweep", 1, false}, {"close", "sweep", 1, true}, {"long", "spear_lunge", 3.69, true}, {"wall", "thrust", 2, false}, {"dash", "thrust", 2, false}, {"brace", "brace", 3, true}, {"withdraw", "brace", 3, false}, {"immune", "brace", 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h, e, m := spearArena(t)
			m.Dead = true
			dir := p.Vec2{Y: 1}
			h.Position = e.Position.Add(dir.Mul(tc.distance))
			if tc.state == "brace" {
				h.Velocity = dir.Mul(-3)
			}
			w.updateSpear(e, h, config.FixedDelta)
			if e.State != tc.state {
				t.Fatal(e.State)
			}
			wind, n := config.SpearTiming(e.State)
			hp := h.Resources.HP
			switch tc.name {
			case "side":
				h.Position.X += 1.05 // entire body clears the real blade
			case "graze":
				h.Position.X += .65 // old centre-line test falsely missed this physical overlap
			case "rear":
				h.Position = e.Position.Sub(dir)
			case "wall":
				door := w.Dungeon.Doors[w.Dungeon.Room(e.RoomID).DoorIDs[0]]
				door.Closed = true
				e.StrikeDirection = door.Inward
				e.Position = door.Position.Sub(door.Inward)
				h.Position = door.Position.Add(door.Inward)
			case "dash":
				h.Input.Move = dir.Mul(-1)
				if err := w.dash(h); err != nil {
					t.Fatal(err)
				}
				if h.Position.Y >= e.Position.Y {
					t.Fatal("did not cross")
				}
			case "brace", "withdraw", "immune":
				h.Position = e.Position.Add(dir.Mul(2.4))
				if tc.name == "withdraw" {
					h.Velocity = dir
				}
				if tc.name == "immune" {
					h.InvulnerableUntil = float32(wind+1) * config.FixedDelta
				}
			}
			for i := 1; i < wind+n; i++ {
				w.Tick = uint64(i)
				w.Time = float32(i) * config.FixedDelta
				w.updateSpear(e, h, config.FixedDelta)
				w.resolveSpears()
				if i < wind && hp != h.Resources.HP {
					t.Fatal("early hit")
				}
			}
			want := hp
			if tc.hit {
				want -= e.Damage
			}
			if h.Resources.HP != want {
				t.Fatalf("hp %v want %v", h.Resources.HP, want)
			}
		})
	}
}
func TestSpearSolidWall(t *testing.T) {
	w, h, e, m := spearArena(t)
	m.Dead = true
	h.Position = e.Position.Add(p.Vec2{Y: 2})
	w.updateSpear(e, h, config.FixedDelta)
	if e.State != "thrust" {
		t.Fatal(e.State)
	}
	// Split the floor after windup, leaving a solid gap between valid positions.
	r := w.Dungeon.Room(e.RoomID)
	far := r.Bounds
	r.Bounds.Max.Y = e.Position.Y + .8
	far.Min.Y = e.Position.Y + 1.2
	w.Dungeon.Rooms = append(w.Dungeon.Rooms, &dungeon.Room{ID: "behind", Bounds: far})
	if !w.Dungeon.CanOccupy(e.Position, e.Radius) || !w.Dungeon.CanOccupy(h.Position, .5) || w.Dungeon.LineClear(e.Position, h.Position) {
		t.Fatal("invalid wall fixture")
	}
	hp := h.Resources.HP
	wind, n := config.SpearTiming(e.State)
	w.Tick = e.PhaseTick + uint64(wind+n-1)
	w.resolveSpears()
	if h.Resources.HP != hp {
		t.Fatal("hit through wall")
	}
}

func TestSpearPairPassage(t *testing.T) {
	w, h, a, b := spearArena(t)
	r := w.Dungeon.Room(a.RoomID)
	door := w.Dungeon.Doors[r.DoorIDs[0]]
	door.Closed = false
	h.Position = door.Position.Sub(door.Inward.Mul(1))
	a.Position = door.Position.Add(door.Inward.Mul(.9))
	b.Position = a.Position.Add(door.Inward.Mul(1.1))
	var first, second bool
	for range 90 {
		w.Tick++
		w.updateEnemies(config.FixedDelta)
		w.resolveEnemyCollisions()
		_, x := config.SpearTiming(a.State)
		_, y := config.SpearTiming(b.State)
		if x*y != 0 {
			t.Fatal("overlap")
		}
		if x > 0 {
			first = true
		}
		if y > 0 && first {
			second = true
		}
		if a.Position.Distance(b.Position) < 1 {
			t.Fatal("crowded")
		}
	}
	if !second {
		t.Fatal("did not alternate", a.State, b.State, a.Position, b.Position)
	}
}
