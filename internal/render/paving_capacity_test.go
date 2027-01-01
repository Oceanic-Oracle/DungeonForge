package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"slices"
	"testing"
)

// Compare the building blocks, not GPU handles: for a fixed rectangle/variant
// shearing the world transform must not alter any local attributes.
func TestPavingCapacityAndLocalGeometry(t *testing.T) {
	for _, tc := range []struct {
		name         string
		width, depth float32
		variant      int
		seal         bool
	}{
		{"narrow passage", 1.21, 17.4, 0, false}, {"seal boundary", 6, 4.1, 2, true},
		{"first sealed width", 6.0001, 4.1, 2, true}, {"large plain room", 27.5, 22, 17, false},
		{"late chapter seal", 25.5, 21.5, 38, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bounds := dungeon.Rect{Max: protocol.Vec2{X: tc.width, Y: tc.depth}}
			a := pavingSculpture(bounds, tc.variant, tc.seal)
			n := len(a.vertices) / 3
			if n < 36 || n%3 != 0 || len(a.vertices) != 3*n || len(a.normals) != 3*n || len(a.texcoords) != 2*n || len(a.paint) != 4*n {
				t.Fatalf("invalid floor attributes, vertices=%d", n)
			}
			// Ordinary nondegenerate floors should fill exactly the four allocations.
			// Detect both under-reservation (a grown backing store) and excess capacity.
			if cap(a.vertices) != 3*n || cap(a.normals) != 3*n || cap(a.texcoords) != 2*n || cap(a.paint) != 4*n {
				t.Fatalf("capacity does not match final vertex count %d (pos=%d normals=%d uv=%d color=%d)", n, cap(a.vertices), cap(a.normals), cap(a.texcoords), cap(a.paint))
			}
			bounds.ShiftX = 2.375 // shear is applied by the draw transform, never baked into the paving
			b := pavingSculpture(bounds, tc.variant, tc.seal)
			if !slices.Equal(a.vertices, b.vertices) || !slices.Equal(a.normals, b.normals) || !slices.Equal(a.texcoords, b.texcoords) || !slices.Equal(a.paint, b.paint) {
				t.Fatal("baked a world-space change into local paving geometry")
			}
			if tc.width == 6 {
				c := pavingSculpture(bounds, tc.variant, false)
				if !slices.Equal(a.vertices, c.vertices) || !slices.Equal(a.paint, c.paint) {
					t.Fatal("drew a seal on the existing minimum-width boundary")
				}
			}
		})
	}
}
