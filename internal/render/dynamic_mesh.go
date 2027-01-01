package render

import rl "github.com/gen2brain/raylib-go/raylib"

// Give cgo a standalone mesh, not a pointer into a batch that contains
// unrelated Go slices. raylib-go pins this mesh's vertex attributes for
// upload; it cannot pin the rest of the enclosing batch. Preserve the GPU
// handles returned by UploadMesh for updates and release on every backend.
func uploadDynamicMesh(mesh rl.Mesh) rl.Mesh {
	rl.UploadMesh(&mesh, true)
	return mesh
}
