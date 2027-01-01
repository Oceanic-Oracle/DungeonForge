package render

import (
	"dungeonforge/internal/dungeon"
	"math"
	"testing"
)

// Main-maze and classic cages share the model, not the physical radius.
// Only the horizontal transform may change; preserve chain/suspension height.
func TestCageVisualMatchesPublicRadius(t *testing.T) {
	for _, r := range []float32{.42, .60} {
		p := dungeon.Prop{Kind: dungeon.Cage, Radius: r}
		scale := cageModelScale(p)
		voxel := voxelCageScale(p)
		if scale.Y != 1 || scale.X != scale.Z || abs32(scale.X*classicCageRadius-r) > 1e-6 || voxel.X != 2*r || voxel.Z != 2*r || voxel.Y != 1.66 {
			t.Fatalf("radius %.2f model=%v voxel=%v", r, scale, voxel)
		}
		// Exact original transform for classic rooms (no artist/model changes).
		if r == .42 && scale != v3(1, 1, 1) {
			t.Fatal("classic cage transform changed", scale)
		}
		// Actual sculpted horizontal envelope (including intended faceted latch)
		// must fit the authored collision circle to the original ~1mm tolerance.
		b := burialCage()
		maxR := float32(0)
		for i := 0; i < len(b.vertices); i += 3 {
			maxR = max(maxR, float32(math.Hypot(float64(b.vertices[i]*scale.X), float64(b.vertices[i+2]*scale.Z))))
		}
		if maxR < r-.003 || maxR > r+.003 {
			t.Fatalf("scaled carved radius %.5f, expected %.5f", maxR, r)
		}
	}
}

func TestVoxelPropFootingsConnectAndPreservePlates(t *testing.T) {
	brazier := voxelBrazierBands(dungeon.Prop{Kind: dungeon.Brazier, Radius: .35})
	basin := voxelBasinBands()
	for _, tc := range []struct {
		name        string
		bands       []voxelPropBand
		radius, top float32
	}{{"brazier", brazier[:], .35, voxelFuel}, {"basin", basin[:], 1.28, .73}} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.bands[0].y != 0 || tc.bands[0].diameter != 2*tc.radius || tc.bands[0].height <= 0 {
				t.Fatal("wrong ground footprint", tc.bands[0])
			}
			for i, band := range tc.bands {
				if band.height <= 0 || band.diameter <= 0 || band.diameter > 2*tc.radius {
					t.Fatal("visible prop outside footprint", band)
				}
				if i > 0 && abs32(tc.bands[i-1].y+tc.bands[i-1].height-band.y) > 1e-6 {
					t.Fatal("floating tier or gap", i, tc.bands)
				}
			}
			last := tc.bands[len(tc.bands)-1]
			if abs32(last.y+last.height-tc.top) > 1e-6 {
				t.Fatal("prop or effect height changed", last, tc.top)
			}
		})
	}
	// Retain original upper profiles/colors; the water is still drawn at y=.75.
	if brazier[1].diameter != .45 || brazier[0].tint != brazier[1].tint || basin[1].diameter != 2.2 || basin[1].tint != rgb(0x505969) || basin[2].diameter != 1.86 || basin[2].y != .72 || basin[2].tint != rgb(0x2a3440) {
		t.Fatal("pool/fire bowl silhouette or palette changed")
	}
}
