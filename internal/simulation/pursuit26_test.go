package simulation

import (
	p "dungeonforge/internal/protocol"
	"os"
	"testing"
)

func TestPursuitReport(t *testing.T) {
	if os.Getenv("DF_WAVES") == "" {
		t.Skip("comparison")
	}
	for seed := int64(1); seed <= 5; seed++ {
		m := studyMaze(seed)
		for _, party := range [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, auditClasses} {
			for _, mode := range []int{footwork, withDash} {
				wins, dashes := 0, 0
				for branch := range m.opening {
					r := m.runOpening(t, party, branch, mode)
					if r.won {
						wins++
					}
					for _, a := range r.rooms {
						dashes += a.dashes
					}
				}
				t.Log("walk", seed, party, mode, wins, len(m.opening), dashes)
			}
		}
	}
}
func TestPursuitClip(t *testing.T) {
	if os.Getenv("SWARM_TRACE") == "" {
		t.Skip("capture")
	}
	w, h, e := swarmFight(t, p.BoneRat)
	e.Position.X = -4
	h.Position.X = -1.85
	for range 60 {
		h.InputAge = 0
		h.Input.Move.X = 1
		swarmSteps(w, 1)
		if w.Tick%2 == 0 {
			saveSwarmFrame(t, w, "pursuit")
		}
	}
}
func TestRatApproachDistances(t *testing.T) {
	for _, d := range []float32{0, .5, 1.09, 1.11, 1.3, 1.75, 2, 3, 6} {
		for _, move := range []p.Vec2{{}, {X: -1}, {Y: 1}} {
			w, h, e := swarmFight(t, p.BoneRat)
			h.Position.X = d
			var peak float32
			for range 60 {
				h.InputAge = 0
				h.Input.Move = move
				if move.Y != 0 {
					h.Input.Move = h.Position.Sub(e.Position).Normalize().Perp()
				}
				swarmSteps(w, 1)
				peak = max(peak, e.Velocity.Length())
				if e.ImpactTick != 0 {
					if e.State != "bite" {
						t.Fatal(d, move, e.State)
					}
					t.Log(d, move, w.Tick, e.ImpactTick, peak)
					break
				}
			}
			if move == (p.Vec2{}) && e.State != "bite" {
				t.Fatal("no bite", d)
			}
		}
	}
}
func TestPursuitFlightAndReturn(t *testing.T) {
	for _, turn := range []bool{false, true} {
		w, h, e := swarmFight(t, p.BoneRat)
		h.Position.X = 2.15
		h.Input.Move.X = 1
		swarmSteps(w, 3)
		if e.State != "spring" {
			t.Fatal(e)
		}
		from := e.Position
		if turn {
			h.Input.Move.X = -1
		}
		for range 13 {
			h.InputAge = 0
			swarmSteps(w, 1)
			if e.State == "recover" {
				break
			}
		}
		if e.State != "recover" || h.Resources.HP != h.Resources.MaxHP-4 {
			t.Fatal(turn, e.State, h.Resources.HP)
		}
		travel := from.Distance(e.Position)
		if !turn && (travel < 1 || travel > 4.5) {
			t.Fatal(travel)
		}
		t.Log(turn, travel, w.Tick, e.Position.Distance(h.Position))
		swarmSteps(w, 9)
		if h.Resources.HP != h.Resources.MaxHP-4 {
			t.Fatal("double hit")
		}
	}
}

func TestSkullGroupEscape(t *testing.T) {
	for _, count := range []int{2, 3} {
		w, h, e := swarmFight(t, p.ExplodingSkull)
		w.Dungeon.Room(e.RoomID).Bounds.Max.X = 40
		w.Dungeon.Props = nil
		h.Resources.Mana = 0
		for i := 1; i < count; i++ {
			a := *e
			a.ID = w.newID()
			a.Position = h.Position.Add(p.Vec2{Y: float32(2*i - 3)})
			w.Enemies[a.ID] = &a
		}
		var impacts []uint64
		for range 180 {
			if w.Tick >= 18 {
				h.InputAge = 0
				h.Input.Move.X = 1
			}
			swarmSteps(w, 1)
			for _, a := range w.Enemies {
				if a.Dead && a.ImpactTick == w.Tick {
					if len(impacts) > 0 && w.Tick-impacts[len(impacts)-1] < 9 {
						t.Fatal("overlap")
					}
					impacts = append(impacts, w.Tick)
				}
			}
			if len(impacts) == count {
				break
			}
		}
		t.Log(count, impacts, h.Resources.MaxHP-h.Resources.HP)
		if len(impacts) != count || h.Resources.MaxHP-h.Resources.HP > float32(count-1)*30 {
			t.Fatal("no walking exit")
		}
	}
}
