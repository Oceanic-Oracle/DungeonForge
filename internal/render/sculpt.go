package render

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Static, vertex-painted parts are built once. Coordinates are in world units.
type sculpture struct {
	meshBuilder
	paint []uint8
}
type point3 = rl.Vector3

func v3(x, y, z float32) point3 { return point3{X: x, Y: y, Z: z} }
func rgb(c uint32) color.RGBA   { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255} }
func radial(a float64) point3   { return v3(float32(math.Sin(a)), 0, float32(math.Cos(a))) }
func (b *sculpture) face(c uint32, a, d, e point3) {
	n := rl.Vector3CrossProduct(rl.Vector3Subtract(d, a), rl.Vector3Subtract(e, a))
	if rl.Vector3LengthSqr(n) < 1e-14 {
		return
	}
	n = rl.Vector3Normalize(n)
	for _, p := range []point3{a, d, e} {
		b.vertices = append(b.vertices, p.X, p.Y, p.Z)
		b.normals = append(b.normals, n.X, n.Y, n.Z)
		b.texcoords = append(b.texcoords, p.X, p.Y+p.Z)
		b.paint = append(b.paint, uint8(c>>16), uint8(c>>8), uint8(c), 255)
	}
}
func (b *sculpture) quad(c uint32, a, d, e, f point3) {
	b.face(c, a, d, e)
	b.face(c, a, e, f)
}
func (b *sculpture) sheet(c uint32, a, d, e, f point3) {
	b.quad(c, a, d, e, f)
	b.quad(c, f, e, d, a)
}

// Each ring has a height, two radii, and a forward offset.
type section struct{ y, x, z, offset float32 }

func (b *sculpture) loft(c uint32, origin point3, sides int, rings ...section) {
	p := func(i int, r section) point3 {
		u := radial(2 * math.Pi * float64(i) / float64(sides))
		return rl.Vector3Add(origin, v3(u.X*r.x, r.y, r.offset+u.Z*r.z))
	}
	for i := 0; i < sides; i++ {
		for j := 1; j < len(rings); j++ {
			l, h := rings[j-1], rings[j]
			b.quad(c, p(i, l), p(i+1, l), p(i+1, h), p(i, h))
		}
		first, last := rings[0], rings[len(rings)-1]
		b.face(c, p(i+1, first), p(i, first), rl.Vector3Add(origin, v3(0, first.y, first.offset)))
		b.face(c, p(i, last), p(i+1, last), rl.Vector3Add(origin, v3(0, last.y, last.offset)))
	}
}
func (b *sculpture) rod(c uint32, a, d point3, r, s float32, n int) {
	axis := rl.Vector3Normalize(rl.Vector3Subtract(d, a))
	ref := v3(0, 0, 1)
	if math.Abs(float64(axis.Z)) > .95 {
		ref = v3(0, 1, 0)
	}
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(axis, ref))
	front := rl.Vector3CrossProduct(right, axis)
	edge := func(i int) point3 {
		u := radial(2 * math.Pi * float64(i) / float64(n))
		return rl.Vector3Add(rl.Vector3Scale(right, u.X), rl.Vector3Scale(front, u.Z))
	}
	for i := 0; i < n; i++ {
		u, v := edge(i), edge(i+1)
		x, y := rl.Vector3Add(a, rl.Vector3Scale(u, r)), rl.Vector3Add(a, rl.Vector3Scale(v, r))
		z, w := rl.Vector3Add(d, rl.Vector3Scale(v, s)), rl.Vector3Add(d, rl.Vector3Scale(u, s))
		b.quad(c, x, y, z, w)
		b.face(c, y, x, a)
		b.face(c, w, z, d)
	}
}
func (b *sculpture) box(c uint32, p point3, w, h, d float32) {
	a := v3(w/2, h/2, d/2)
	q := func(i int) point3 {
		v := a
		if i&1 == 0 {
			v.X = -v.X
		}
		if i&2 == 0 {
			v.Y = -v.Y
		}
		if i&4 == 0 {
			v.Z = -v.Z
		}
		return rl.Vector3Add(p, v)
	}
	for _, f := range [][4]int{{4, 5, 7, 6}, {1, 0, 2, 3}, {5, 1, 3, 7}, {0, 4, 6, 2}, {6, 7, 3, 2}, {0, 1, 5, 4}} {
		b.quad(c, q(f[0]), q(f[1]), q(f[2]), q(f[3]))
	}
}
func (b *sculpture) upload() rl.Mesh {
	m := rl.Mesh{VertexCount: int32(len(b.vertices) / 3), TriangleCount: int32(len(b.vertices) / 9)}
	m.Vertices = &b.vertices[0]
	m.Normals = &b.normals[0]
	m.Texcoords = &b.texcoords[0]
	m.Colors = &b.paint[0]
	rl.UploadMesh(&m, false)
	return m
}
func releaseSculpture(m rl.Mesh) {
	m.Vertices = nil
	m.Normals = nil
	m.Texcoords = nil
	m.Colors = nil
	rl.UnloadMesh(&m)
}
func (s *StylizedScene) drawSculpture(mesh rl.Mesh, matrix rl.Matrix, tint color.RGBA) {
	mat := s.materials[materialCloth]
	if s.shadowPass {
		mat = s.depthMaterial
		s.shadowDraws++
	} else {
		mat.GetMap(rl.MapDiffuse).Color = tint
	}
	s.outline.mesh(mesh, mat, matrix)
	s.drawCalls++
}
