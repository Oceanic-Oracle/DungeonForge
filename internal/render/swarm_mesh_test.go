package render

import (
	"compress/gzip"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSwarmAxes(t *testing.T) {
	g := &PrimitiveGeometry{}
	e := protocol.EnemyState{Position: protocol.Vec2{X: 3, Y: 7}}
	for i := 0; i <= 8; i++ {
		dir := radial(float64(i) * math.Pi / 4)
		e.Aim = e.Position.Add(protocol.Vec2{X: dir.X, Y: dir.Z})
		a := g.swarmFacing(e, float64(i))
		if g.swarmFacing(e, float64(i)) != a {
			t.Fatal("shadow differs")
		}
		m := modelTransform(worldPosition(e.Position, 0), v3(1, .9, 1.17), a.yaw)
		spine := rl.Vector3Transform(v3(0, .35, .1), m)
		rib := rl.Vector3Subtract(rl.Vector3Transform(v3(.18, .35, .1), m), spine)
		axis := rl.Vector3Subtract(spine, rl.Vector3Transform(v3(0, .35, -.1), m))
		if rl.Vector3Distance(axis, rl.Vector3Scale(dir, .234)) > .00001 || abs32(rl.Vector3DotProduct(rib, dir)) > .00001 || abs32(rl.Vector3Length(rib)-.18) > .00001 {
			t.Fatal(i, axis, rib)
		}
		e.Aim = e.Position
		if g.swarmFacing(e, float64(i)).yaw != a.yaw {
			t.Fatal("lost facing")
		}
	}
}
func TestSwarmMeshes(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		parts := buildSwarm(voxel)
		for _, p := range parts {
			n := len(p.vertices)
			if n == 0 || n%9 != 0 || len(p.normals) != n || len(p.paint) != 4*n/3 || len(p.texcoords) != 2*n/3 {
				t.Fatal("bad attributes")
			}
		}
		dir := os.Getenv("SWARM_EXPORT")
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		name := "swarm-3d.obj.gz"
		if voxel {
			name = "swarm-voxel.obj.gz"
		}
		exportSculptures(t, filepath.Join(dir, name), parts[:], []string{"body", "mandible", "leg", "tail", "eyes", "skull", "jaw", "fire", "head"})
	}
}
func exportSculptures(t *testing.T, path string, parts []sculpture, names []string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := gzip.NewWriter(f)
	index := 1
	for i, p := range parts {
		fmt.Fprintln(w, "o", names[i])
		for j := 0; j < len(p.vertices)/3; j++ {
			v := p.vertices[j*3:]
			n := p.normals[j*3:]
			uv := p.texcoords[j*2:]
			c := p.paint[j*4:]
			fmt.Fprintf(w, "v %.6f %.6f %.6f %.4f %.4f %.4f\nvt %.6f %.6f\nvn %.6f %.6f %.6f\n", v[0], v[1], v[2], float32(c[0])/255, float32(c[1])/255, float32(c[2])/255, uv[0], uv[1], n[0], n[1], n[2])
			if j%3 == 2 {
				fmt.Fprintf(w, "f %[1]d/%[1]d/%[1]d %[2]d/%[2]d/%[2]d %[3]d/%[3]d/%[3]d\n", index-2, index-1, index)
			}
			index++
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestVoxelSwarmKeepsLastExactFaceWithoutChangingOtherFaces(t *testing.T) {
	var s sculpture
	a, b, c := v3(0, 0, 0), v3(1, 0, 0), v3(0, 1, 0)
	s.face(0xff0000, a, b, c)
	s.face(0x0000ff, a, c, b) // opposite winding intentionally remains
	s.face(0x00ff00, b, c, a) // same winding, cyclic rotation, new colour
	before := s
	got := lastSwarmFace(s)
	if len(got.vertices) != 18 || len(got.paint) != 24 {
		t.Fatal("wrong face count", len(got.vertices), len(got.paint))
	}
	for i, v := range got.vertices {
		if v != before.vertices[i+9] {
			t.Fatal("survivor order changed")
		}
	}
	for i, v := range got.paint {
		if v != before.paint[i+12] {
			t.Fatal("visible paint changed")
		}
	}
	// The full voxel kit no longer contains same-winding exact overlaps;
	// the 3D kit is not simplified by this routine.
	var stats meshAuditStats
	for i, m := range buildSwarm(true) {
		auditMeshTriangles(t, fmt.Sprint(i), m, &stats)
	}
	if stats.duplicateFaces != 0 || stats.conflictingPaint != 0 || stats.triangles != 8508 {
		t.Fatal(stats)
	}
}
