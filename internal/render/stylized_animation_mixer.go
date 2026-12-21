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
	guardian        *cryptRig
	swing           uint8
	progress        float32
	clericIdle      *cryptRig
	castingCleric   *cryptRig
	carryRig        *cryptRig
	carryScale      float32
	recoveryClip    *rl.ModelAnimation
	recoveryFrame   float32
	recoveryWeight  float32
	clip            rl.ModelAnimation
	frame           float32
	loop            bool
	previous        []rl.Transform
	transition      float32
	locomotion      *rl.ModelAnimation
	locomotionFrame float32
}

var actorAnimationAliases = map[string]map[string]string{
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
	if requested == "Idle" && (modelName == "guardian" || modelName == "ranger") {
		if ready, ok := clips["idle_attacking"]; ok {
			return ready, true
		}
	}
	name := requested
	if alias := actorAnimationAliases[modelName][requested]; alias != "" {
		name = alias
	}
	clip, ok := clips[strings.ToLower(name)]
	if !ok && name != requested {
		clip, ok = clips[strings.ToLower(requested)]
	}
	if !ok {
		clip, ok = clips["idle"]
	}
	return clip, ok
}

func attackPlaybackRate(modelName string, clip rl.ModelAnimation) float32 {
	targetDuration := float32(0)
	switch modelName + "/" + strings.ToLower(clip.GetName()) {
	case "guardian/sword_attack", "knight/1h_melee_attack_slice_diagonal":
		targetDuration = .6
	case "ranger/bow_shoot", "rogue/2h_ranged_shoot":
		targetDuration = .5
	case "cleric/spell1", "mage/spellcast_shoot", "skeleton_cleric/spellcast_shoot":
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

func (m *animationMixer) update(model rl.Model, request animationPoseRequest, skin bool) {
	poses := unsafe.Slice(m.poses, m.animation.BoneCount)
	bones := model.GetBones()
	// Both rigs store absolute joint positions. Anchor the whole upper body
	// (including hand sockets) to the running hips before blending.
	var offset rl.Vector3
	if request.locomotion != nil {
		for i, b := range bones {
			if strings.EqualFold(boneInfoName(b), "hips") {
				run := sampleAnimationTransform(*request.locomotion, request.locomotionFrame, i, true)
				action := sampleAnimationTransform(request.clip, request.frame, i, request.loop)
				offset = rl.Vector3Subtract(run.Translation, action.Translation)
				break
			}
		}
	}
	// Run swings the wrist behind the hip. Pose the weapon arm relative
	// to the running shoulder before mixing in attacks and transitions.
	var shoulder point3
	if rig := request.carryRig; rig != nil {
		clip, frame := request.clip, request.frame
		if request.recoveryClip != nil {
			clip, frame = *request.recoveryClip, request.recoveryFrame
		}
		shoulder = sampleAnimationTransform(clip, frame, rig.arms[1][0], true).Translation
	}
	// Transfer the casting arms to the shoulders of the standing or
	// running pose. Spell1 also bows the torso and head.
	var armShift [2]point3
	if rig := request.castingCleric; rig != nil && request.recoveryClip != nil {
		for side, arm := range rig.arms {
			anchor := sampleAnimationTransform(*request.recoveryClip, request.recoveryFrame, arm[0], true).Translation
			if request.clericIdle != nil {
				anchor = rig.clericStance(arm[0], anchor)
			}
			cast := sampleAnimationTransform(request.clip, request.frame, arm[0], request.loop).Translation
			armShift[side] = rl.Vector3Subtract(anchor, rl.Vector3Add(cast, offset))
		}
	}
	for index := range poses {
		current := sampleAnimationTransform(request.clip, request.frame, index, request.loop)
		if rig := request.carryRig; rig != nil && request.recoveryClip == nil {
			current.Translation = rig.runningArm(index, current.Translation, shoulder, request.carryScale)
		}
		if rig := request.clericIdle; rig != nil && request.recoveryClip == nil {
			current.Translation = rig.clericStance(index, current.Translation)
		}
		if request.locomotion != nil && lowerBodyBone(boneInfoName(bones[index])) {
			current = sampleAnimationTransform(*request.locomotion, request.locomotionFrame, index, true)
		} else {
			current.Translation = rl.Vector3Add(current.Translation, offset)
		}
		if clip := request.recoveryClip; clip != nil {
			ready := sampleAnimationTransform(*clip, request.recoveryFrame, index, true)
			if rig := request.carryRig; rig != nil {
				ready.Translation = rig.runningArm(index, ready.Translation, shoulder, request.carryScale)
			}
			if rig := request.clericIdle; rig != nil {
				ready.Translation = rig.clericStance(index, ready.Translation)
			}
			if rig := request.castingCleric; rig != nil {
				switch index {
				case rig.arms[0][1], rig.arms[0][2]:
					current.Translation = rl.Vector3Add(current.Translation, armShift[0])
				case rig.arms[1][1], rig.arms[1][2], rig.grip:
					current.Translation = rl.Vector3Add(current.Translation, armShift[1])
				default:
					poses[index] = ready
					continue
				}
			}
			current = blendTransform(current, ready, request.recoveryWeight)
		}
		poses[index] = current
	}
	if request.castingCleric != nil {
		request.castingCleric.castPose(poses, request.progress, request.locomotion != nil)
	}
	if request.guardian != nil {
		request.guardian.swingPose(poses, request.swing, request.progress, request.locomotion != nil)
	}
	if len(request.previous) == len(poses) && request.transition < 1 {
		amount := request.transition * request.transition * (3 - 2*request.transition)
		for i := range poses {
			poses[i] = blendTransform(request.previous[i], poses[i], amount)
		}
	}
	if skin {
		rl.UpdateModelAnimation(model, m.animation, 0)
	}
}

func (m *animationMixer) close() {
	if m == nil {
		return
	}
	rl.MemFree(unsafe.Pointer(m.animation.FramePoses))
	rl.MemFree(unsafe.Pointer(m.poses))
}
