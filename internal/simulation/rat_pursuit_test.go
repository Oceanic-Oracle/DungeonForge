package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestRatPursuit(t *testing.T) {
	for _, start := range []float32{.83, .9, 1, 1.1, 1.3, 1.5, 1.6, 2.1, 3, 6} {
		w, p, e := swarmFight(t, protocol.BoneRat)
		w.Dungeon.Room(e.RoomID).Bounds.Max.X = 100
		w.Dungeon.Props = nil
		p.Position.X = e.Position.X + start
		var first, decision uint64
		var chosen, contact, resolved float32
		var state string
		hits := 0
		for range 180 {
			p.Input.Move.X = 1
			p.InputAge = 0
			hp := p.Resources.HP
			swarmSteps(w, 1)
			d := p.Position.Distance(e.Position)
			if decision == 0 && e.ImpactTick != 0 {
				decision, chosen, state = w.Tick, d, e.State
			}
			if decision != 0 && resolved == 0 && e.State == "recover" {
				resolved = d
			}
			if p.Resources.HP < hp {
				if first == 0 {
					first, contact = w.Tick, d
				}
				hits++
			}
		}
		t.Logf("start %.2f %s@%d %.3fm end %.3fm first %d (%.2fs) %.3fm hits %d", start, state, decision, chosen, resolved, first, float32(first)*config.FixedDelta, contact, hits)
		if state != "spring" || first == 0 || first > decision+config.RatWindupTicks+config.RatFlightTicks || hits < 2 || contact < config.PlayerRadius+e.Radius-.001 || contact > config.PlayerRadius+e.Radius+.001 {
			t.Errorf("missed first contact from %.2f", start)
		}
		if start <= 1.5 && (decision != 3 || first != decision+config.RatWindupTicks+config.RatShortFlightTicks) {
			t.Errorf("late short spring from %.2f", start)
		}
	}
}

func TestRatShortSpring(t *testing.T) {
	for _, mode := range []string{"turn", "dash", "wall", "corner", "pack", "root"} {
		t.Run(mode, func(t *testing.T) {
			w, p, e := swarmFight(t, protocol.BoneRat)
			r := w.Dungeon.Room(e.RoomID)
			w.Dungeon.Props = nil
			if mode == "wall" || mode == "corner" {
				p.Position.Y = r.Bounds.Max.Y - config.PlayerRadius - .01
				e.Position.Y = p.Position.Y
				e.Position.X = -6
				p.Position.X = -5
			}
			if mode == "corner" {
				p.Position.X = r.Bounds.Max.X - 2
				e.Position.X = p.Position.X - 1
			}
			if mode == "pack" {
				for _, side := range []float32{-1, 1} {
					other := *e
					other.ID = w.newID()
					other.Position.Y += side * .75
					w.Enemies[other.ID] = &other
				}
			}
			var point, origin protocol.Vec2
			var start, impact uint64
			launches := 0
			for range 24 {
				p.InputAge = 0
				p.Input.Move = protocol.Vec2{X: 1}
				if start != 0 && w.Tick >= start+3 {
					switch mode {
					case "turn":
						p.Input.Move = protocol.Vec2{Y: 1}
					case "dash":
						if w.Tick == start+3 {
							p.Aim = protocol.Vec2{Y: 1}
							if err := w.dash(p); err != nil {
								t.Fatal(err)
							}
						}
					case "root":
						e.RootUntil = 5
					}
				}
				swarmSteps(w, 1)
				for _, a := range w.Enemies {
					if !w.Dungeon.CanOccupy(a.Position, a.Radius) || a.Position.Distance(p.Position) < config.PlayerRadius+a.Radius-.001 {
						t.Fatal("collision", w.Tick, a.Position, p.Position)
					}
					if a.ImpactTick != 0 && a.PhaseTick == w.Tick {
						launches++
					}
				}
				if start == 0 && e.ImpactTick != 0 {
					start, impact, point, origin = e.PhaseTick, e.ImpactTick, e.SwarmPoint, e.Position
					if !shortSpring(e) || point.Distance(origin) > 2.75 {
						t.Fatal("unbounded spring", e)
					}
				}
				if start != 0 && w.Tick < impact && (mode == "turn" || mode == "dash") && e.SwarmPoint != point {
					t.Fatal("retargeted", w.Tick)
				}
				if start != 0 && w.Tick <= start+config.RatWindupTicks && e.Position != origin {
					t.Fatal("early launch")
				}
				if impact != 0 && w.Tick == impact {
					break
				}
			}
			hit := p.Resources.HP < p.Resources.MaxHP
			if start == 0 || hit != (mode == "wall" || mode == "corner" || mode == "pack") || mode == "pack" && launches < 2 {
				t.Fatal(start, hit, launches)
			}
		})
	}
}
