package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestPowerShotLight(t *testing.T) {
	saved := motion.reduced
	defer func() { motion.reduced = saved }()
	var b skillLightBatch
	camera := rl.Camera3D{Position: v3(0, 6, 9), Up: v3(0, 1, 0)}
	for _, reduced := range []bool{false, true} {
		motion.reduced = reduced
		b.begin(camera)
		b.powerTrail(point3{}, v3(-1, 0, 0), v3(0, 0, 1), .6)
		for _, q := range b.quads {
			if reduced && (q.mask == lightFeather || q.mask == lightStar) {
				t.Fatal("moving detail in reduced motion")
			}
			if q.mask != lightRay {
				continue
			}
			// The camera-facing width can overhang the centerline.
			for i := range 2 {
				x := (q.corners[i].X + q.corners[3-i].X) / 2
				if x < -.601 || x > .001 {
					t.Fatal("trail extends beyond launch or tip", x)
				}
			}
		}
		for _, radius := range []float32{0, 2.5} {
			a := p.Area{Direction: p.Vec2{X: 1}, Radius: radius, Until: 4.35}
			b.begin(camera)
			b.powerImpact(a, 4.1)
			ripple, sparks := false, false
			for _, q := range b.quads {
				ripple = ripple || q.mask == lightRipple
				sparks = sparks || q.mask == lightSpark
			}
			if len(b.quads) == 0 || ripple != (radius > 0) || sparks == reduced {
				t.Fatalf("radius %g, reduced %t: ripple %t, sparks %t", radius, reduced, ripple, sparks)
			}
			b.begin(camera)
			b.powerImpact(a, a.Until)
			if len(b.quads) != 0 {
				t.Fatal("impact still visible after expiry")
			}
		}
	}
}
