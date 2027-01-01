package render

import (
	"math"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func finiteProp(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

// CPU assertions on the exact streams handed to UploadMesh. Regressions
// here include misplaced decor, broken UV/paint lengths, flipped normals,
// tiny/collapsed triangles, and excessively expensive repeated scenery.
func TestCryptPropMeshes(t *testing.T) {
	for _, tc := range []struct {
		name               string
		mesh               sculpture
		minY, maxY, radius float32
		budget             int
	}{
		{"fountain", springStone(), 0, 1.055, 1.28, 1200},
		{"prison cage", burialCage(), .2, 2.85, .422, 1500},
		{"brazier", forgeBrazier(), 0, 1.50, .35, 800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.mesh
			n := len(b.vertices) / 3
			if n == 0 || n%3 != 0 || n/3 > tc.budget || len(b.normals) != 3*n || len(b.texcoords) != 2*n || len(b.paint) != 4*n {
				t.Fatal("bad mesh buffers or triangle budget", n/3, tc.budget)
			}
			lo, hi, r := float32(100), float32(-100), float32(0)
			pos := func(i int) point3 { return v3(b.vertices[3*i], b.vertices[3*i+1], b.vertices[3*i+2]) }
			for i := 0; i < n; i++ {
				p := pos(i)
				lo = min(lo, p.Y)
				hi = max(hi, p.Y)
				r = max(r, float32(math.Hypot(float64(p.X), float64(p.Z))))
				if !finiteProp(p.X) || !finiteProp(p.Y) || !finiteProp(p.Z) || !finiteProp(b.texcoords[2*i]) || !finiteProp(b.texcoords[2*i+1]) || b.paint[4*i+3] != 255 {
					t.Fatal("nonfinite coordinate/UV or translucent stone", i)
				}
			}
			for i := 0; i < n; i += 3 {
				a, d, e := pos(i), pos(i+1), pos(i+2)
				cross := rl.Vector3CrossProduct(rl.Vector3Subtract(d, a), rl.Vector3Subtract(e, a))
				if rl.Vector3LengthSqr(cross) < 1e-14 {
					t.Fatal("degenerate face", i/3)
				}
				want := rl.Vector3Normalize(cross)
				for k := i; k < i+3; k++ {
					normal := v3(b.normals[3*k], b.normals[3*k+1], b.normals[3*k+2])
					if !finiteProp(normal.X) || !finiteProp(normal.Y) || !finiteProp(normal.Z) || math.Abs(float64(rl.Vector3LengthSqr(normal)-1)) > .0001 || rl.Vector3DotProduct(want, normal) < .9999 {
						t.Fatal("bad normal or winding", i/3, normal, want)
					}
				}
			}
			if math.Abs(float64(lo-tc.minY)) > .001 || hi > tc.maxY+.001 || hi < tc.maxY-.05 || r > tc.radius+.001 || r < tc.radius-.015 {
				t.Fatalf("changed collision footprint / origin: y=[%g,%g] radius=%g", lo, hi, r)
			}
			t.Logf("%d triangles; radius %.4f, y=[%.4f,%.4f]", n/3, r, lo, hi)
		})
	}
}

// Sample the center and the useful water area from directly overhead.
// Aside from the intended recessed stone bottom no decoration or cap may
// cover water that is independently drawn on the .75m water plane.
func TestSpringClearWater(t *testing.T) {
	checkPropCavity(t, springStone(), .861, .45, .741)
}
func TestBrazierClearFire(t *testing.T) {
	// At the inner ring the octagonal lip blankets only the coals'
	// peripheral edge. The flame core and the lower mouth stay open.
	checkPropCavity(t, forgeBrazier(), .26, 1.22, styledFuel-.002)
}
func checkPropCavity(t *testing.T, b sculpture, outer, minFloor, maxFloor float32) {
	t.Helper()
	rayHeight := func(x, z float32) float32 {
		var height float32 = -100
		for i := 0; i < len(b.vertices); i += 9 {
			v := b.vertices[i : i+9]
			ax, az, bx, bz, cx, cz := v[0], v[2], v[3], v[5], v[6], v[8]
			d := (bz-cz)*(ax-cx) + (cx-bx)*(az-cz)
			if abs32(d) < 1e-9 {
				continue
			}
			u := ((bz-cz)*(x-cx) + (cx-bx)*(z-cz)) / d
			w := ((cz-az)*(x-cx) + (ax-cx)*(z-cz)) / d
			q := 1 - u - w
			if u >= -1e-5 && w >= -1e-5 && q >= -1e-5 {
				height = max(height, u*v[1]+w*v[4]+q*v[7])
			}
		}
		return height
	}
	for rad := float32(0); rad <= outer+.0001; rad += outer / 10 {
		for i := range 36 {
			u := radial(2 * math.Pi * float64(i) / 36)
			if y := rayHeight(rad*u.X, rad*u.Z); y < minFloor || y >= maxFloor {
				t.Fatalf("surface obstructed or missing cavity floor at radius %.3f angle %d: y %.4f", rad, i, y)
			}
		}
	}
}

// Weld the vertices in three isolated, closed decorative parts: every
// shared edge occurs twice with opposite direction, and signed volume
// must be positive. The complete decorative prop is intentionally
// compound (separate metal fittings interpenetrate their stone supports).
func TestCryptPropClosedComponents(t *testing.T) {
	tests := map[string]func(*sculpture){
		"turned profile": func(b *sculpture) {
			turnedProp(b, 12, 0, propStep{0, 1, slate}, propStep{.6, 1, granite}, propStep{.6, .8, granite}, propStep{.2, .7, slate})
		},
		"octagonal band":   func(b *sculpture) { cageBand(b, .42, .34, .36, .065) },
		"chain horizontal": func(b *sculpture) { cageLink(b, 2.18, false) },
		"chain transverse": func(b *sculpture) { cageLink(b, 2.18, true) },
	}
	type key [3]int64
	type edge struct{ a, b key }
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			var b sculpture
			build(&b)
			count := map[edge]int{}
			var volume float32
			vertex := func(i int) point3 { return v3(b.vertices[i], b.vertices[i+1], b.vertices[i+2]) }
			weld := func(p point3) key {
				return key{int64(math.Round(float64(p.X) * 1e5)), int64(math.Round(float64(p.Y) * 1e5)), int64(math.Round(float64(p.Z) * 1e5))}
			}
			for i := 0; i < len(b.vertices); i += 9 {
				a, d, e := vertex(i), vertex(i+3), vertex(i+6)
				volume += rl.Vector3DotProduct(a, rl.Vector3CrossProduct(d, e)) / 6
				keys := []key{weld(a), weld(d), weld(e)}
				for j := range 3 {
					count[edge{keys[j], keys[(j+1)%3]}]++
				}
			}
			for e, n := range count {
				if n != 1 || count[edge{e.b, e.a}] != 1 {
					t.Fatal("not a closed oriented component", e, n)
				}
			}
			if volume <= 0 {
				t.Fatal("inward-facing component", volume)
			}
		})
	}
}
