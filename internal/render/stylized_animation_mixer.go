package render

import (
	"math"
	"strings"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const animationFPS = float32(60)
const animationTransition = float32(.16)

type animationMixer struct {
	animation rl.ModelAnimation
	poses     *rl.Transform
}

type animationPoseRequest struct {
	clip            rl.ModelAnimation
	frame           float32
	loop            bool
	previous        *rl.ModelAnimation
	previousFrame   float32
	transition      float32
	locomotion      *rl.ModelAnimation
	locomotionFrame float32
}

var quaterniusSkeletonAnimationAliases = map[string]string{
	"Idle":                           "Skeleton_Idle",
	"Running_A":                      "Skeleton_Running",
	"Death_A":                        "Skeleton_Death",
	"1H_Melee_Attack_Slice_Diagonal": "Skeleton_Attack",
	"1H_Ranged_Shoot":                "Skeleton_Attack",
	"2H_Ranged_Shoot":                "Skeleton_Attack",
	"Spellcast_Shoot":                "Skeleton_Attack",
	"Spellcast_Summon":               "Skeleton_Attack",
	"Throw":                          "Skeleton_Attack",
	"Interact":                       "Skeleton_Attack",
}

var actorAnimationAliases = map[string]map[string]string{
	"skeleton_warrior": quaterniusSkeletonAnimationAliases,
	"skeleton_archer":  quaterniusSkeletonAnimationAliases,
	"skeleton_cleric":  quaterniusSkeletonAnimationAliases,
	"guardian": {
		"Idle":                           "Idle_Weapon",
		"Running_A":                      "Run_Weapon",
		"Death_A":                        "Death",
		"1H_Melee_Attack_Slice_Diagonal": "Sword_Attack",
	},
	"ranger": {
		"Idle":            "Idle_Weapon",
		"Running_A":       "Run_Holding",
		"Death_A":         "Death",
		"2H_Ranged_Shoot": "Bow_Shoot",
	},
	"cleric": {
		"Idle":            "Idle_Weapon",
		"Running_A":       "Run",
		"Death_A":         "Death",
		"Spellcast_Shoot": "Spell1",
	},
}

func actorAnimation(clips map[string]rl.ModelAnimation, modelName, requested string) (rl.ModelAnimation, bool) {
	name := requested
	if alias := actorAnimationAliases[modelName][requested]; alias != "" {
		name = alias
	}
	clip, ok := clips[strings.ToLower(name)]
	if !ok {
		clip, ok = clips["idle"]
	}
	return clip, ok
}

func attackPlaybackRate(modelName string, clip rl.ModelAnimation) float32 {
	targetDuration := float32(0)
	switch modelName + "/" + strings.ToLower(clip.GetName()) {
	case "guardian/sword_attack", "knight/1h_melee_attack_slice_diagonal", "skeleton_warrior/skeleton_attack":
		targetDuration = .6
	case "ranger/bow_shoot", "rogue/2h_ranged_shoot", "skeleton_archer/skeleton_attack":
		targetDuration = .5
	case "cleric/spell1", "mage/spellcast_shoot", "skeleton_cleric/spellcast_shoot", "skeleton_cleric/skeleton_attack":
		targetDuration = .65
	}
	if targetDuration == 0 || clip.FrameCount <= 1 {
		return 1
	}
	return float32(clip.FrameCount-1) / animationFPS / targetDuration
}

func animationFrame(clip rl.ModelAnimation, elapsed float32, loop bool) float32 {
	if clip.FrameCount <= 1 {
		return 0
	}
	frame := elapsed * animationFPS
	if loop {
		frame = float32(math.Mod(float64(frame), float64(clip.FrameCount)))
		if frame < 0 {
			frame += float32(clip.FrameCount)
		}
		return frame
	}
	return min(frame, float32(clip.FrameCount-1))
}

func blendTransform(a, b rl.Transform, amount float32) rl.Transform {
	amount = max(0, min(1, amount))
	return rl.Transform{
		Translation: rl.Vector3Lerp(a.Translation, b.Translation, amount),
		Rotation:    rl.QuaternionSlerp(a.Rotation, b.Rotation, amount),
		Scale:       rl.Vector3Lerp(a.Scale, b.Scale, amount),
	}
}

func sampleAnimationTransform(clip rl.ModelAnimation, frame float32, bone int, loop bool) rl.Transform {
	if clip.FrameCount <= 0 || bone < 0 || bone >= int(clip.BoneCount) {
		return rl.Transform{Scale: rl.Vector3{X: 1, Y: 1, Z: 1}, Rotation: rl.Quaternion{W: 1}}
	}
	first := int(frame)
	if first < 0 {
		first = 0
	}
	if first >= int(clip.FrameCount) {
		first = int(clip.FrameCount - 1)
	}
	second := first + 1
	if second >= int(clip.FrameCount) {
		if loop {
			second = 0
		} else {
			second = first
		}
	}
	amount := frame - float32(first)
	return blendTransform(clip.GetFramePose(first, bone), clip.GetFramePose(second, bone), amount)
}

func lowerBodyBone(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case "root", "hips", "upperleg.l", "lowerleg.l", "foot.l", "toes.l", "upperleg.r", "lowerleg.r", "foot.r", "toes.r":
		return true
	}
	return strings.HasPrefix(name, "poletarget.") || strings.HasPrefix(name, "kneeik.") || strings.HasPrefix(name, "ik-") || strings.HasPrefix(name, "heelik.") || strings.HasPrefix(name, "control-")
}

func newAnimationMixer(model rl.Model) *animationMixer {
	if model.BoneCount <= 0 {
		return nil
	}
	poses := (*rl.Transform)(rl.MemAlloc(uint32(model.BoneCount) * uint32(unsafe.Sizeof(rl.Transform{}))))
	framePoses := (**rl.Transform)(rl.MemAlloc(uint32(unsafe.Sizeof(uintptr(0)))))
	*framePoses = poses
	return &animationMixer{animation: rl.ModelAnimation{BoneCount: model.BoneCount, FrameCount: 1, Bones: model.Bones, FramePoses: framePoses}, poses: poses}
}

func (m *animationMixer) update(model rl.Model, request animationPoseRequest) {
	poses := unsafe.Slice(m.poses, m.animation.BoneCount)
	bones := model.GetBones()
	for index := range poses {
		current := sampleAnimationTransform(request.clip, request.frame, index, request.loop)
		if request.locomotion != nil && lowerBodyBone(boneInfoName(bones[index])) {
			current = sampleAnimationTransform(*request.locomotion, request.locomotionFrame, index, true)
		}
		if request.previous != nil && request.transition < 1 {
			previous := sampleAnimationTransform(*request.previous, request.previousFrame, index, false)
			amount := request.transition * request.transition * (3 - 2*request.transition)
			current = blendTransform(previous, current, amount)
		}
		poses[index] = current
	}
	rl.UpdateModelAnimation(model, m.animation, 0)
}

func (m *animationMixer) close() {
	if m == nil {
		return
	}
	rl.MemFree(unsafe.Pointer(m.animation.FramePoses))
	rl.MemFree(unsafe.Pointer(m.poses))
}
