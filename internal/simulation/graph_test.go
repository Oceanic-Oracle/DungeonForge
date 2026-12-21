package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func graphParty(t *testing.T, n int) *World {
	w := layoutWorld(t, 42, dungeon.GraphLayout())
	for i, class := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric}[:n] {
		if err := w.AddPlayer(protocol.EntityID(i+1), string(class), class); err != nil {
			t.Fatal(err)
		}
	}
	return w
}
func TestGraphRoutes(t *testing.T) {
	for _, path := range []string{"safh", "sbcdfh", "sbcdfasbcdfgfh", "safdcbsafh"} {
		t.Run(path, func(t *testing.T) {
			w := graphParty(t, 1)
			p := w.Players[1]
			walk := func(x, y float32) {
				target := protocol.Vec2{X: x, Y: y}
				for i := 0; i < 300 && p.Position.Distance(target) > .01; i++ {
					delta := target.Sub(p.Position)
					p.Input.Move = delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
					p.InputAge = 0
					w.Step(config.FixedDelta)
					if w.inCombat() {
						for _, e := range w.Enemies {
							w.damageEnemy(e, 10000, p.ID)
						}
						p.Input.Move = protocol.Vec2{}
						w.Step(config.FixedDelta)
						if w.Victory {
							return
						}
					}
				}
				if p.Position.Distance(target) > .01 {
					t.Fatalf("blocked %v to %v", p.Position, target)
				}
			}
			for i, id := range path {
				r := w.Dungeon.Room(protocol.RoomID(string(id)))
				if id == 'f' {
					// Round the basin on its south-west side, keeping all turns on the floor.
					if path[i-1] == 'd' {
						walk(2, 52)
						walk(2, 50)
					} else if path[i-1] == 'g' {
						walk(-2, 52)
						walk(-2, 50)
					}
					walk(0, 50)
					if p.Level == 1 {
						if err := w.ActivateFountain(p.ID); err != nil {
							t.Fatal(err)
						}
						chooseFirstReward(t, w, p)
					} else {
						p.Resources.HP--
						hp := p.Resources.HP
						if w.ActivateFountain(p.ID) == nil || p.Resources.HP != hp {
							t.Fatal("repeat reward")
						}
					}
					switch path[i+1] {
					case 'h':
						walk(-2, 50)
						walk(-2, 54)
						walk(0, 54)
					case 'g':
						walk(-2, 50)
						walk(-2, 52)
					case 'd':
						walk(2, 50)
						walk(2, 52)
					}
				} else {
					c := r.Bounds.Center()
					walk(c.X, c.Y)
				}
				if !r.Visited || r.State != dungeon.RoomCleared {
					t.Fatal(id, r.State)
				}
			}
			if !w.Victory || p.Level != 2 || w.Dungeon.Room("g").Visited != (path == "sbcdfasbcdfgfh") {
				t.Fatal("wrong outcome")
			}
			seen := map[protocol.RoomID]bool{}
			for _, event := range w.DrainEvents() {
				if event.Kind == protocol.EventCombatStart {
					if seen[event.RoomID] {
						t.Fatal("repeated encounter")
					}
					seen[event.RoomID] = true
				}
			}
		})
	}
}
func TestGraphParty(t *testing.T) {
	w := graphParty(t, 3)
	d := w.Dungeon
	w.Players[1].Position = protocol.Vec2{X: 18.1}
	w.Players[2].Position = protocol.Vec2{Y: 18.1}
	w.Step(config.FixedDelta)
	if d.Room("b").State != dungeon.RoomActive || d.Room("a").Visited {
		t.Fatal("simultaneous entry")
	}
	for _, p := range w.Players {
		if p.RoomID != "b" || p.Position.X > 21 || !d.CanOccupy(p.Position, config.PlayerRadius) {
			t.Fatal("bad gather", p.Position)
		}
		for _, q := range w.Players {
			if p != q && p.Position.Distance(q.Position) < 2*config.PlayerRadius {
				t.Fatal("stacked")
			}
		}
	}
	for _, e := range w.Enemies {
		w.damageEnemy(e, 10000, 1)
	}
	w.Step(config.FixedDelta)
	p, q, c := w.Players[1], w.Players[2], w.Players[3]
	p.Position = protocol.Vec2{Y: 50}
	w.Step(config.FixedDelta)
	q.Position = protocol.Vec2{Y: 34.8}
	c.Position = protocol.Vec2{X: -17.2, Y: 52}
	if err := w.ActivateFountain(1); err != nil {
		t.Fatal(err)
	}
	if q.Position.Y < 36 || c.Position.X < -16 {
		t.Fatal("threshold", q.Position, c.Position)
	}
	c.Position.X = -14
	grantDash(c, "Legendary")
	c.Input.Move = protocol.Vec2{X: -1}
	if err := w.dash(c); err != nil {
		t.Fatal(err)
	}
	if c.Position.X < -16 || d.Room("g").Visited {
		t.Fatal("teleport")
	}
	for _, r := range d.Rooms {
		for _, door := range d.RoomDoors(r) {
			if door.Blocked() != (r.State == dungeon.RoomIdle) {
				t.Fatal(door.ID)
			}
		}
	}
	offer := p.Offer
	w.RemovePlayer(1)
	q.Position = protocol.Vec2{Y: 33.9}
	w.Step(config.FixedDelta)
	if d.Room("a").State != dungeon.RoomActive || c.Position.Y < 31 {
		t.Fatal("reverse gather")
	}
	if err := w.AddPlayer(4, string(protocol.Ranger), protocol.Ranger); err != nil {
		t.Fatal(err)
	}
	if p.Position.Distance(q.Position) < 2*config.PlayerRadius || p.RoomID != "a" || w.Snapshot().WaitingForReward || p.Offer != offer {
		t.Fatal("deferred")
	}
	for _, e := range w.Enemies {
		w.damageEnemy(e, 10000, 2)
	}
	w.Step(config.FixedDelta)
	if !w.Snapshot().WaitingForReward {
		t.Fatal("missing offer")
	}
	chooseFirstReward(t, w, p)
}

func TestGraphProjectiles(t *testing.T) {
	w := graphParty(t, 1)
	for _, gate := range w.Dungeon.StartExits() {
		for _, closed := range []bool{false, true} {
			gate.Closed = closed
			shot := w.spawnProjectile(protocol.Arrow, 1, false, gate.Position.Add(gate.Inward), gate.Inward.Mul(-1), 20, 1, .1, 2)
			w.updateProjectiles(.1)
			if (w.Projectiles[shot.ID] == nil) != closed {
				t.Fatal(gate.ID, closed)
			}
			delete(w.Projectiles, shot.ID)
		}
	}
}

func walkGraphHero(t *testing.T, w *World, p *Player, target protocol.Vec2) {
	t.Helper()
	for i := 0; i < 300 && p.Position.Distance(target) > .01; i++ {
		delta := target.Sub(p.Position)
		p.Input.Move = delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
		p.InputAge = 0
		w.Step(config.FixedDelta)
	}
	p.Input.Move = protocol.Vec2{}
	if p.Position.Distance(target) > .01 {
		t.Fatalf("blocked %v to %v", p.Position, target)
	}
}

func TestGraphReconnectDoor(t *testing.T) {
	for _, tc := range []struct {
		room   protocol.RoomID
		inward protocol.Vec2
	}{
		{"b", protocol.Vec2{X: 1}}, {"a", protocol.Vec2{Y: 1}},
	} {
		t.Run(string(tc.room), func(t *testing.T) {
			w := graphParty(t, 2)
			scout, guard := w.Players[1], w.Players[2]
			room := w.Dungeon.Room(tc.room)
			walkGraphHero(t, w, scout, tc.inward.Mul(17.1))
			if scout.RoomID != room.ID || room.State != dungeon.RoomIdle || !w.Dungeon.CanOccupy(scout.Position, config.PlayerRadius) {
				t.Fatal("expected walkable idle threshold")
			}
			w.RemovePlayer(1)
			walkGraphHero(t, w, guard, tc.inward.Mul(18.2))
			checkLocked := func() {
				t.Helper()
				if room.State != dungeon.RoomActive {
					t.Fatal("fight inactive")
				}
				for _, gate := range w.Dungeon.RoomDoors(room) {
					if !gate.Closed {
						t.Fatal("opened", gate.ID)
					}
				}
			}
			checkLocked()
			if w.Dungeon.CanOccupy(scout.Position, config.PlayerRadius) {
				t.Fatal("door did not cover saved position")
			}
			if err := w.AddPlayer(3, scout.Name, scout.Class); err != nil {
				t.Fatal(err)
			}
			scout = w.Players[3]
			start := scout.Position
			if !w.Dungeon.CanOccupy(start, config.PlayerRadius) || w.Dungeon.FindRoom(start) != room.ID || !w.clearOfDoors(start, room) || start.Distance(guard.Position) < 2*config.PlayerRadius {
				t.Fatal("unsafe rejoin", start)
			}
			checkLocked()
			for i := 0; i < 15; i++ {
				scout.Input.Move = tc.inward
				scout.InputAge = 0
				w.Step(config.FixedDelta)
			}
			if scout.Position.Sub(start).Dot(tc.inward) < 2 {
				t.Fatal("stuck", start, scout.Position)
			}
			checkLocked()
			starts := 0
			for _, event := range w.DrainEvents() {
				if event.Kind == protocol.EventCombatStart {
					starts++
				}
			}
			if starts != 1 {
				t.Fatal("combat starts", starts)
			}
		})
	}
}

func TestGraphReconnectPosition(t *testing.T) {
	for _, mode := range []string{"free", "occupied", "blocked"} {
		t.Run(mode, func(t *testing.T) {
			w := graphParty(t, 2)
			scout, guard := w.Players[1], w.Players[2]
			walkGraphHero(t, w, guard, protocol.Vec2{X: 18.2})
			saved := scout.Position
			w.RemovePlayer(1)
			switch mode {
			case "occupied":
				walkGraphHero(t, w, guard, saved)
			case "blocked":
				props := w.Dungeon.Props
				w.Dungeon.Props = append(props, dungeon.Prop{Position: guard.Position, Radius: 10})
				if err := w.AddPlayer(3, scout.Name, scout.Class); err == nil || w.saved[scout.Name] != scout || scout.ID != 1 || w.Players[3] != nil || scout.Position != saved {
					t.Fatal("failed placement lost saved player")
				}
				w.Dungeon.Props = props
			}
			if err := w.AddPlayer(3, scout.Name, scout.Class); err != nil {
				t.Fatal(err)
			}
			if w.Players[3] != scout || scout.Position.Distance(guard.Position) < 2*config.PlayerRadius || !w.Dungeon.CanOccupy(scout.Position, config.PlayerRadius) {
				t.Fatal("unsafe position", scout.Position)
			}
			if mode != "occupied" && scout.Position != saved {
				t.Fatal("moved from safe position", saved, scout.Position)
			}
		})
	}
}
