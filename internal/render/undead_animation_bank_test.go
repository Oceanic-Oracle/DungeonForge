package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var bankRoles = []string{"skeleton_warrior", "skeleton_archer", "skeleton_cleric"}

func TestOnlyValidatedAnimationAssetsShare(t *testing.T) {
	for _, role := range bankRoles {
		path := filepath.Join("../../assets/stylized/models", role+".glb")
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if !recognizedSkeletonBank(role, b) || recognizedSkeletonBank("guardian", b) {
			t.Fatal(role, "identity")
		}
		b[len(b)-1] ^= 1
		if recognizedSkeletonBank(role, b) {
			t.Fatal(role, "custom binary recognized as original")
		}
	}
	if completeUndeadBank(rl.Model{}, nil) != nil || ((*undeadAnimationBank)(nil)).supports(rl.Model{}) {
		t.Fatal("accepted a partial bank")
	}
}
func sameClipPose(a, b rl.ModelAnimation) bool {
	if a.GetName() != b.GetName() || a.FrameCount != b.FrameCount || a.BoneCount != b.BoneCount || !slices.Equal(a.GetBones(), b.GetBones()) {
		return false
	}
	af, bf := unsafe.Slice(a.FramePoses, a.FrameCount), unsafe.Slice(b.FramePoses, b.FrameCount)
	for i, pa := range af {
		n := int(a.BoneCount) * int(unsafe.Sizeof(rl.Transform{}))
		if !bytes.Equal(unsafe.Slice((*byte)(unsafe.Pointer(pa)), n), unsafe.Slice((*byte)(unsafe.Pointer(bf[i])), n)) {
			return false
		}
	}
	return true
}

// A changed but valid model must keep its own clip storage, including when
// only some clips load. Exercise the real glTF decoder, not a mock signature.
func checkIndependentBankFallback(t *testing.T, scene *StylizedScene) {
	t.Helper()
	const role = "skeleton_archer"
	model := scene.models[role]
	orig, err := os.ReadFile(resourcePath(scene.root, scene.configuredModelPath(role)))
	if err != nil {
		t.Fatal(err)
	}
	jlen := int(binary.LittleEndian.Uint32(orig[12:16]))
	var doc map[string]json.RawMessage
	if err = json.Unmarshal(orig[20:20+jlen], &doc); err != nil {
		t.Fatal(err)
	}
	var anims []json.RawMessage
	if err = json.Unmarshal(doc["animations"], &anims); err != nil {
		t.Fatal(err)
	}
	baseBones := slices.Clone(model.GetBones())
	baseBones[0].Parent = 7777
	alt := model
	alt.Bones = &baseBones[0]
	if scene.undeadBank.supports(alt) {
		t.Fatal("mismatched bone hierarchy shares bank")
	}
	for _, size := range []int{len(anims), 2, 0} {
		dir := t.TempDir()
		path := filepath.Join(dir, role+".glb")
		if size > 0 {
			body, err := json.Marshal(anims[:size])
			if err != nil {
				t.Fatal(err)
			}
			doc["animations"] = body
			body, err = json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			for len(body)%4 != 0 {
				body = append(body, ' ')
			}
			data := append(slices.Clone(orig[:20]), body...)
			data = append(data, orig[20+jlen:]...)
			binary.LittleEndian.PutUint32(data[8:], uint32(len(data)))
			binary.LittleEndian.PutUint32(data[12:], uint32(len(body)))
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		meta, eligible, err := readModelMetadataBank(path, role)
		if eligible || (err != nil) != (size == 0) {
			t.Fatalf("custom model eligibility or read error %d: %v %v", size, eligible, err)
		}
		local := &StylizedScene{cryptActors: map[string]*cryptRig{role: scene.cryptActors[role]}, animations: make(map[string]map[string]rl.ModelAnimation), animationSets: make(map[string][]rl.ModelAnimation), animationMixers: make(map[string]*animationMixer), undeadBank: scene.undeadBank}
		if size == 0 {
			// Missing files are rejected by the normal scene entry before raylib opens them.
			local.root = dir
			local.resources.SkeletonArcher = filepath.Base(path)
			local.loadModel(role)
		} else {
			local.loadActorAnimationBank(role, path, model, meta, eligible)
		}
		if len(local.animationSets[role]) != size || len(local.animations[role]) != size || (size != 95 && completeUndeadBank(model, local.animations[role]) != nil) {
			t.Fatalf("unexpected owner or partial bank for %d", size)
		}
		for k, c := range local.animations[role] {
			ref, ok := scene.undeadBank.clips[k]
			if !ok || c.FramePoses == ref.FramePoses || !sameClipPose(c, ref) {
				t.Fatalf("custom clip %s alias or content difference", k)
			}
		}
		local.animationMixers[role].close()
		local.closeAnimations()
		local.closeAnimations()
		if len(local.animationSets) != 0 || local.undeadBank != nil || len(local.animations) != 0 || len(scene.undeadBank.clips) != 95 {
			t.Fatal("failed, partial or repeated cleanup affected owner")
		}
	}
}

// Preserve all IEEE-754 depth bits when comparing the real shadow pass; the
// stock framebuffer color attachment is white even where a caster wrote depth.
const bankDepthCaptureFS = `#version 330
in vec2 fragTexCoord; uniform sampler2D texture0; out vec4 finalColor;
void main(){uint d=floatBitsToUint(texture(texture0,fragTexCoord).r);
finalColor=vec4(uvec4(d&255u,(d>>8)&255u,(d>>16)&255u,(d>>24)&255u))/255.;}`

func bankTextureHash(t *testing.T, tex rl.Texture2D) [32]byte {
	t.Helper()
	im := rl.LoadImageFromTexture(tex)
	if im == nil || im.Data == nil {
		t.Fatal("texture readback")
	}
	defer rl.UnloadImage(im)
	if im.Format != rl.UncompressedR8g8b8a8 {
		t.Fatalf("expected RGBA8, got %v", im.Format)
	}
	return sha256.Sum256(unsafe.Slice((*byte)(im.Data), int(im.Width)*int(im.Height)*4))
}

type bankFrame struct {
	color, depth [32]byte
	draw, shadow int
}

func bankSceneFrame(t *testing.T, r *Renderer, frame int, card, depth rl.RenderTexture2D, depthRead rl.Shader) bankFrame {
	t.Helper()
	s := r.stylized
	at := r.dungeon.AllRooms()[0].Bounds.Center()
	target := v3(at.X, .75, at.Y)
	cam := rl.NewCamera3D(rl.Vector3Add(target, v3(4, 4.0, 7.2)), target, v3(0, 1, 0), 37, rl.CameraPerspective)
	r.camera, r.cameraTarget = cam, target
	snap := p.Snapshot{RunID: 1, Tick: uint64(20 + frame*4), SwarmTick: float64(20 + frame*4)}
	for i, k := range []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonCleric} {
		pos := at.Add(p.Vec2{X: float32(i-1) * 1.55, Y: float32((frame+i)%6) * .08})
		e := p.EnemyState{ID: p.EntityID(20 + i), Kind: k, Position: pos, Aim: at.Add(p.Vec2{X: .8, Y: 3}), HP: 80, MaxHP: 80}
		// All three share one bank, but play different actions and phases together.
		phase := (frame + 2*i) % 12
		switch {
		case phase < 3:
			e.Velocity = p.Vec2{X: .82, Y: .25}
		case phase < 7:
			e.State = []string{"attack", "shoot", "heal"}[i]
		case phase < 10:
			e.Dead = true
			e.HP = 0
		default:
			e.State = "idle"
		}
		snap.Enemies = append(snap.Enemies, e)
	}
	snap.Rooms = append(snap.Rooms, p.RoomState{ID: r.dungeon.AllRooms()[0].ID, Visited: true})
	r.updateRoomLighting(snap)
	r.prepareScenes(snap)
	s.Update(snap, cam, target, 0)
	s.time = float32(frame) * .13
	s.RenderShadows(snap, target, r.geometry)
	shadows := s.shadowDraws
	s.drawCalls = 0
	rl.BeginTextureMode(card)
	rl.ClearBackground(rgb(0x12141a))
	rl.BeginMode3D(cam)
	r.lightScene(snap)
	r.drawDungeon(snap)
	r.drawEntities(snap)
	rl.EndMode3D()
	rl.EndTextureMode()
	color := bankTextureHash(t, card.Texture)
	rl.BeginTextureMode(depth)
	rl.ClearBackground(rl.Black)
	rl.DisableColorBlend()
	rl.BeginShaderMode(depthRead)
	rl.DrawTexture(s.shadowTarget.Depth, 0, 0, rl.White)
	rl.EndShaderMode()
	rl.EnableColorBlend()
	rl.EndTextureMode()
	return bankFrame{color: color, depth: bankTextureHash(t, depth.Texture), draw: s.drawCalls, shadow: shadows}
}
func TestBundledUndeadAnimationBank(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(448, 252, "Independent skeleton clip banks")
	defer rl.CloseWindow()
	original, actual := New(), New()
	var owned [][]rl.ModelAnimation
	defer func() {
		original.Close()
		actual.Close()
		for _, raw := range owned {
			rl.UnloadModelAnimations(raw)
		}
	}()
	a := actual.stylized
	if !a.shadowsEnabled || a.undeadBank == nil {
		t.Fatal("no shared bank or hardware shadow framebuffer")
	}
	ownerCount := 0
	for _, role := range bankRoles {
		if len(a.animationSets[role]) > 0 {
			ownerCount++
		}
	}
	if ownerCount != 1 {
		t.Fatal("expected exactly one native owner, got", ownerCount)
	}
	mats := map[*rl.Material]bool{}
	outputs := map[*rl.Transform]bool{}
	nframes := 0
	for _, role := range bankRoles {
		m := original.stylized.models[role]
		path := resourcePath(original.stylized.root, original.stylized.configuredModelPath(role))
		ref := rl.LoadModelAnimations(nativeAssetPath(path))
		owned = append(owned, ref)
		clips := make(map[string]rl.ModelAnimation, len(ref))
		for _, c := range ref {
			if rl.IsModelAnimationValid(m, c) {
				clips[strings.ToLower(c.GetName())] = c
			}
		}
		if !fitUndead(m, original.stylized.modelMeshes[role], clips) || len(clips) != 95 {
			t.Fatal("incomplete independent reference", role)
		}
		original.stylized.animations[role] = clips
		for k, c := range clips {
			other, ok := a.animations[role][k]
			if !ok || !sameClipPose(c, other) || other.FramePoses != a.undeadBank.clips[k].FramePoses {
				t.Fatal("clip mismatch or independent copy", role, k)
			}
			nframes += int(c.FrameCount)
		}
		model := a.models[role]
		mix := a.animationMixers[role]
		if mix == nil || mix.poses == nil || mats[model.Materials] || outputs[mix.poses] {
			t.Fatal("models share a mutable material or mixer", role)
		}
		mats[model.Materials] = true
		outputs[mix.poses] = true
	}
	checkIndependentBankFallback(t, a)
	if nframes != 3*7575 {
		t.Fatal(nframes)
	}
	for _, r := range []*Renderer{original, actual} {
		r.InstallMap(1, dungeon.Standard())
	}
	card := rl.LoadRenderTexture(448, 252)
	defer rl.UnloadRenderTexture(card)
	depth := rl.LoadRenderTexture(shadowMapSize, shadowMapSize)
	defer rl.UnloadRenderTexture(depth)
	shader := rl.LoadShaderFromMemory("", bankDepthCaptureFS)
	if !rl.IsShaderValid(shader) {
		t.Fatal("depth readback shader")
	}
	defer rl.UnloadShader(shader)
	colors, depths := map[[32]byte]bool{}, map[[32]byte]bool{}
	var actions [3]map[string]bool
	for i := range actions {
		actions[i] = map[string]bool{}
	}
	for frame := 0; frame < 12; frame++ {
		ref := bankSceneFrame(t, original, frame, card, depth, shader)
		got := bankSceneFrame(t, actual, frame, card, depth, shader)
		if ref != got || got.draw == 0 || got.shadow == 0 {
			t.Fatalf("different color, depth or draw count at %d: %v vs %v", frame, ref, got)
		}
		for i := range bankRoles {
			pose := a.actorPoses[p.EntityID(20+i)]
			if pose == nil || pose.clip == "" {
				t.Fatalf("missing actor animation: %d", i)
			}
			actions[i][pose.clip] = true
		}
		colors[got.color] = true
		depths[got.depth] = true
	}
	if len(colors) < 8 || len(depths) < 8 {
		t.Fatalf("not enough actual motion: %d color, %d shadow frames", len(colors), len(depths))
	}
	for i, role := range bankRoles {
		for _, key := range []string{"running_a", "death_a", []string{"1h_melee_attack_slice_diagonal", "2h_ranged_shoot", "spellcast_summon"}[i]} {
			if !actions[i][key] {
				t.Fatalf("did not play %s for %s: %v", key, role, actions[i])
			}
		}
		for k, c := range original.stylized.animations[role] {
			if !sameClipPose(c, a.animations[role][k]) {
				t.Fatalf("shared sample mutated during animation: %s %s", role, k)
			}
		}
	}
	t.Logf("%d independent clip frames identical; 12 moving/attack/death framebuffer and full-precision shadow-depth pairs identical", nframes)
}
