package render

import (
	"strings"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Retarget the bundled KayKit skeletons once at load time. Frame poses in
// raylib are model-space, so changes to a parent do not propagate by default.
type undeadRig struct {
	head, chest int
	arms        [2][5]int
	legs        [2][4]int
}

func fitUndead(model rl.Model, metadata []meshMetadata, clips map[string]rl.ModelAnimation) bool {
	if len(metadata) != int(model.MeshCount) || len(clips) == 0 {
		return false
	}
	known := false
	for _, info := range metadata {
		if strings.HasPrefix(info.name, "Skeleton_") && strings.HasSuffix(info.name, "_Body") {
			known = true
		}
	}
	if !known {
		return false
	}
	joint := func(name string) int { return modelBoneIndex(model, name) }
	r := undeadRig{head: joint("head")}
	r.chest = joint("chest")
	if r.chest < 0 || r.head < 0 {
		return false
	}
	for i, side := range []string{".l", ".r"} {
		for j, part := range []string{"upperarm", "lowerarm", "wrist", "hand", "handslot"} {
			k := joint(part + side)
			if k < 0 {
				return false
			}
			r.arms[i][j] = k
		}
		for j, part := range []string{"upperleg", "lowerleg", "foot", "toes"} {
			k := joint(part + side)
			if k < 0 {
				return false
			}
			r.legs[i][j] = k
		}
	}
	for key, clip := range clips {
		for i, frame := range unsafe.Slice(clip.FramePoses, clip.FrameCount) {
			lift := float32(1)
			if strings.HasPrefix(key, "death") {
				lift = max(0, 1-float32(i)*1.8/float32(clip.FrameCount))
			}
			pose := unsafe.Slice(frame, clip.BoneCount)
			r.narrow(pose)
			r.stretch(pose, lift)
			pose[r.head].Translation = rl.Vector3Add(pose[r.head].Translation, rl.Vector3Scale(rl.Vector3Subtract(pose[r.head].Translation, pose[r.chest].Translation), .38))
		}
	}
	return true
}

const legStretch = 1.42
const torsoWidth = .70
const stanceWidth = .82

// Use the animated shoulder and hip axes so the offsets rotate with the
// skeleton. Translate each entire chain, including the equipment sockets.
func (r undeadRig) narrow(p []rl.Transform) {
	move := func(left, right []int, width float32) {
		span := rl.Vector3Subtract(p[right[0]].Translation, p[left[0]].Translation)
		delta := rl.Vector3Scale(span, (1-width)*.5)
		for i, l := range left {
			p[l].Translation = rl.Vector3Add(p[l].Translation, delta)
			p[right[i]].Translation = rl.Vector3Subtract(p[right[i]].Translation, delta)
		}
	}
	move(r.arms[0][:], r.arms[1][:], torsoWidth)
	move(r.legs[0][:], r.legs[1][:], stanceWidth)
}

func (r undeadRig) stretch(p []rl.Transform, lift float32) {
	var offsets [2][2]rl.Vector3
	var height float32
	for i, l := range r.legs {
		for j := 0; j < 2; j++ {
			offsets[i][j] = rl.Vector3Scale(rl.Vector3Subtract(p[l[j+1]].Translation, p[l[j]].Translation), legStretch)
		}
		height = max(height, -offsets[i][0].Y-offsets[i][1].Y)
	}
	for i := range p {
		p[i].Translation.Y += height * lift
	}
	for i, l := range r.legs {
		delta := offsets[i][0]
		for j := 1; j < 4; j++ {
			if j == 2 {
				delta = rl.Vector3Add(delta, offsets[i][1])
			}
			p[l[j]].Translation = rl.Vector3Add(p[l[j]].Translation, delta)
		}
	}
}
