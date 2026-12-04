package render

import (
	"image/color"
	"strings"
	"unsafe"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type modelPlacement struct {
	scale  rl.Vector3
	origin rl.Vector3
}

type actorPose struct {
	clip    string
	started float32
}

func styledModelNames() []string {
	return []string{
		"floor", "wall", "column", "torch", "player", "guardian", "ranger", "cleric",
		"skeleton_warrior", "skeleton_archer", "skeleton_cleric", "banner", "barrel", "table", "chest", "rubble", "doorway",
	}
}

func (s *StylizedScene) configuredModelPath(name string) string {
	switch name {
	case "floor":
		return s.resources.Floor
	case "wall":
		return s.resources.Wall
	case "column":
		return s.resources.Column
	case "torch":
		return s.resources.Torch
	case "player":
		return s.resources.Player
	case "guardian":
		return s.resources.Guardian
	case "ranger":
		return s.resources.Ranger
	case "cleric":
		return s.resources.Cleric
	case "skeleton_warrior":
		return s.resources.SkeletonWarrior
	case "skeleton_archer":
		return s.resources.SkeletonArcher
	case "skeleton_cleric":
		return s.resources.SkeletonCleric
	case "banner":
		return s.resources.Banner
	case "barrel":
		return s.resources.Barrel
	case "table":
		return s.resources.Table
	case "chest":
		return s.resources.Chest
	case "rubble":
		return s.resources.Rubble
	case "doorway":
		return s.resources.Doorway
	default:
		return ""
	}
}

func normalizeModel(name string, model rl.Model) modelPlacement {
	bounds := rl.GetModelBoundingBox(model)
	size := rl.Vector3Subtract(bounds.Max, bounds.Min)
	center := rl.Vector3Scale(rl.Vector3Add(bounds.Min, bounds.Max), .5)
	placement := modelPlacement{scale: rl.Vector3{X: 1, Y: 1, Z: 1}, origin: rl.Vector3{X: center.X, Y: bounds.Min.Y, Z: center.Z}}
	if size.X <= .0001 || size.Y <= .0001 || size.Z <= .0001 {
		return placement
	}
	reference := rl.Vector3{}
	switch name {
	case "floor":
		placement.scale = rl.Vector3{X: 1 / size.X, Y: 1 / size.X, Z: 1 / size.Z}
		placement.origin.Y = bounds.Max.Y
		return placement
	case "wall":
		reference = rl.Vector3{X: 2, Y: 2.8, Z: .45}
	case "column":
		reference = rl.Vector3{X: .8, Y: 2.5, Z: .8}
	case "torch":
		reference = rl.Vector3{X: .6, Y: 1.45, Z: .6}
	case "banner":
		reference = rl.Vector3{X: 1.2, Y: 1.8, Z: .25}
	case "barrel":
		reference = rl.Vector3{X: .9, Y: 1.1, Z: .9}
	case "table":
		reference = rl.Vector3{X: 1.8, Y: 1.1, Z: 1.1}
	case "chest":
		reference = rl.Vector3{X: 1.2, Y: .9, Z: .8}
	case "rubble":
		reference = rl.Vector3{X: 1.2, Y: .35, Z: 1}
	case "doorway":
		reference = rl.Vector3{X: 4.4, Y: 3, Z: .65}
	default:
		uniform := float32(1.9) / size.Y
		placement.scale = rl.Vector3{X: uniform, Y: uniform, Z: uniform}
		return placement
	}
	placement.scale = rl.Vector3{X: reference.X / size.X, Y: reference.Y / size.Y, Z: reference.Z / size.Z}
	return placement
}

func (s *StylizedScene) placeModel(name string, position, scale rl.Vector3, yaw float32) (rl.Vector3, rl.Vector3) {
	placement, ok := s.placements[name]
	if !ok {
		return position, scale
	}
	effectiveScale := rl.Vector3{X: scale.X * placement.scale.X, Y: scale.Y * placement.scale.Y, Z: scale.Z * placement.scale.Z}
	offset := rl.Vector3{X: -placement.origin.X * effectiveScale.X, Y: -placement.origin.Y * effectiveScale.Y, Z: -placement.origin.Z * effectiveScale.Z}
	offset = rl.Vector3Transform(offset, rl.MatrixRotateY(-yaw))
	return rl.Vector3Add(position, offset), effectiveScale
}

func isActorModel(name string) bool {
	switch name {
	case "player", "guardian", "ranger", "cleric", "skeleton_warrior", "skeleton_archer", "skeleton_cleric":
		return true
	default:
		return false
	}
}

func nativeAnimationBuffer(count int32) unsafe.Pointer {
	if count <= 0 {
		return nil
	}
	size := uint32(count * 4)
	pointer := rl.MemAlloc(size)
	clear(unsafe.Slice((*byte)(pointer), size))
	return pointer
}

func prepareAnimationMeshes(model rl.Model) {
	meshes := model.GetMeshes()
	for index := range meshes {
		mesh := &meshes[index]
		if mesh.AnimVertices == nil {
			mesh.AnimVertices = (*float32)(nativeAnimationBuffer(mesh.VertexCount * 3))
		}
		if mesh.Normals != nil && mesh.AnimNormals == nil {
			mesh.AnimNormals = (*float32)(nativeAnimationBuffer(mesh.VertexCount * 3))
		}
		if mesh.BoneIds == nil {
			mesh.BoneIds = (*int32)(nativeAnimationBuffer(mesh.VertexCount * 4))
		}
		if mesh.BoneWeights == nil {
			mesh.BoneWeights = (*float32)(nativeAnimationBuffer(mesh.VertexCount * 4))
		}
	}
}

func (s *StylizedScene) loadAnimations(name, path string, model rl.Model) {
	if !isActorModel(name) {
		return
	}
	prepareAnimationMeshes(model)
	set := rl.LoadModelAnimations(path)
	clips := make(map[string]rl.ModelAnimation, len(set))
	for _, animation := range set {
		if rl.IsModelAnimationValid(model, animation) {
			clips[strings.ToLower(animation.GetName())] = animation
		}
	}
	s.animationSets[name] = set
	s.animations[name] = clips
}

func (s *StylizedScene) drawActorModel(name string, id protocol.EntityID, clipName string, loop bool, position rl.Vector3, yaw float32) bool {
	if _, ok := s.models[name]; !ok {
		return false
	}
	model := s.models[name]
	clip, ok := s.animations[name][strings.ToLower(clipName)]
	if !ok {
		clip, ok = s.animations[name]["idle"]
	}
	if ok {
		key := name + "/" + clip.GetName()
		pose := s.actorPoses[id]
		if pose == nil {
			pose = &actorPose{}
			s.actorPoses[id] = pose
		}
		if pose.clip != key {
			pose.clip = key
			pose.started = s.time
		}
		frame := int32((s.time - pose.started) * 30)
		if frame < 0 {
			frame = 0
		}
		if clip.FrameCount > 0 {
			if loop {
				frame %= clip.FrameCount
			} else if frame >= clip.FrameCount {
				frame = clip.FrameCount - 1
			}
		}
		rl.UpdateModelAnimation(model, clip, frame)
	}
	return s.drawModel(name, position, rl.Vector3{X: 1, Y: 1, Z: 1}, yaw, color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func actorMeshVisible(name string, index int) bool {
	switch name {
	case "guardian":
		return index == 1 || index == 5 || index >= 7
	case "ranger":
		return index == 2 || index >= 5
	case "cleric":
		return index == 0 || index >= 3
	default:
		return true
	}
}

func tintColor(base, tint color.RGBA) color.RGBA {
	return color.RGBA{
		R: uint8(uint16(base.R) * uint16(tint.R) / 255),
		G: uint8(uint16(base.G) * uint16(tint.G) / 255),
		B: uint8(uint16(base.B) * uint16(tint.B) / 255),
		A: uint8(uint16(base.A) * uint16(tint.A) / 255),
	}
}

func drawModelGeometry(model rl.Model, name string, position, scale rl.Vector3, yaw float32, tint color.RGBA) {
	transform := rl.MatrixMultiply(rl.MatrixScale(scale.X, scale.Y, scale.Z), rl.MatrixRotateY(-yaw))
	transform = rl.MatrixMultiply(transform, rl.MatrixTranslate(position.X, position.Y, position.Z))
	transform = rl.MatrixMultiply(model.Transform, transform)
	meshes := model.GetMeshes()
	materials := model.GetMaterials()
	meshMaterials := unsafe.Slice(model.MeshMaterial, model.MeshCount)
	for index, mesh := range meshes {
		if !actorMeshVisible(name, index) {
			continue
		}
		material := materials[meshMaterials[index]]
		diffuse := material.GetMap(rl.MapDiffuse)
		original := diffuse.Color
		diffuse.Color = tintColor(original, tint)
		rl.DrawMesh(mesh, material, transform)
		diffuse.Color = original
	}
}

func (s *StylizedScene) closeAnimations() {
	for _, set := range s.animationSets {
		if len(set) > 0 {
			rl.UnloadModelAnimations(set)
		}
	}
}
