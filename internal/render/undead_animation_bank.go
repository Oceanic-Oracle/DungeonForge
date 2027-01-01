package render

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Every bone, name, hierarchy and transform in all 95 finished clips of these
// three EXACT shipped files was verified equal. A different file, even one
// with the same name or skeleton, must use its *own* animations. Replace an
// identity only after running the independent per-role/pixel regression.
var undeadFileID = map[string]string{
	"skeleton_warrior": "178b6fda810b814c250d8a2010c24dfd9b458b9006dd323353e620b7ff118bbe",
	"skeleton_archer":  "4003f2b77891bb56f7e0de7d555abcb497aebbcaee35b614211f16275f9ccae3",
	"skeleton_cleric":  "e05b0f5cfa395271c9f75fd07c0a0613c56f401ece4ab644e080001a79971075",
}

func recognizedSkeletonBank(role string, b []byte) bool {
	want, ok := undeadFileID[role]
	if !ok {
		return false
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]) == want
}

// The C frame buffers remain owned by animationSets. This scene-local index
// references only *post*-fitUndead poses; nobody mutates them after publishing.
type undeadAnimationBank struct {
	bones []rl.BoneInfo
	clips map[string]rl.ModelAnimation
}

func completeUndeadBank(model rl.Model, clips map[string]rl.ModelAnimation) *undeadAnimationBank {
	if model.Bones == nil || model.BoneCount != 41 || len(clips) != 95 {
		return nil
	}
	bones := model.GetBones()
	frames := 0
	for _, c := range clips {
		if c.Bones == nil || c.FramePoses == nil || c.BoneCount != model.BoneCount || c.FrameCount <= 0 || !slices.Equal(c.GetBones(), bones) {
			return nil
		}
		frames += int(c.FrameCount)
	}
	if frames != 7575 {
		return nil
	}
	return &undeadAnimationBank{bones: slices.Clone(bones), clips: maps.Clone(clips)}
}
func (b *undeadAnimationBank) supports(model rl.Model) bool {
	return b != nil && model.Bones != nil && int(model.BoneCount) == len(b.bones) && slices.Equal(model.GetBones(), b.bones)
}
func (s *StylizedScene) loadActorAnimationBank(name, path string, model rl.Model, meta []meshMetadata, trusted bool) {
	eligible := trusted && s.cryptActors[name] != nil
	if eligible && s.undeadBank.supports(model) {
		// Each actor keeps separate mesh/material, lookup map, mixer and output
		// transforms. Only read-only clip samples borrow the original allocation.
		s.animations[name] = maps.Clone(s.undeadBank.clips)
		s.animationMixers[name] = newAnimationMixer(model)
		return
	}
	s.loadAnimations(name, path, model)
	if s.cryptActors[name] != nil && strings.HasPrefix(name, "skeleton_") {
		fitted := fitUndead(model, meta, s.animations[name])
		if fitted && eligible && s.undeadBank == nil {
			s.undeadBank = completeUndeadBank(model, s.animations[name])
		}
	}
}
