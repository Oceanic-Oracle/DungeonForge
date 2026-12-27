package render

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestGhoulPhaseBoundaries(t *testing.T) {
	const (
		takeoff = 100 + config.GhoulWindup
		bite    = takeoff + config.GhoulFlight
		first   = 100 + config.GhoulClawTicks
		second  = first + config.GhoulReturnTicks
	)
	for _, tc := range []struct {
		from, to                 string
		start, end, next, impact uint64
	}{
		{"bite_ready", "leap", 100, takeoff, 100, bite},
		{"leap", "land", 100, bite, bite, 0},
		{"land", "recover", bite, bite + 13, bite + 13, 0},
		{"claw", "claw_return", 100, first, first, second},
		{"claw_return", "rake_end", first, second, second, 0},
		{"rake_end", "recover", second, second + config.GhoulReturnTicks, second + config.GhoulReturnTicks, 0},
		{"devour", "recover", 100, 100 + config.GhoulDevourTicks, 100 + config.GhoulDevourTicks, 0},
	} {
		t.Run(tc.from, func(t *testing.T) {
			e := p.EnemyState{State: tc.from, PhaseTick: tc.start, ImpactTick: tc.end, Velocity: p.Vec2{X: 15}}
			sample := func() (ghoulBody, [2]ghoulChain, [2]ghoulChain) {
				at := float64(tc.end)
				m := ghoulMotionAt(e, at)
				b := ghoulBodyAt(m, swarmPose{}, at, 42)
				var arms, legs [2]ghoulChain
				for i := range 2 {
					arms[i] = ghoulArm(b, m, 1.3, i)
					legs[i] = ghoulLeg(b, m, swarmPose{}, i)
				}
				return b, arms, legs
			}
			body, arms, legs := sample()
			e.State, e.PhaseTick, e.ImpactTick = tc.to, tc.next, tc.impact
			next, a, l := sample()
			if body != next || arms != a || legs != l {
				t.Fatalf("pose jumped from %s to %s at tick %d", tc.from, tc.to, tc.end)
			}
		})
	}
}

func TestGhoulSideStepAndStop(t *testing.T) {
	g := PrimitiveGeometry{}
	e := p.EnemyState{Kind: p.Ghoul, State: "move", Velocity: p.Vec2{X: 4.8}}
	var face swarmPose
	var last point3
	for step := 0; step <= 140; step++ {
		e.Position.X = float32(step) * ghoulStride / 100
		e.Aim = e.Position.Add(p.Vec2{Y: 1})
		tick := float64(step) * .135
		face = g.swarmFacing(e, tick)
		if step < 100 {
			continue
		}
		body := ghoulBodyAt(ghoulMotion{}, face, tick, 1)
		left := ghoulLeg(body, ghoulMotion{}, face, 0)
		right := ghoulLeg(body, ghoulMotion{}, face, 1)
		if left.end.Z-right.end.Z < .38 {
			t.Fatalf("feet crossed during sidestep at %.3f", face.gait)
		}
		world := rl.Vector3Add(v3(e.Position.X, 0, 0), rl.Vector3Scale(left.end, ghoulScale))
		if step > 100 && step <= 135 && rl.Vector3Distance(last, world) > .0001 {
			t.Fatalf("support foot slid at %.3f: %v to %v", face.gait, last, world)
		}
		last = world
	}
	e.State, e.Velocity = "claw", p.Vec2{}
	stop := g.swarmFacing(e, face.tick+.25)
	if stop.course != face.course || stop.gait != face.gait || stop.walk >= 1 || stop.walk <= 0 {
		t.Fatalf("lost stride on stop: %+v to %+v", face, stop)
	}
}

func TestGhoulInterruptedFall(t *testing.T) {
	g := PrimitiveGeometry{}
	e := p.EnemyState{ID: 1, Kind: p.Ghoul, State: "move", Velocity: p.Vec2{X: 4.8}, Aim: p.Vec2{X: 4}}
	for i := range 6 {
		e.Position.X = float32(i) * .16
		g.ghoulFrame(e, float64(i))
	}
	e.Dead, e.State, e.PhaseTick, e.Velocity = true, "dead", 6, p.Vec2{}
	a, _ := g.ghoulFrame(e, 6)
	b, _ := g.ghoulFrame(e, 6)
	if a.walk == 0 || a != b {
		t.Fatal("lost running pose between shadow and colour passes")
	}
	e.Dead, e.State, e.PhaseTick, e.Velocity = false, "leap", 10, p.Vec2{X: 15}
	_, flight := g.ghoulFrame(e, 29)
	e.Dead, e.State, e.PhaseTick, e.Velocity = true, "dead", 30, p.Vec2{}
	for range 2 {
		_, start := g.ghoulFrame(e, 30)
		if flight.lift == 0 || flight != start {
			t.Fatalf("interrupted leap jumped from %+v to %+v", flight, start)
		}
	}
	_, mid := g.ghoulFrame(e, 33)
	_, ground := g.ghoulFrame(e, 36)
	g.ghoulFrame(e, 45)
	if mid.lift <= 0 || mid.lift >= flight.lift || ground.lift != 0 || len(g.poses) != 0 {
		t.Fatal("interrupted fall failed to settle")
	}
}

func TestGhoulFloorClearance(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		parts := carveGhoul(voxel)
		for _, state := range []string{"move", "bite_ready", "leap", "land", "claw", "claw_return", "rake_end", "devour", "dead"} {
			e := p.EnemyState{State: state, Dead: state == "dead", ImpactTick: config.GhoulClawTicks, Velocity: p.Vec2{X: 15}}
			if state == "claw_return" {
				e.ImpactTick = config.GhoulReturnTicks
			}
			for j := 0; j <= 4*config.GhoulDevourTicks; j++ {
				tick := float64(j) / 4
				face := swarmPose{}
				if state == "move" {
					face.gait = tick * 4.8 / (p.TickRate * ghoulStride)
					face.walk = 1
				}
				if state == "leap" && tick < config.GhoulWindup {
					continue
				}
				m := ghoulMotionAt(e, tick)
				b := ghoulBodyAt(m, face, tick, 1)
				check := func(part int, transform rl.Matrix) {
					v := parts[part].vertices
					for i := 0; i < len(v); i += 3 {
						y := jointPoint(transform, v[i], v[i+1], v[i+2]).Y*ghoulScale + m.lift
						if math.IsNaN(float64(y)) || y < -.001 {
							t.Fatalf("voxel=%v, %s at %.2f, part %d height %.4f", voxel, state, tick, part, y)
						}
					}
				}
				for i := range 2 {
					check(ghFoot, ghoulLeg(b, m, face, i).tip)
					check(ghLeftClaw+i, ghoulArm(b, m, 1, i).tip)
				}
			}
		}
	}
}
