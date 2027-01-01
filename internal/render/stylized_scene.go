package render

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type styledMaterial uint8

const (
	materialStone styledMaterial = iota
	materialWall
	materialTrim
	materialMetal
	materialWood
	materialCloth
	materialLeather
	materialBone
	materialSkin
	materialRoyal
)

type surfaceStyle struct {
	specular float32
}

type styledTorch struct {
	room       *dungeon.Room
	position   protocol.Vec2
	phase, yaw float32
}

type StylizedScene struct {
	outline             *wardOutline
	fireRoots           [3]point3
	effects             *skillFrame
	ward                *shieldMark
	blade               bladeMotion
	gesture             float32
	reaction            bodyReaction
	scenes              map[dungeon.Rect]battleScene
	ambientShadow       contactShadow
	exploration         *exploration
	mask, depthMask     roomMask
	world               cryptWorld
	dungeon             *dungeon.Dungeon
	resources           ResourcePaths
	root                string
	meshes              map[styledMesh]rl.Mesh
	materials           map[styledMaterial]rl.Material
	models              map[string]rl.Model
	cryptActors         map[string]*cryptRig
	modelMeshes         map[string][]meshMetadata
	placements          map[string]modelPlacement
	animations          map[string]map[string]rl.ModelAnimation
	animationSets       map[string][]rl.ModelAnimation // owning native buffers only
	undeadBank          *undeadAnimationBank
	animationMixers     map[string]*animationMixer
	poseTransforms      map[string][]rl.Transform
	actorPoses          map[protocol.EntityID]*actorPose
	gates               *gateSet
	shader              rl.Shader
	depthShader         rl.Shader
	depthMaterial       rl.Material
	shadowTarget        rl.RenderTexture2D
	shadowAttempted     bool // do not retry an unsupported framebuffer or duplicate a retained target
	shadowsEnabled      bool
	shadowPass          bool
	locations           map[string]int32
	scalarUniforms      map[int32]uint32
	torches             []styledTorch
	litTorches          int
	particles           [128]styledParticle
	particleCursor      int
	emissionAccumulator float32
	lastHitID           protocol.EntityID
	time                float32
	drawCalls           int
	shadowDraws         int

	foreground         foregroundReveal
	foregroundUniforms foregroundUniforms
	focusUniform       heroFocusUniform
	// Optional diagnostic observer of final crypt mesh submissions (nil in play).
	observeCryptPart func(name string, shadow bool, part int, world, base rl.Matrix)
}

func (s *StylizedScene) bindMap(d *dungeon.Dungeon) {
	s.exploration = nil // a parked scene must not retain rooms from the previous map
	s.foreground = foregroundReveal{}
	s.dungeon = d
	s.torches = nil
	for i, prop := range d.Props {
		if prop.Kind == dungeon.Brazier {
			s.torches = append(s.torches, styledTorch{yaw: prop.Yaw, room: d.Room(d.FindRoom(prop.Position)), position: prop.Position, phase: float32(i) * 1.71})
		}
	}
}

func newStylizedScene(d *dungeon.Dungeon, root string, gates *gateSet, disableShadows bool) *StylizedScene {
	root = resolveAssetRoot(root)
	rl.TraceLog(rl.LogInfo, "STYLIZED: asset root %s", root)
	s := &StylizedScene{
		dungeon: d, root: root, resources: loadResourcePaths(root),
		meshes: make(map[styledMesh]rl.Mesh), materials: make(map[styledMaterial]rl.Material),
		models: make(map[string]rl.Model), modelMeshes: make(map[string][]meshMetadata), placements: make(map[string]modelPlacement),
		animations: make(map[string]map[string]rl.ModelAnimation), animationSets: make(map[string][]rl.ModelAnimation), animationMixers: make(map[string]*animationMixer), poseTransforms: make(map[string][]rl.Transform),
		actorPoses: make(map[protocol.EntityID]*actorPose), gates: gates, locations: make(map[string]int32), scalarUniforms: make(map[int32]uint32),
	}
	s.bindMap(d)
	fragment := strings.ReplaceAll(styledFragmentShader, "TORCH_CAPACITY", strconv.Itoa(dungeon.MaxTorches+5))
	s.shader = rl.LoadShaderFromMemory(styledVertexShader, fragment)
	s.foregroundUniforms = makeForegroundUniforms(s.shader)
	s.focusUniform = makeHeroFocusUniform(s.shader)
	s.mask = newRoomMask(s.shader)
	if rl.IsShaderValid(s.shader) {
		s.shader.UpdateLocation(rl.ShaderLocMapNormal, rl.GetShaderLocation(s.shader, "texture1"))
		for _, name := range []string{"armorHeat", "armorTime", "swarmGlow", "ghost", "actorLight", "viewPos", "lightDirection", "lightColor", "fogColor", "fogDensity", "torchCount", "torchPositions[0]", "torchColors[0]", "useNormalMap", "specularStrength", "shadowMap", "lightMatrix", "shadowsEnabled", "shadowTexelSize"} {
			s.locations[name] = rl.GetShaderLocation(s.shader, name)
		}
	}
	s.meshes[styledBlock] = genBeveledBlock()
	s.meshes[styledCylinder] = rl.GenMeshCylinder(.5, 1, 16)
	s.meshes[styledCone] = rl.GenMeshCone(.5, 1, 16)
	s.meshes[styledSphere] = rl.GenMeshSphere(.5, 12, 16)
	s.meshes[styledTorus] = rl.GenMeshTorus(.32, .09, 10, 16)
	s.meshes[styledCape] = genCapeMesh()
	s.meshes[styledShield] = genShieldMesh()
	s.meshes[styledBlade] = genBladeMesh()
	s.createMaterials()
	s.cryptActors = make(map[string]*cryptRig)
	for _, name := range styledModelNames() {
		s.loadModel(name)
	}
	// Legacy attachment donors are only needed for nonstandard enemy rigs.
	for name, attachments := range sharedActorAttachments {
		if _, ok := s.models[name]; !ok || s.cryptActors[name] != nil {
			continue
		}
		for _, a := range attachments {
			if _, ok := s.models[a.source]; !ok {
				s.loadModel(a.source)
			}
		}
	}
	s.ambientShadow = makeContactShadow()
	s.world = makeCryptWorld(d)
	s.setShadowsEnabled(!disableShadows)
	return s
}

func (s *StylizedScene) createMaterials() {
	definitions := []struct {
		key    styledMaterial
		albedo string
		normal string
	}{
		{materialStone, s.resources.StoneAlbedo, s.resources.StoneNormal},
		{materialWall, s.resources.WallAlbedo, s.resources.WallNormal},
		{materialTrim, s.resources.WallAlbedo, s.resources.WallNormal},
		{materialMetal, s.resources.MetalAlbedo, s.resources.MetalNormal},
		{materialWood, s.resources.WoodAlbedo, s.resources.WoodNormal},
		{materialRoyal, "king/patina.png", ""},
		{materialCloth, "", ""}, {materialLeather, "", ""}, {materialBone, "", ""}, {materialSkin, "", ""},
	}
	for _, definition := range definitions {
		material := rl.LoadMaterialDefault()
		if rl.IsShaderValid(s.shader) {
			material.Shader = s.shader
		}
		if texture, ok := s.loadTexture(definition.albedo); ok {
			material.GetMap(rl.MapDiffuse).Texture = texture
		}
		if texture, ok := s.loadTexture(definition.normal); ok {
			material.GetMap(rl.MapNormal).Texture = texture
		}
		s.materials[definition.key] = material
	}
}

func (s *StylizedScene) loadTexture(name string) (rl.Texture2D, bool) {
	path := resourcePath(s.root, name)
	if path == "" {
		return rl.Texture2D{}, false
	}
	if _, err := os.Stat(path); err != nil {
		return rl.Texture2D{}, false
	}
	texture := rl.LoadTexture(nativeAssetPath(path))
	if !rl.IsTextureValid(texture) {
		rl.TraceLog(rl.LogWarning, "STYLIZED: cannot load texture %s", path)
		return rl.Texture2D{}, false
	}
	rl.SetTextureFilter(texture, rl.FilterBilinear)
	return texture, true
}

func (s *StylizedScene) loadModel(name string) {
	path := resourcePath(s.root, s.configuredModelPath(name))
	extension := strings.ToLower(filepath.Ext(path))
	if path == "" || (extension != ".glb" && extension != ".gltf") {
		if path != "" {
			rl.TraceLog(rl.LogWarning, "STYLIZED: %s must be GLB/glTF, using procedural fallback", path)
		}
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	metadata, trustedBank, err := readModelMetadataBank(path, name)
	if err != nil {
		rl.TraceLog(rl.LogWarning, "STYLIZED: cannot read mesh metadata %s: %v", path, err)
		if isActorModel(name) {
			return
		}
	}
	model := rl.LoadModel(nativeAssetPath(path))
	if !rl.IsModelValid(model) {
		rl.TraceLog(rl.LogWarning, "STYLIZED: cannot load model %s, using procedural fallback", path)
		return
	}
	if isActorModel(name) && len(metadata) != int(model.MeshCount) {
		// In particular, LoadModel can produce a valid one-mesh cube when its
		// native file reader could not open a file that Go successfully examined.
		rl.TraceLog(rl.LogWarning, "STYLIZED: %s: imported mesh count does not match the character asset", path)
		rl.UnloadModel(model)
		return
	}
	if rl.IsShaderValid(s.shader) {
		materials := model.GetMaterials()
		for index := range materials {
			materials[index].Shader = s.shader
		}
	}
	resolveMeshBones(model, metadata)
	if name == "guardian" || name == "ranger" || name == "cleric" {
		if err := applySkinBindPose(model, path); err != nil {
			rl.TraceLog(rl.LogWarning, "STYLIZED: cannot load skin bind pose %s: %v", path, err)
		}
	}
	s.cryptActors[name] = makeCryptRig(name, model)
	if isActorModel(name) && s.cryptActors[name] == nil {
		centerAttachmentMeshes(model, metadata)
	}
	s.modelMeshes[name] = metadata
	s.placements[name] = normalizeModel(name, model, metadata)
	if name == "arrow" {
		model.Transform = rl.MatrixMultiply(rl.MatrixRotateX(math.Pi/2), model.Transform)
	}
	if strings.HasPrefix(name, "skeleton_") {
		model.Transform = rl.MatrixMultiply(rl.MatrixRotateX(math.Pi/2), model.Transform)
	}
	s.loadActorAnimationBank(name, path, model, metadata, trustedBank)
	s.models[name] = model
}

var surfaceStyles = map[styledMaterial]surfaceStyle{
	materialStone: {specular: .06}, materialWall: {specular: .08}, materialTrim: {specular: .1},
	materialMetal: {specular: .7}, materialWood: {specular: .12}, materialCloth: {specular: .03},
	materialLeather: {specular: .16}, materialBone: {specular: .14}, materialSkin: {specular: .08},
}

func (s *StylizedScene) draw(mesh styledMesh, materialKey styledMaterial, position, scale rl.Vector3, yaw float32, tint color.RGBA) {
	material := s.materials[materialKey]
	if s.shadowPass {
		material = s.depthMaterial
	} else {
		material.GetMap(rl.MapDiffuse).Color = tint
		normalMap := int32(0)
		if material.GetMap(rl.MapNormal).Texture.ID != 0 {
			normalMap = 1
		}
		s.setInt("useNormalMap", normalMap)
		s.setFloat("specularStrength", surfaceStyles[materialKey].specular)
	}
	s.outline.mesh(s.meshes[mesh], material, modelTransform(position, scale, yaw))
	s.drawCalls++
	if s.shadowPass {
		s.shadowDraws++
	}
}

func (s *StylizedScene) segment(start, end rl.Vector3, width float32, materialKey styledMaterial, tint color.RGBA) {
	s.segmentMesh(styledCylinder, start, end, width, materialKey, tint)
}

func (s *StylizedScene) segmentMesh(mesh styledMesh, start, end rl.Vector3, width float32, materialKey styledMaterial, tint color.RGBA) {
	material := s.materials[materialKey]
	if s.shadowPass {
		material = s.depthMaterial
	} else {
		material.GetMap(rl.MapDiffuse).Color = tint
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", surfaceStyles[materialKey].specular)
	}
	s.outline.mesh(s.meshes[mesh], material, segmentTransform(start, end, width))
	s.drawCalls++
	if s.shadowPass {
		s.shadowDraws++
	}
}

func (s *StylizedScene) drawModel(name string, position, scale rl.Vector3, yaw float32, tint color.RGBA) bool {
	return s.drawModelPart(name, position, scale, yaw, tint, "")
}

func (s *StylizedScene) drawModelPart(name string, position, scale rl.Vector3, yaw float32, tint color.RGBA, onlyMesh string) bool {
	model, ok := s.models[name]
	if !ok {
		return false
	}
	materials := model.GetMaterials()
	if s.shadowPass {
		for index := range materials {
			materials[index].Shader = s.depthShader
		}
	} else {
		useNormal := int32(0)
		for _, material := range materials {
			if material.GetMap(rl.MapNormal).Texture.ID != 0 {
				useNormal = 1
			}
		}
		s.setInt("useNormalMap", useNormal)
		s.setFloat("specularStrength", .2)
		for index := range materials {
			materials[index].Shader = s.shader
		}
	}
	position, scale = s.placeModel(name, position, scale, yaw)
	s.drawModelGeometry(model, name, s.modelMeshes[name], position, scale, yaw, tint, onlyMesh, s.poseTransforms[name])
	if s.shadowPass {
		for index := range materials {
			materials[index].Shader = s.shader
		}
		s.shadowDraws++
	}
	s.drawCalls++
	return true
}

// OpenGL uniform values persist on their program across draws and passes.
// Avoid crossing the Windows DLL boundary for repeated material switches.
func (s *StylizedScene) scalarChanged(loc int32, bits uint32) bool {
	if loc < 0 {
		return false
	}
	if s.scalarUniforms == nil {
		s.scalarUniforms = make(map[int32]uint32)
	}
	if last, ok := s.scalarUniforms[loc]; ok && last == bits {
		return false
	}
	s.scalarUniforms[loc] = bits
	return true
}
func (s *StylizedScene) setFloat(name string, value float32) {
	if location, ok := s.locations[name]; ok && s.scalarChanged(location, math.Float32bits(value)) {
		rl.SetShaderValue(s.shader, location, []float32{value}, rl.ShaderUniformFloat)
	}
}

func (s *StylizedScene) setInt(name string, value int32) {
	if location, ok := s.locations[name]; ok && s.scalarChanged(location, uint32(value)) {
		// raylib reads these four bytes as a GLint, even with the Go float slice API.
		rl.SetShaderValue(s.shader, location, []float32{math.Float32frombits(uint32(value))}, rl.ShaderUniformInt)
	}
}

func (s *StylizedScene) setVector(name string, value rl.Vector3) {
	if location, ok := s.locations[name]; ok {
		rl.SetShaderValue(s.shader, location, []float32{value.X, value.Y, value.Z}, rl.ShaderUniformVec3)
	}
}

func (s *StylizedScene) Update(snapshot protocol.Snapshot, camera rl.Camera3D, target rl.Vector3, dt float32) {
	s.time += dt
	s.drawCalls = 0
	s.registerHitParticles(snapshot)
	s.updateParticles(dt, target)
	s.setVector("viewPos", camera.Position)
	s.setVector("lightDirection", rl.Vector3Normalize(rl.Vector3{X: -.48, Y: -1, Z: -.32}))
	s.setVector("lightColor", rl.Vector3{X: .68, Y: .72, Z: .82})
	s.setVector("fogColor", rl.Vector3{X: .055, Y: .065, Z: .09})
	s.setFloat("fogDensity", .022)
	// Light selection must stay independent of the camera and party position.
	positions := make([]float32, 0, len(s.torches)*3)
	colors := make([]float32, 0, len(s.torches)*3)
	count := 0
	for _, torch := range s.torches {
		if torch.room != nil && !torch.room.Visited {
			continue
		}
		position := worldPosition(torch.position, 1.65)
		flicker := firePower(frameTime(snapshot), torch.phase)
		positions = append(positions, position.X, position.Y, position.Z)
		heat := float32(0)
		if k := snapshot.King; k != nil {
			heat = 1
			if k.Action == protocol.Approach && k.End-k.Start == config.KingIntro {
				heat = kingProgress(snapshot)
			}
		}
		glow := v3(2.4+.68*heat, 1.05-.43*heat, .32+.26*heat)
		if torch.room != nil && heat == 0 {
			glow = regionLight(torch.room.Region, glow)
		}
		colors = append(colors, glow.X*flicker, glow.Y*flicker, glow.Z*flicker)
		count++
	}
	s.litTorches = count
	// One extra light follows the party's Guardian without displacing torches.
	for _, hero := range snapshot.Players {
		if hero.Dead || hero.Class != protocol.Guardian || hero.AvatarUntil <= frameTime(snapshot) {
			continue
		}
		t := frameTime(snapshot)
		glow := 1.55 * armorHeat(hero, t) * firePower(t, 0)
		positions = append(positions, hero.Position.X, 1.56, hero.Position.Y)
		colors = append(colors, glow, .34*glow, .06*glow)
		count++
		break
	}
	stormFlashes(snapshot, func(p protocol.Vec2, f, size float32, _ uint64) {
		if count >= dungeon.MaxTorches+5 {
			return
		}
		glow := f * size * 5
		positions = append(positions, p.X, 2.4, p.Y)
		colors = append(colors, .33*glow, .69*glow, glow)
		count++
	})
	s.setInt("torchCount", int32(count))
	if count > 0 {
		if location, ok := s.locations["torchPositions[0]"]; ok {
			rl.SetShaderValueV(s.shader, location, positions, rl.ShaderUniformVec3, int32(count))
		}
		if location, ok := s.locations["torchColors[0]"]; ok {
			rl.SetShaderValueV(s.shader, location, colors, rl.ShaderUniformVec3, int32(count))
		}
	}
}

func (s *StylizedScene) visible(position protocol.Vec2, radius float32, target rl.Vector3) bool {
	point := worldPosition(position, 0)
	distance := float32(34)
	if s.shadowPass {
		distance = 20
	}
	return rl.Vector3DistanceSqr(point, target) <= (distance+radius)*(distance+radius)
}

func (s *StylizedScene) Close() {
	s.ambientShadow.close()
	s.world.close()
	for _, rig := range s.cryptActors {
		if rig != nil {
			for _, part := range rig.parts {
				releaseSculpture(part)
			}
		}
	}
	for _, mixer := range s.animationMixers {
		mixer.close()
	}
	s.closeShadowResources()
	s.closeAnimations()
	for _, model := range s.models {
		defaults := rl.LoadMaterialDefault()
		defaultTexture := defaults.GetMap(rl.MapDiffuse).Texture.ID
		unloaded := make(map[uint32]bool)
		for _, material := range model.GetMaterials() {
			for mapIndex := int32(0); mapIndex < rl.MaxMaterialMaps; mapIndex++ {
				texture := material.GetMap(mapIndex).Texture
				if texture.ID != 0 && texture.ID != defaultTexture && !unloaded[texture.ID] {
					rl.UnloadTexture(texture)
					unloaded[texture.ID] = true
				}
			}
		}
		rl.UnloadMaterial(defaults)
		rl.UnloadModel(model)
	}
	for _, material := range s.materials {
		unloadMaterialPreservingShader(material)
	}
	for key, mesh := range s.meshes {
		switch key {
		case styledBlock, styledCape, styledShield, styledBlade:
			mesh.Vertices = nil
			mesh.Normals = nil
			mesh.Texcoords = nil
		}
		rl.UnloadMesh(&mesh)
	}
	if rl.IsShaderValid(s.shader) {
		rl.UnloadShader(s.shader)
	}
}
