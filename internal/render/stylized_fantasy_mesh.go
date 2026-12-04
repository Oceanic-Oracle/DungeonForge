package render

import rl "github.com/gen2brain/raylib-go/raylib"

func uploadStyledMesh(builder meshBuilder) rl.Mesh {
	mesh := rl.Mesh{VertexCount: int32(len(builder.vertices) / 3), TriangleCount: int32(len(builder.vertices) / 9)}
	mesh.Vertices = &builder.vertices[0]
	mesh.Normals = &builder.normals[0]
	mesh.Texcoords = &builder.texcoords[0]
	rl.UploadMesh(&mesh, false)
	return mesh
}

func genCapeMesh() rl.Mesh {
	builder := meshBuilder{}
	outline := []rl.Vector3{
		{X: -.34, Y: 1.38, Z: -.2}, {X: .34, Y: 1.38, Z: -.2},
		{X: .52, Y: .56, Z: -.36}, {X: 0, Y: .28, Z: -.44}, {X: -.52, Y: .56, Z: -.36},
	}
	front := offsetMeshOutline(outline, -.018)
	back := offsetMeshOutline(outline, .018)
	builder.polygon(front, rl.Vector3{Z: -1})
	builder.polygon(back, rl.Vector3{Z: 1})
	for index := range outline {
		next := (index + 1) % len(outline)
		edge := rl.Vector3Subtract(front[next], front[index])
		normal := rl.Vector3Normalize(rl.Vector3{X: edge.Y, Y: -edge.X, Z: -.35})
		builder.polygon([]rl.Vector3{front[index], back[index], back[next], front[next]}, normal)
	}
	return uploadStyledMesh(builder)
}

func genShieldMesh() rl.Mesh {
	builder := meshBuilder{}
	outline := []rl.Vector3{
		{X: -.5, Y: .52}, {X: .5, Y: .52}, {X: .43, Y: -.12},
		{X: 0, Y: -.65}, {X: -.43, Y: -.12},
	}
	front := offsetMeshOutline(outline, .07)
	back := offsetMeshOutline(outline, -.07)
	builder.polygon(front, rl.Vector3{Z: 1})
	builder.polygon(back, rl.Vector3{Z: -1})
	for index := range outline {
		next := (index + 1) % len(outline)
		edge := rl.Vector3Subtract(front[next], front[index])
		normal := rl.Vector3Normalize(rl.Vector3{X: edge.Y, Y: -edge.X, Z: .35})
		builder.polygon([]rl.Vector3{front[index], back[index], back[next], front[next]}, normal)
	}
	return uploadStyledMesh(builder)
}

func genBladeMesh() rl.Mesh {
	builder := meshBuilder{}
	base := []rl.Vector3{
		{X: 0, Y: -.5, Z: -.12}, {X: .5, Y: -.5}, {X: 0, Y: -.5, Z: .12}, {X: -.5, Y: -.5},
	}
	shoulder := []rl.Vector3{
		{X: 0, Y: .28, Z: -.12}, {X: .5, Y: .28}, {X: 0, Y: .28, Z: .12}, {X: -.5, Y: .28},
	}
	tip := rl.Vector3{Y: .5}
	for index := range base {
		next := (index + 1) % len(base)
		normal := rl.Vector3Normalize(rl.Vector3Add(base[index], base[next]))
		builder.polygon([]rl.Vector3{base[index], base[next], shoulder[next], shoulder[index]}, normal)
		builder.polygon([]rl.Vector3{shoulder[index], shoulder[next], tip}, rl.Vector3Normalize(rl.Vector3Add(normal, rl.Vector3{Y: .4})))
	}
	builder.polygon(base, rl.Vector3{Y: -1})
	return uploadStyledMesh(builder)
}

func offsetMeshOutline(outline []rl.Vector3, z float32) []rl.Vector3 {
	result := make([]rl.Vector3, len(outline))
	for index, point := range outline {
		point.Z += z
		result[index] = point
	}
	return result
}
