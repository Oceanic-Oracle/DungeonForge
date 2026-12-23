package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"math"
	"testing"
	"time"
)

// Isolate the mark from ordinary arrows, keeping the input, movement, collision
// and snapshot code. The comparison cue is the same animation time in both builds.
func TestThunderInput(t *testing.T) {
	for _, mode := range []string{"reverseTick", "stopTick", "reverse", "still", "straight", "circle", "dash", "net", "slow", "cover", "90", "180", "walk"} {
		for _, delay := range []int{0, 3, 5, 7} {
			if delay != 0 && mode != "90" && mode != "180" && mode != "walk" {
				continue
			}
			w, h, e := swarmFight(t, p.SkeletonArcher)
			w.Dungeon.Props = nil
			c := e.Position
			room := w.Dungeon.Room(e.RoomID)
			room.Bounds.Min = c.Sub(p.Vec2{X: 19, Y: 19})
			room.Bounds.Max = c.Add(p.Vec2{X: 19, Y: 19})
			e.trait = p.ThunderMark
			e.nextMark = 120
			e.Position = c.Add(p.Vec2{Y: -5})
			h.Position = c
			if mode == "cover" {
				w.Dungeon.Props = []dungeon.Prop{{Position: c.Add(p.Vec2{X: .69}), Radius: .12}}
			}
			interp := view.NewInterpolator()
			cue, hit := 0, 0
			var center p.Vec2
			var dist, contact, damage float32
			for tick := 116; tick <= 156; tick++ {
				now := time.Unix(0, int64(tick)*int64(time.Second)/30)
				if tick%2 == 0 {
					interp.Add(w.Snapshot(), now)
				}
				if cue == 0 && interp.Sample(h.ID, now).SwarmTick >= 138 {
					cue = tick
				}
				turn := cue > 0 && tick >= cue+delay
				var move p.Vec2
				switch mode {
				case "reverseTick", "stopTick", "reverse", "straight", "90", "180", "dash":
					if tick >= 120 {
						move.X = 1
					}
					if mode == "reverse" && tick >= 136 || mode == "reverseTick" && tick == 137 {
						move.X = -1
					}
					if mode == "stopTick" && tick == 137 {
						move.X = 0
					}
					if turn {
						switch mode {
						case "90", "dash":
							move = p.Vec2{Y: 1}
						case "180":
							move.X = -1
						}
					}
				case "circle":
					angle := float64(tick-120) * .075
					move = p.Vec2{X: float32(math.Cos(angle)), Y: float32(math.Sin(angle))}
				case "walk", "cover", "slow", "net":
					if turn {
						move.X = 1
					}
				}
				if mode == "cover" && turn {
					switch {
					case tick < 144:
						move = p.Vec2{Y: 1}
					case tick < 152:
						move = p.Vec2{X: 1}
					case tick < 156:
						move = p.Vec2{Y: -1}
					default:
						move = p.Vec2{}
					}
				}
				if err := w.ApplyInput(h.ID, p.Input{Move: move, Sequence: uint32(tick)}); err != nil {
					t.Fatal(err)
				}
				if tick == 140 && mode == "dash" {
					if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionDash, Sequence: 1}); err != nil {
						t.Fatal(err)
					}
				}
				if tick == 119 && (mode == "slow" || mode == "net") {
					kind := p.Slow
					if mode == "net" {
						kind = p.Root
					}
					w.applyCondition(h, kind, 50, 2*p.TickRate)
				}
				w.Tick = uint64(tick + 1)
				w.Time = float32(w.Tick) * config.FixedDelta
				w.updatePlayers(config.FixedDelta)
				hp := h.Resources.HP
				w.resolveTraits()
				prev := center
				if len(e.areas) > 0 {
					center = e.areas[0].Position
				}
				if w.Tick == 138 && (mode == "straight" || mode == "reverseTick" || mode == "reverse" || mode == "stopTick") {
					lead := center.X - h.Position.X
					t.Log(mode, "shift", prev.Distance(center), "lead", lead)
					if !e.areas[0].Locked || mode != "reverse" && (prev.Distance(center) > .18 || lead < 1.55) || mode == "reverse" && lead > -1.55 {
						t.Fatal(mode, lead)
					}
				}
				if w.Tick == 156 {
					dist = -1
					if len(e.areas) > 0 {
						dist = center.Distance(h.Position)
					}
				}
				if hp != h.Resources.HP {
					hit = int(w.Tick)
					contact = center.Distance(h.Position)
					damage = hp - h.Resources.HP
				}
			}
			want := mode == "reverseTick" || mode == "stopTick" || mode == "reverse" || mode == "still" || mode == "straight" || (mode == "90" || mode == "walk") && delay >= 5 || mode == "180" && delay == 7
			if cue != 140 || want && (hit != 156 || damage != 24) || !want && hit != 0 || mode == "straight" && math.Abs(float64(dist-1.56)) > .001 || (mode == "net" || mode == "slow") != (dist < 0) {
				t.Error("unexpected outcome", mode, delay, dist, hit)
			}
			t.Logf("%s +%d cue=%d impact=%.3f hit=%d d=%.3f dmg=%.0f", mode, delay, cue, dist, hit, contact, damage)
		}
	}
}

// Exercise the whole cast with 15 Hz input and snapshots, losing one snapshot
// across the first small impact. No actions, mana, spells or dash.
func TestStormWalk(t *testing.T) {
	for _, mode := range []string{"still", "straight", "turn", "wall", "net", "netTurn", "reverseTick"} {
		w, h, e := swarmFight(t, p.SkeletonArcher)
		c := e.Position
		h.Position = c
		e.trait = p.ThunderMark
		e.nextMark = 120
		e.Position = c.Add(p.Vec2{Y: -5})
		room := w.Dungeon.Room(e.RoomID)
		room.Bounds.Min = c.Sub(p.Vec2{X: 19, Y: 19})
		room.Bounds.Max = c.Add(p.Vec2{X: 19, Y: 19})
		if mode == "wall" {
			room.Bounds.Max.X = c.X + .7
		}
		w.Dungeon.Props = nil
		interp := view.NewInterpolator()
		var hits []uint64
		var center p.Vec2
		for tick := 116; tick <= 332; tick++ {
			now := time.Unix(0, int64(tick)*int64(time.Second)/30)
			if tick%2 == 0 && tick != 178 {
				interp.Add(w.Snapshot(), now)
			}
			frame := interp.Sample(h.ID, now)
			if tick%2 == 0 || mode == "reverseTick" {
				var move p.Vec2
				switch mode {
				case "straight", "reverseTick":
					move.X = 1
					if mode == "reverseTick" && tick == 137 {
						move.X = -1
					}
				case "turn", "wall", "net", "netTurn":
					if mode == "netTurn" && frame.SwarmTick >= 204 {
						move.Y = 1
					} else if mode == "netTurn" && frame.SwarmTick >= 190 {
						move.X = -1
					} else if frame.SwarmTick >= 138 {
						move.Y = 1
					}
				}
				if err := w.ApplyInput(h.ID, p.Input{Sequence: uint32(tick), Move: move}); err != nil {
					t.Fatal(err)
				}
			}
			w.Tick = uint64(tick + 1)
			w.Time = float32(w.Tick) * config.FixedDelta
			w.updatePlayers(config.FixedDelta)
			if (mode == "net" || mode == "netTurn") && tick == 141 {
				w.applyCondition(h, p.Root, 50, 39)
			}
			hp := h.Resources.HP
			w.resolveTraits()
			if w.Tick == 138 {
				center = e.areas[0].Position
			}
			if w.Tick >= 138 && len(e.areas) > 0 && center != e.areas[0].Position {
				t.Fatal("moved center")
			}
			if h.Resources.HP < hp {
				if len(hits) > 0 && w.Tick-hits[len(hits)-1] < 18 {
					t.Fatal(hits, w.Tick)
				}
				hits = append(hits, w.Tick)
			}
		}
		loss := h.Resources.MaxHP - h.Resources.HP
		t.Log(mode, hits, loss)
		if len(e.areas) != 0 || loss != map[string]float32{"net": 9, "still": 51, "straight": 33, "reverseTick": 33}[mode] {
			t.Error(mode, loss)
		}
	}
}
