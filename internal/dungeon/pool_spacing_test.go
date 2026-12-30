package dungeon

import (
	"math"
	"testing"
)

func TestPoolShoreSpacing(t *testing.T) {
	// Sample twice as densely as the rendered shoreline.
	for layout := range PoolLayouts {
		pools := Pools(layout)
		for i, q := range pools {
			for j := range 256 {
				a := float64(j) * math.Pi / 128
				x := q.X + q.Width*q.Radius(a)*float32(math.Cos(a))
				y := q.Y + q.Depth*q.Radius(a)*float32(math.Sin(a))
				for k, other := range pools {
					if i == k {
						continue
					}
					for _, dx := range []float32{-.12, 0, .12} {
						for _, dy := range []float32{-.12, 0, .12} {
							if other.Contains(x+dx, y+dy) {
								t.Fatalf("layout %d pools %d and %d too close at %.2f, %.2f", layout, i, k, x, y)
							}
						}
					}
				}
			}
		}
	}
}
