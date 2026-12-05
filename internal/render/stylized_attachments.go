package render

import (
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func nativeCopy[T any](source *T, count int32) *T {
	if source == nil || count <= 0 {
		return nil
	}
	size := uint32(count) * uint32(unsafe.Sizeof(*source))
	pointer := (*T)(rl.MemAlloc(size))
	copy(unsafe.Slice(pointer, count), unsafe.Slice(source, count))
	return pointer
}

func centerAttachmentMeshes(model rl.Model, metadata []meshMetadata) {
	meshes := model.GetMeshes()
	for index, info := range metadata {
		if index >= len(meshes) || info.skinned || !info.hasBind {
			continue
		}
		mesh := meshes[index]
		replacement := rl.Mesh{VertexCount: mesh.VertexCount, TriangleCount: mesh.TriangleCount}
		replacement.Vertices = nativeCopy(mesh.Vertices, mesh.VertexCount*3)
		pivot := info.bind.Translation
		vertices := unsafe.Slice(replacement.Vertices, mesh.VertexCount*3)
		for vertex := 0; vertex < int(mesh.VertexCount); vertex++ {
			vertices[vertex*3] -= pivot.X
			vertices[vertex*3+1] -= pivot.Y
			vertices[vertex*3+2] -= pivot.Z
		}
		replacement.Normals = nativeCopy(mesh.Normals, mesh.VertexCount*3)
		replacement.Texcoords = nativeCopy(mesh.Texcoords, mesh.VertexCount*2)
		replacement.Texcoords2 = nativeCopy(mesh.Texcoords2, mesh.VertexCount*2)
		replacement.Colors = nativeCopy(mesh.Colors, mesh.VertexCount*4)
		replacement.Indices = nativeCopy(mesh.Indices, mesh.TriangleCount*3)
		replacement.Tangents = nativeCopy(mesh.Tangents, mesh.VertexCount*4)
		rl.UploadMesh(&replacement, false)
		rl.UnloadMesh(&mesh)
		meshes[index] = replacement
	}
}

func attachmentPoseMatrix(current, bind rl.Transform) rl.Matrix {
	rotation := rl.QuaternionMultiply(current.Rotation, rl.QuaternionInvert(bind.Rotation))
	scale := rl.Vector3Divide(current.Scale, bind.Scale)
	rotationMatrix := rl.MatrixTranspose(rl.QuaternionToMatrix(rotation))
	return rl.MatrixMultiply(rl.MatrixMultiply(rl.MatrixScale(scale.X, scale.Y, scale.Z), rotationMatrix), rl.MatrixTranslate(current.Translation.X, current.Translation.Y, current.Translation.Z))
}

func attachmentBonePoseMatrix(bone rl.Matrix, bind rl.Transform) rl.Matrix {
	return rl.MatrixMultiply(bone, attachmentPoseMatrix(bind, bind))
}

func attachmentModelMatrix(model, attachment rl.Matrix) rl.Matrix {
	return rl.MatrixMultiply(attachment, model)
}
