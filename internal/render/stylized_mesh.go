package render

import rl "github.com/gen2brain/raylib-go/raylib"

type styledMesh uint8

const (
	styledBlock styledMesh = iota
	styledCylinder
	styledCone
	styledSphere
	styledTorus
	styledCape
	styledShield
	styledBlade
)

type meshBuilder struct {
	vertices  []float32
	normals   []float32
	texcoords []float32
}

func (b *meshBuilder) polygon(points []rl.Vector3, normal rl.Vector3) {
	if len(points) < 3 {
		return
	}
	edge1 := rl.Vector3Subtract(points[1], points[0])
	edge2 := rl.Vector3Subtract(points[2], points[0])
	if rl.Vector3DotProduct(rl.Vector3CrossProduct(edge1, edge2), normal) < 0 {
		for left, right := 0, len(points)-1; left < right; left, right = left+1, right-1 {
			points[left], points[right] = points[right], points[left]
		}
	}
	for index := 1; index < len(points)-1; index++ {
		for _, point := range []rl.Vector3{points[0], points[index], points[index+1]} {
			b.vertices = append(b.vertices, point.X, point.Y, point.Z)
			b.normals = append(b.normals, normal.X, normal.Y, normal.Z)
			b.texcoords = append(b.texcoords, point.X+.5, point.Z+.5)
		}
	}
}

func genBeveledBlock() rl.Mesh {
	const outer = float32(.5)
	const inner = float32(.465)
	builder := meshBuilder{}
	axes := [3]int{0, 1, 2}
	for _, axis := range axes {
		u, v := (axis+1)%3, (axis+2)%3
		for _, sign := range []float32{-1, 1} {
			normalComponents := [3]float32{}
			normalComponents[axis] = sign
			points := make([]rl.Vector3, 4)
			values := [4][2]float32{{-inner, -inner}, {inner, -inner}, {inner, inner}, {-inner, inner}}
			for index, value := range values {
				components := [3]float32{}
				components[axis] = sign * outer
				components[u], components[v] = value[0], value[1]
				points[index] = rl.Vector3{X: components[0], Y: components[1], Z: components[2]}
			}
			builder.polygon(points, vectorFromArray(normalComponents))
		}
	}
	for first := 0; first < 3; first++ {
		for second := first + 1; second < 3; second++ {
			third := 3 - first - second
			for _, firstSign := range []float32{-1, 1} {
				for _, secondSign := range []float32{-1, 1} {
					normalComponents := [3]float32{}
					normalComponents[first] = firstSign
					normalComponents[second] = secondSign
					points := make([]rl.Vector3, 4)
					values := [4][3]float32{
						{firstSign * outer, secondSign * inner, -inner},
						{firstSign * outer, secondSign * inner, inner},
						{firstSign * inner, secondSign * outer, inner},
						{firstSign * inner, secondSign * outer, -inner},
					}
					for index, value := range values {
						components := [3]float32{}
						components[first], components[second], components[third] = value[0], value[1], value[2]
						points[index] = rl.Vector3{X: components[0], Y: components[1], Z: components[2]}
					}
					builder.polygon(points, rl.Vector3Normalize(vectorFromArray(normalComponents)))
				}
			}
		}
	}
	for x := float32(-1); x <= 1; x += 2 {
		for y := float32(-1); y <= 1; y += 2 {
			for z := float32(-1); z <= 1; z += 2 {
				builder.polygon([]rl.Vector3{
					{X: x * outer, Y: y * inner, Z: z * inner},
					{X: x * inner, Y: y * outer, Z: z * inner},
					{X: x * inner, Y: y * inner, Z: z * outer},
				}, rl.Vector3Normalize(rl.Vector3{X: x, Y: y, Z: z}))
			}
		}
	}
	mesh := rl.Mesh{VertexCount: int32(len(builder.vertices) / 3), TriangleCount: int32(len(builder.vertices) / 9)}
	mesh.Vertices = &builder.vertices[0]
	mesh.Normals = &builder.normals[0]
	mesh.Texcoords = &builder.texcoords[0]
	rl.UploadMesh(&mesh, false)
	return mesh
}

func vectorFromArray(values [3]float32) rl.Vector3 {
	return rl.Vector3{X: values[0], Y: values[1], Z: values[2]}
}

func modelTransform(position, scale rl.Vector3, yaw float32) rl.Matrix {
	transform := rl.MatrixMultiply(rl.MatrixScale(scale.X, scale.Y, scale.Z), rl.MatrixRotateY(-yaw))
	return rl.MatrixMultiply(transform, rl.MatrixTranslate(position.X, position.Y, position.Z))
}

func segmentTransform(start, end rl.Vector3, width float32) rl.Matrix {
	direction := rl.Vector3Subtract(end, start)
	length := rl.Vector3Length(direction)
	if length < .0001 {
		return modelTransform(start, rl.Vector3{X: width, Y: .001, Z: width}, 0)
	}
	rotation := rl.MatrixTranspose(rl.QuaternionToMatrix(rl.QuaternionFromVector3ToVector3(rl.Vector3{Y: 1}, rl.Vector3Scale(direction, 1/length))))
	midpoint := rl.Vector3Scale(rl.Vector3Add(start, end), .5)
	transform := rl.MatrixMultiply(rl.MatrixScale(width, length, width), rotation)
	return rl.MatrixMultiply(transform, rl.MatrixTranslate(midpoint.X, midpoint.Y, midpoint.Z))
}
