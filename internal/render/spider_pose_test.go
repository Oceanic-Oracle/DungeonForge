package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"testing"
)

func TestSpiderFeetAndSilhouette50B(t *testing.T) {
	e := p.EnemyState{Kind: p.CaveSpider, Position: p.Vec2{X: 10, Y: -8}, Velocity: p.Vec2{X: 1}}
	e.Aim = e.Position.Add(p.Vec2{X: 1})
	for _, voxel := range []bool{false, true} {
		total := 0
		for i, g := range carveSpider(voxel) {
			if len(g.vertices) == 0 || len(g.vertices)%9 != 0 {
				t.Fatal(voxel, i)
			}
			total += len(g.vertices) / 9
			for _, v := range g.vertices {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatal("nonfinite")
				}
			}
		}
		for _, n := range []p.Vec2{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}} {
			e.Aim = e.Position.Add(n.Perp())
			e.Velocity = n.Perp()
			for i := 0; i <= 30; i++ {
				u := float32(i) / 30
				pose := p.SpiderPose{Normal: n, Grip: u, Lift: .64*u + .28*float32(math.Sin(math.Pi*float64(u))), Gait: 2}
				m := spiderBasis(e, pose, voxel)
				surface := float32(.235)
				if voxel {
					surface = .125
				}
				wall := e.Position.Sub(n.Mul(.565))
				for j := range 4 {
					for _, side := range []float32{-1, 1} {
						leg := spiderLegAt(j, side, .43, 0, 0, e, pose)
						foot := rl.Vector3Transform(leg.toe, m)
						if foot.Y < -.02 {
							t.Fatalf("foot below floor voxel=%v u=%.2f y=%.3f", voxel, u, foot.Y)
						}
						if i == 30 && foot.Y > 2.09 {
							t.Fatalf("claw above voxel wall cap: %.3f", foot.Y)
						}
						if i == 30 && leg.toe.Y < .03 {
							dist := (p.Vec2{X: foot.X, Y: foot.Z}).Sub(wall).Dot(n)
							if dist < surface-.001 || dist > surface+.034 {
								t.Fatalf("detached planted claw voxel=%v %.3f surface %.3f", voxel, dist, surface)
							}
						}
					}
				}
			}
		}
		t.Logf("voxel=%v %d triangles (seven instanced sculpted pieces), four wall orientations /31 transitions", voxel, total)
	}
}
