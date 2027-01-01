package render

import (
	"image/color"
	"strings"
	"unsafe"

	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type modelPlacement struct {
	scale  rl.Vector3
	origin rl.Vector3
}

type actorPose struct {
	walk                       groundWalk
	cast                       cast46Pose
	stomp                      guardianStomp
	head                       point3
	markFrame                  float32
	bowRun, previousBowRun     float32
	guardianSwing              uint8
	netReleased                bool
	clip                       string
	started                    float32
	last, previous             []rl.Transform
	attackLeft, attackDuration float32
	restart                    bool
	layered                    bool
	transitionStart            float32
	yaw                        float32
	updated                    float32
	yawSet                     bool
}

type actorAttachment struct {
	source     string
	mesh       string
	targetBone string
}

var sharedActorAttachments = map[string][]actorAttachment{
	"skeleton_warrior": {{source: "knight", mesh: "1H_Sword", targetBone: "handslot.r"}, {source: "knight", mesh: "Round_Shield", targetBone: "handslot.l"}},
	"skeleton_archer":  {{source: "rogue", mesh: "2H_Crossbow", targetBone: "handslot.r"}},
	"skeleton_cleric":  {{source: "mage", mesh: "2H_Staff", targetBone: "handslot.r"}},
}

var actorVisibleMeshes = map[string]map[string]bool{
	"guardian":         meshSet("Warrior_Body", "Face", "ShoulderPad.L", "ShoulderPad.R", "Warrior_Sword"),
	"ranger":           meshSet("Ranger", "Cloak", "ArmGuard.L", "ArmGuard.R", "Pouch", "Ranger_Bow"),
	"cleric":           meshSet("Cleric", "Head", "ShoulderPads", "Cleric_Staff"),
	"knight":           meshSet("Knight_ArmLeft", "Knight_ArmRight", "Knight_Body", "Knight_Head", "Knight_LegLeft", "Knight_LegRight", "Knight_Helmet", "Knight_Cape", "1H_Sword", "Round_Shield"),
	"rogue":            meshSet("Rogue_ArmLeft", "Rogue_ArmRight", "Rogue_Body", "Rogue_Head_Hooded", "Rogue_LegLeft", "Rogue_LegRight", "Rogue_Cape", "2H_Crossbow"),
	"mage":             meshSet("Mage_ArmLeft", "Mage_ArmRight", "Mage_Body", "Mage_Head", "Mage_LegLeft", "Mage_LegRight", "Mage_Hat", "Mage_Cape", "2H_Staff", "Spellbook"),
	"skeleton_warrior": meshSet("Skeleton"),
	"skeleton_archer":  meshSet("Skeleton"),
	"skeleton_cleric":  meshSet("Skeleton"),
}

func styledModelNames() []string {
	return []string{
		"player", "guardian", "ranger", "cleric", "arrow",
		"skeleton_warrior", "skeleton_archer", "skeleton_cleric",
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
	case "mage":
		return s.resources.Mage
	case "knight":
		return s.resources.Knight
	case "rogue":
		return s.resources.Rogue
	case "arrow":
		return s.resources.Arrow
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

func normalizeModel(name string, model rl.Model, metadata []meshMetadata) modelPlacement {
	meshes := model.GetMeshes()
	bounds := rl.BoundingBox{}
	hasBounds := false
	for index, mesh := range meshes {
		info := meshInfo(metadata, index)
		if isActorModel(name) && len(metadata) == len(meshes) {
			if !actorMeshVisible(name, info) || !info.skinned {
				continue
			}
		}
		meshBounds := rl.GetMeshBoundingBox(mesh)
		if !hasBounds {
			bounds = meshBounds
			hasBounds = true
			continue
		}
		bounds.Min.X = min(bounds.Min.X, meshBounds.Min.X)
		bounds.Min.Y = min(bounds.Min.Y, meshBounds.Min.Y)
		bounds.Min.Z = min(bounds.Min.Z, meshBounds.Min.Z)
		bounds.Max.X = max(bounds.Max.X, meshBounds.Max.X)
		bounds.Max.Y = max(bounds.Max.Y, meshBounds.Max.Y)
		bounds.Max.Z = max(bounds.Max.Z, meshBounds.Max.Z)
	}
	if !hasBounds {
		bounds = rl.GetModelBoundingBox(model)
	}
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
	case "arrow":
		uniform := float32(1.05) / size.Y
		placement.scale = rl.Vector3{X: uniform, Y: uniform, Z: uniform}
		return placement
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
	case "player", "guardian", "ranger", "cleric", "mage", "knight", "rogue", "skeleton_warrior", "skeleton_archer", "skeleton_cleric":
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
	pointer := rayMemAlloc(size)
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
	// Static geometry is a valid glTF, but cannot supply an actor's poses.
	// The native binding cannot convert a null animation set. Preserve the
	// model for normal requiredActorError diagnostics instead of loading it.
	if model.BoneCount < 1 || model.Bones == nil {
		return
	}
	if s.cryptActors[name] == nil {
		prepareAnimationMeshes(model)
	}
	set := rl.LoadModelAnimations(nativeAssetPath(path))
	clips := make(map[string]rl.ModelAnimation, len(set))
	for _, animation := range set {
		if rl.IsModelAnimationValid(model, animation) {
			clips[strings.ToLower(animation.GetName())] = animation
		}
	}
	s.animationSets[name] = set
	s.animations[name] = clips
	s.animationMixers[name] = newAnimationMixer(model)
}

func (s *StylizedScene) drawActorModel(name string, id protocol.EntityID, clipName string, loop bool, position rl.Vector3, yaw float32) bool {
	return s.drawActorModelTint(name, id, clipName, loop, position, yaw, color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func (s *StylizedScene) drawActorModelMotion(name string, id protocol.EntityID, clipName string, loop, moving bool, position rl.Vector3, yaw float32) bool {
	return s.drawActorModelMotionTint(name, id, clipName, loop, moving, position, yaw, color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func (s *StylizedScene) drawActorModelTint(name string, id protocol.EntityID, clipName string, loop bool, position rl.Vector3, yaw float32, tint color.RGBA) bool {
	return s.drawActorModelMotionTint(name, id, clipName, loop, false, position, yaw, tint)
}

func (s *StylizedScene) drawActorModelMotionTint(name string, id protocol.EntityID, clipName string, loop, moving bool, position rl.Vector3, yaw float32, tint color.RGBA) bool {
	model, ok := s.models[name]
	if !ok {
		return false
	}
	clip, hasClip := actorAnimation(s.animations[name], name, clipName)
	pose := s.actorPoses[id]
	// Dash silhouettes are drawn before the actor. Sample a private copy
	// without advancing the actor's yaw or consuming its attack transition.
	copyPose := tint.A < 255 && name == "guardian"
	if pose == nil {
		pose = &actorPose{}
		if !copyPose {
			s.actorPoses[id] = pose
		}
	} else if copyPose {
		tmp := *pose
		pose = &tmp
	}
	if !pose.yawSet {
		pose.yaw = yaw
		pose.yawSet = true
	}
	if s.time > pose.updated {
		pose.yaw = view.SmoothAngle(pose.yaw, yaw, 22, s.time-pose.updated)
		pose.updated = s.time
	}
	if pose.attackDuration > 0 && (name == "ranger" || name == "cleric") {
		pose.yaw = yaw
	}
	yaw = pose.yaw
	if name == "guardian" && !copyPose {
		yaw = s.blade.turn(yaw)
	}
	progress := float32(0)
	// Shadows render first and share the model's pose buffer across actors.
	if hasClip {
		key := strings.ToLower(clip.GetName())
		rate := attackPlaybackRate(name, clip)
		layered := moving && !loop && clipName != "Death_A"
		changed := pose.clip != key || pose.restart
		if changed || layered != pose.layered {
			pose.previousBowRun = pose.bowRun
			if copyPose {
				pose.previous = pose.last
			} else {
				pose.previous = append(pose.previous[:0], pose.last...)
			}
			pose.transitionStart = s.time
			pose.layered = layered
		}
		if changed {
			pose.clip = key
			pose.started = s.time
			pose.restart = false
			if pose.attackDuration > 0 {
				pose.started -= max(0, pose.attackDuration-pose.attackLeft)
			}
		}
		if pose.attackDuration > 0 {
			rate = float32(clip.FrameCount-1) / animationFPS / pose.attackDuration
			progress = max(0, min(1, (s.time-pose.started)/pose.attackDuration))
			if name == "ranger" || name == "cleric" {
				// Keep the release on the same snapshot as the projectile.
				if pose.attackLeft > pose.attackDuration*.5 {
					progress = min(progress, .499)
				} else {
					progress = max(progress, .5)
				}
			}
		}
		request := animationPoseRequest{clip: clip, frame: animationFrame(clip, max(0, s.time-pose.started)*rate, loop), loop: loop, transition: 1}
		if name == "cleric" && key == "spell1" && pose.attackDuration > 0 {
			request.frame = progress * float32(clip.FrameCount-1)
		}
		if name == "skeleton_archer" && pose.markFrame > 0 {
			request.frame = pose.markFrame * float32(clip.FrameCount-1)
		}
		if name == "guardian" && pose.attackDuration > 0 && key == "sword_attack" {
			t := swordTempo(1 - pose.attackLeft/pose.attackDuration)
			if rig := s.cryptActors[name]; rig != nil && pose.guardianSwing > 0 {
				// All three arcs launch from the opening guard of Sword_Attack.
				request.frame = 0
				request.guardian = rig
				request.swing, request.progress = pose.guardianSwing, t
			} else {
				// Frame 24 of 49 is the fallback clip's contact pose.
				request.frame = (min(t/.6, 1)*24 + max(0, t-.6)*25/.4) * float32(clip.FrameCount-1) / 49
			}
		}
		if loop && (moving || name == "cleric" && clipName == "Idle") {
			request.frame = animationFrame(clip, s.time, true)
		}
		if moving && loop && pose.walk.ready && clipName == "Running_A" {
			request.frame = stepUnit(pose.walk.cycle) * float32(max(0, clip.FrameCount-1))
		}
		if age := max(0, s.time-pose.transitionStart); age < animationTransition {
			request.previous = pose.previous
			request.transition = age / animationTransition
			if name == "cleric" && key == "spell1" && progress >= .5 {
				request.transition = 1
			}
		}
		if name == "ranger" {
			target := float32(0)
			if clipName == "Running_A" {
				target = 1
			}
			pose.bowRun = pose.previousBowRun + (target-pose.previousBowRun)*swingEase(request.transition)
			if len(pose.previous) == 0 {
				pose.bowRun = target
			}
		}
		if layered {
			if locomotion, exists := actorAnimation(s.animations[name], name, "Running_A"); exists {
				request.locomotion = &locomotion
				request.locomotionFrame = animationFrame(locomotion, s.time, true)
				if pose.walk.ready {
					request.locomotionFrame = stepUnit(pose.walk.cycle) * float32(max(0, locomotion.FrameCount-1))
				}
			}
		}
		if mixer := s.animationMixers[name]; mixer != nil {
			if name == "cleric" && clipName == "Idle" && key == "idle_weapon" {
				request.clericIdle = s.cryptActors[name]
			}
			// Spell1 ends with the staff held low across the body. Return
			// to the next stance while the casting hand is still extended.
			if name == "cleric" && key == "spell1" {
				request.castingCleric = s.cryptActors[name]
				request.progress = progress
				request.recoveryWeight = clericRecovery(progress)
				if request.locomotion != nil {
					request.recoveryClip = request.locomotion
					request.recoveryFrame = request.locomotionFrame
				} else if idle, ok := actorAnimation(s.animations[name], name, "Idle"); ok {
					request.recoveryClip = &idle
					request.recoveryFrame = animationFrame(idle, s.time, true)
					request.clericIdle = s.cryptActors[name]
				}
			}
			if (name == "ranger" && (clipName == "Running_A" || clipName == "Idle" || key == "bow_shoot")) ||
				(name == "cleric" && (clipName == "Running_A" || (request.recoveryClip != nil && request.locomotion != nil))) {
				request.carryRig = s.cryptActors[name]
				request.carryScale = s.placements[name].scale.Y
			}
			mixer.update(model, request, s.cryptActors[name] == nil)
			s.poseTransforms[name] = unsafe.Slice(mixer.poses, mixer.animation.BoneCount)
			if !copyPose {
				pose.last = append(pose.last[:0], s.poseTransforms[name]...)
			}
		} else {
			rl.UpdateModelAnimation(model, clip, int32(request.frame))
		}
	}
	if !s.shadowPass {
		s.setFloat("actorLight", 1)
		defer s.setFloat("actorLight", 0)
	}
	if rig := s.cryptActors[name]; rig != nil && hasClip {
		stamp := guardianStomp{}
		var cast cast46Pose
		var head *point3
		if !copyPose && !rig.dead && tint.A == 255 {
			head = &pose.head
			cast = pose.cast
			if name == "guardian" {
				stamp = pose.stomp
			}
		}
		s.drawCryptActor(name, rig, position, yaw, tint, clipName == "Throw", pose.netReleased, progress, pose.bowRun, stamp, head, &pose.walk, cast)
		return true
	} else if !s.drawModel(name, position, rl.Vector3{X: 1, Y: 1, Z: 1}, yaw, tint) {
		return false
	}
	s.drawActorAttachments(name, position, yaw, tint)
	return true
}

func meshInfo(metadata []meshMetadata, index int) meshMetadata {
	if index >= 0 && index < len(metadata) {
		return metadata[index]
	}
	return meshMetadata{bone: -1}
}

func actorMeshVisible(name string, info meshMetadata) bool {
	if info.name == "Skeleton_Mage_Hat" {
		return false
	}
	if info.name == "" {
		return true
	}
	allowed := actorVisibleMeshes[name]
	if len(allowed) == 0 {
		return true
	}
	return allowed[info.name]
}

func meshSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func tintColor(base, tint color.RGBA) color.RGBA {
	return color.RGBA{
		R: uint8(uint16(base.R) * uint16(tint.R) / 255),
		G: uint8(uint16(base.G) * uint16(tint.G) / 255),
		B: uint8(uint16(base.B) * uint16(tint.B) / 255),
		A: uint8(uint16(base.A) * uint16(tint.A) / 255),
	}
}

func modelBoneMatrices(model rl.Model) []rl.Matrix {
	for _, mesh := range model.GetMeshes() {
		if mesh.BoneMatrices != nil {
			return unsafe.Slice(mesh.BoneMatrices, mesh.BoneCount)
		}
	}
	return nil
}

func (s *StylizedScene) drawMeshGeometry(mesh rl.Mesh, material rl.Material, transform rl.Matrix, tint color.RGBA) {
	diffuse := material.GetMap(rl.MapDiffuse)
	original := diffuse.Color
	diffuse.Color = tintColor(original, tint)
	s.outline.mesh(mesh, material, transform)
	diffuse.Color = original
}

func (s *StylizedScene) drawModelGeometry(model rl.Model, name string, metadata []meshMetadata, position, scale rl.Vector3, yaw float32, tint color.RGBA, onlyMesh string, poses []rl.Transform) {
	transform := modelTransform(position, scale, yaw)
	transform = rl.MatrixMultiply(model.Transform, transform)
	meshes := model.GetMeshes()
	materials := model.GetMaterials()
	meshMaterials := unsafe.Slice(model.MeshMaterial, model.MeshCount)
	bones := modelBoneMatrices(model)
	for index, mesh := range meshes {
		info := meshInfo(metadata, index)
		if onlyMesh != "" {
			if info.name != onlyMesh {
				continue
			}
		} else if !actorMeshVisible(name, info) {
			continue
		}
		meshTransform := transform
		if !info.skinned && info.hasBind && info.bone >= 0 && info.bone < len(poses) {
			attachment := attachmentPoseMatrix(poses[info.bone], info.bind)
			meshTransform = attachmentModelMatrix(transform, attachment)
		} else if !info.skinned && info.bone >= 0 && info.bone < len(bones) {
			meshTransform = attachmentModelMatrix(transform, bones[info.bone])
		}

		s.drawMeshGeometry(mesh, materials[meshMaterials[index]], meshTransform, tint)
	}
}

func (s *StylizedScene) drawActorAttachments(targetName string, position rl.Vector3, yaw float32, tint color.RGBA) {
	target := s.models[targetName]
	bones := modelBoneMatrices(target)
	if len(bones) == 0 {
		return
	}
	poses := s.poseTransforms[targetName]
	position, scale := s.placeModel(targetName, position, rl.Vector3{X: 1, Y: 1, Z: 1}, yaw)
	transform := modelTransform(position, scale, yaw)
	transform = rl.MatrixMultiply(target.Transform, transform)
	for _, attachment := range sharedActorAttachments[targetName] {
		source := s.models[attachment.source]
		meshes := source.GetMeshes()
		materials := source.GetMaterials()
		meshMaterials := unsafe.Slice(source.MeshMaterial, source.MeshCount)
		for index, info := range s.modelMeshes[attachment.source] {
			if info.name != attachment.mesh || index >= len(meshes) {
				continue
			}
			boneName := info.boneName
			if attachment.targetBone != "" {
				boneName = attachment.targetBone
			}
			bone := modelBoneIndex(target, boneName)
			if bone < 0 || bone >= len(bones) {
				continue
			}
			meshTransform := attachmentModelMatrix(transform, bones[bone])
			if attachment.targetBone != "" {
				targetBinds := target.GetBindPose()
				if bone < len(targetBinds) {
					pose := attachmentBonePoseMatrix(bones[bone], targetBinds[bone])
					meshTransform = attachmentModelMatrix(transform, pose)
				}
			} else if info.hasBind && bone < len(poses) {
				pose := attachmentPoseMatrix(poses[bone], info.bind)
				meshTransform = attachmentModelMatrix(transform, pose)
			}
			// Scale the centered equipment in socket space, keeping the grip fixed.
			meshTransform = rl.MatrixMultiply(rl.MatrixScale(.76, .76, .76), meshTransform)
			material := materials[meshMaterials[index]]
			if s.shadowPass {
				material.Shader = s.depthShader
			} else {
				material.Shader = s.shader
			}
			s.drawMeshGeometry(meshes[index], material, meshTransform, tintColor(tint, color.RGBA{159, 165, 171, 255}))
			s.drawCalls++
			if s.shadowPass {
				s.shadowDraws++
			}
		}
	}
}

func (s *StylizedScene) closeAnimations() {
	// Drop non-owning references before freeing the unique native allocations.
	s.undeadBank = nil
	clear(s.animations)
	for name, set := range s.animationSets {
		delete(s.animationSets, name)
		if len(set) > 0 {
			rl.UnloadModelAnimations(set)
		}
	}
}
