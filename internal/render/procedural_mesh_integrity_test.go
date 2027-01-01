package render

import (
	"fmt"
	"math"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Audit the actual CPU meshes that are uploaded, not simplified copies.
// A sheet intentionally has two opposite faces, and stacked fittings can
// share planes. Count same-winding exact repeats for review without treating
// intentionally layered material as a malformed surface.
type meshAuditStats struct {
	parts, triangles, duplicateFaces, conflictingPaint, flatUV int
	minArea, maxNormalError                                    float32
}

func auditMeshTriangles(t *testing.T, name string, b sculpture, stats *meshAuditStats) {
	t.Helper()
	if n := len(b.vertices); n == 0 || n%9 != 0 || len(b.normals) != n || len(b.texcoords) != n*2/3 || len(b.paint) != n*4/3 {
		t.Fatalf("%s invalid attributes vertices=%d normals=%d uv=%d paint=%d", name, n, len(b.normals), len(b.texcoords), len(b.paint))
	}
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	point := func(a []float32, i int) point3 { return v3(a[3*i], a[3*i+1], a[3*i+2]) }
	type faceKey [9]uint32
	seen := map[faceKey][12]uint8{}
	bits := func(v float32) uint32 {
		if v == 0 {
			return 0
		}
		return math.Float32bits(v)
	}
	lexLess := func(a, b faceKey) bool {
		for i := range a {
			if a[i] != b[i] {
				return a[i] < b[i]
			}
		}
		return false
	}
	stats.parts++
	for i := 0; i < len(b.vertices)/3; i += 3 {
		vertices := [3]point3{point(b.vertices, i), point(b.vertices, i+1), point(b.vertices, i+2)}
		n := rl.Vector3CrossProduct(rl.Vector3Subtract(vertices[1], vertices[0]), rl.Vector3Subtract(vertices[2], vertices[0]))
		area2 := rl.Vector3LengthSqr(n)
		if !finite(area2) || area2 < 1e-14 {
			t.Fatalf("%s triangle %d collapsed or nonfinite area²=%g", name, i/3, area2)
		}
		area := float32(math.Sqrt(float64(area2))) * .5
		if stats.minArea == 0 || area < stats.minArea {
			stats.minArea = area
		}
		want := rl.Vector3Normalize(n)
		for j := range 3 {
			p, norm := vertices[j], point(b.normals, i+j)
			if !finite(p.X) || !finite(p.Y) || !finite(p.Z) || !finite(norm.X) || !finite(norm.Y) || !finite(norm.Z) || !finite(b.texcoords[2*(i+j)]) || !finite(b.texcoords[2*(i+j)+1]) {
				t.Fatalf("%s triangle %d nonfinite vertex or attribute", name, i/3)
			}
			// Every sculpted face is flat-shaded: normals must be unit
			// length and face the same direction as actual vertex winding.
			err := float32(math.Abs(float64(rl.Vector3Length(norm) - 1)))
			stats.maxNormalError = max(stats.maxNormalError, err)
			if err > .00002 || rl.Vector3DotProduct(want, norm) < .99998 {
				t.Fatalf("%s triangle %d invalid normal %+v (want %+v)", name, i/3, norm, want)
			}
			if abs32(p.X) > 128 || abs32(p.Y) > 128 || abs32(p.Z) > 128 {
				t.Fatalf("%s triangle %d impossible local bound %+v", name, i/3, p)
			}
		}
		// UVs for world-projected fabric/stone can be flat or outside 0..1;
		// they are legitimate repeat/projection choices, not geometry errors.
		u, v, w := b.texcoords[2*i:2*i+2], b.texcoords[2*i+2:2*i+4], b.texcoords[2*i+4:2*i+6]
		if math.Abs(float64((v[0]-u[0])*(w[1]-u[1])-(v[1]-u[1])*(w[0]-u[0]))) < 1e-12 {
			stats.flatUV++
		}
		var key faceKey
		var paint [12]uint8
		for rot := range 3 {
			var candidate faceKey
			for j := range 3 {
				q := vertices[(j+rot)%3]
				candidate[3*j], candidate[3*j+1], candidate[3*j+2] = bits(q.X), bits(q.Y), bits(q.Z)
			}
			if rot == 0 || lexLess(candidate, key) {
				key = candidate
				for j := range 3 {
					v := i + (j+rot)%3
					copy(paint[4*j:4*j+4], b.paint[4*v:4*v+4])
				}
			}
		}
		if previous, ok := seen[key]; ok {
			stats.duplicateFaces++
			if previous != paint {
				stats.conflictingPaint++
			}
		} else {
			seen[key] = paint
		}
		stats.triangles++
	}
}

func TestProceduralModelMeshIntegrity(t *testing.T) {
	var aggregate meshAuditStats
	for _, voxel := range []bool{false, true} {
		mode := "3d"
		if voxel {
			mode = "voxel"
		}
		kits := map[string][]sculpture{}
		// Transformed heroes on this branch use shared runtime primitives, not a separately carved mesh kit.
		king, lich, swarm, anchor := forgeKing(voxel), carveLich(voxel), buildSwarm(voxel), carveLichAnchor(voxel)
		kits["morgrave"], kits["lich"], kits["swarm"], kits["lich-anchor"] = king[:], lich[:], swarm[:], anchor[:]
		for k, parts := range map[string][]carving{"ghoul": carveGhoul(voxel), "spirit": carveSpirit(voxel), "necromancer": carveNecromancer(voxel), "mimic": carveMimic(voxel), "regional-props-and-portal": carveRegions(voxel)} {
			for _, p := range parts {
				kits[k] = append(kits[k], p.sculpture)
			}
		}
		var helmet sculpture
		spearHelm(&helmet)
		kits["spearman-helmet"] = []sculpture{helmet}
		kits["cursed-stone"] = []sculpture{cursedStone(voxel)}
		for _, id := range []string{"morgrave", "lich", "swarm", "lich-anchor", "ghoul", "spirit", "necromancer", "mimic", "regional-props-and-portal", "spearman-helmet", "cursed-stone"} {
			var stats meshAuditStats
			for i, part := range kits[id] {
				auditMeshTriangles(t, fmt.Sprintf("%s/%s/%d", mode, id, i), part, &stats)
			}
			t.Logf("MESH %s %s parts=%d triangles=%d duplicate-same-winding=%d conflicting-paint=%d projected-flat-uv=%d min-area=%g max-normal-error=%g", mode, id, stats.parts, stats.triangles, stats.duplicateFaces, stats.conflictingPaint, stats.flatUV, stats.minArea, stats.maxNormalError)
			aggregate.parts += stats.parts
			aggregate.triangles += stats.triangles
			aggregate.duplicateFaces += stats.duplicateFaces
			aggregate.conflictingPaint += stats.conflictingPaint
			aggregate.flatUV += stats.flatUV
		}
	}
	for name, p := range map[string]sculpture{"sanctuary": springStone(), "burial-cage": burialCage(), "brazier": forgeBrazier()} {
		var stats meshAuditStats
		auditMeshTriangles(t, name, p, &stats)
		t.Logf("MESH shared %s parts=%d triangles=%d duplicate-same-winding=%d conflicting-paint=%d projected-flat-uv=%d min-area=%g max-normal-error=%g", name, stats.parts, stats.triangles, stats.duplicateFaces, stats.conflictingPaint, stats.flatUV, stats.minArea, stats.maxNormalError)
		aggregate.parts += stats.parts
		aggregate.triangles += stats.triangles
		aggregate.duplicateFaces += stats.duplicateFaces
		aggregate.conflictingPaint += stats.conflictingPaint
		aggregate.flatUV += stats.flatUV
	}
	t.Logf("MESH TOTAL parts=%d triangles=%d exact-duplicate-same-winding=%d conflicting-paint=%d flat-projected-uv=%d", aggregate.parts, aggregate.triangles, aggregate.duplicateFaces, aggregate.conflictingPaint, aggregate.flatUV)
	if aggregate.parts < 100 || aggregate.triangles < 10000 {
		t.Fatal("incomplete mesh audit", aggregate)
	}
}
