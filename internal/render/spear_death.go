package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"strings"
)

// Death is timed from the authoritative kill, never from first visibility.
// The two render passes must see the same last living pose and clip frame.
func (g *PrimitiveGeometry) spearDeath(s *StylizedScene, e p.EnemyState, tick float64) (spearPose, float32) {
	elapsed := max(0, float32(tick-float64(e.PhaseTick))/p.TickRate)
	pose, progress := spearFallPose(s, e, elapsed)
	floor := animStep((progress - .25) / .43)
	for i, k := range []float32{-1, 1} {
		// The longer greaves would sink into the floor with the original
		// ankle track. Plant the heel and let the knee unfold as the hips drop.
		foot := pose.feet[i]
		foot.Y = max(.122, foot.Y)
		foot = rl.Vector3Lerp(foot, v3(k*.24, .122, .533+.025*k), floor)
		pose.knees[i], pose.feet[i] = spearBend(pose.thighs[i], foot, v3(.23*k, 1, 1), .447)
		pose.hands[i].Y += (.098 - pose.hands[i].Y) * floor
	}
	// Let the buckler roll face up and the shaft settle beside the right arm.
	pose.shield = jointAt(pose.hands[1], .21+.53*floor, -.16-1.41*floor)
	pose.tip = rl.Vector3Add(pose.hands[0], v3(.13-.26*floor, .18*(1-floor), 1.37))
	if elapsed >= animationTransition {
		delete(g.spearStances, e.ID)
		return pose, floor
	}
	before, ok := g.spearStances[e.ID]
	if !ok {
		before = poseSpear(e, spearAction{}, float64(e.PhaseTick), rigReaction{})
	}
	t := animStep(elapsed / animationTransition)
	if t == 0 {
		return before, 0
	}
	mix := func(a, b point3) point3 { return rl.Vector3Lerp(a, b, t) }
	rotate := func(a, b rl.Matrix) rl.Matrix {
		q := rl.QuaternionSlerp(rl.QuaternionFromMatrix(a), rl.QuaternionFromMatrix(b), t)
		m := rl.MatrixTranspose(rl.QuaternionToMatrix(q))
		pos := mix(jointPoint(a, 0, 0, 0), jointPoint(b, 0, 0, 0))
		m.M12, m.M13, m.M14 = pos.X, pos.Y, pos.Z
		return m
	}
	pose.hip = rotate(before.hip, pose.hip)
	pose.chest = rotate(before.chest, pose.chest)
	pose.head = rotate(before.head, pose.head)
	pose.shield = rotate(before.shield, pose.shield)
	for i := range pose.hands {
		pose.shoulders[i] = mix(before.shoulders[i], pose.shoulders[i])
		pose.elbows[i] = mix(before.elbows[i], pose.elbows[i])
		pose.hands[i] = mix(before.hands[i], pose.hands[i])
		pose.thighs[i] = mix(before.thighs[i], pose.thighs[i])
		pose.knees[i] = mix(before.knees[i], pose.knees[i])
		pose.feet[i] = mix(before.feet[i], pose.feet[i])
	}
	pose.tip = mix(before.tip, pose.tip)
	return pose, floor
}

func spearFallPose(s *StylizedScene, e p.EnemyState, elapsed float32) (spearPose, float32) {
	const name = "skeleton_warrior"
	if s == nil || s.cryptActors[name] == nil {
		return voxelSpearFall(elapsed)
	}
	clipName, _ := enemyAnimation(e)
	clip, ok := s.animations[name][strings.ToLower(clipName)]
	if !ok || clip.FrameCount < 2 {
		return voxelSpearFall(elapsed)
	}
	frame := animationFrame(clip, elapsed, false)
	u := frame / float32(clip.FrameCount-1)
	rig := s.cryptActors[name]
	scale := s.placements[name].scale.Y
	bind := s.models[name].GetBindPose()
	sample := func(id int) rl.Transform { return sampleAnimationTransform(clip, frame, id, false) }
	point := func(id int) point3 { return rl.Vector3Scale(sample(id).Translation, scale) }
	fixed := func(id int, position point3) rl.Matrix {
		joint := sample(id)
		joint.Translation = position
		return attachmentPoseMatrix(joint, bind[id])
	}
	var pose spearPose
	center := rl.Vector3Lerp(point(rig.arms[0][0]), point(rig.arms[1][0]), .5)
	pelvis := rl.Vector3Lerp(point(rig.legs[0][0]), point(rig.legs[1][0]), .5)
	pose.chest = fixed(rig.chest, center)
	pose.hip = fixed(rig.hip, pelvis)
	pose.head = rl.MatrixMultiply(rl.MatrixTranslate(0, .122, .025), fixed(rig.head, point(rig.head)))
	for i, j := range []int{1, 0} {
		arm, leg := rig.arms[j], rig.legs[j]
		pose.shoulders[i] = rl.Vector3Lerp(center, point(arm[0]), 1.85)
		pose.elbows[i] = point(arm[1])
		pose.thighs[i], pose.feet[i] = point(leg[0]), point(leg[2])
	}
	pose.hands = [2]point3{point(rig.grip), point(rig.shield)}
	return pose, u
}

// Voxel mode and custom asset packs without Death_A have no animation rig.
func voxelSpearFall(elapsed float32) (spearPose, float32) {
	u := min(1, elapsed*animationFPS/47)
	t := animStep(u / .69)
	var pose spearPose
	hip := v3(0, .84-.687*t, -.28*t)
	pose.hip = jointAt(hip, 0, -1.43*t)
	center := jointPoint(pose.hip, 0, .52, 0)
	pose.chest = jointAt(center, 0, -1.48*t)
	pose.head = jointAt(jointPoint(pose.chest, 0, .25, .082), -.18*t, -1.39*t)
	for i, k := range []float32{-1, 1} {
		pose.shoulders[i] = jointPoint(pose.chest, .228*k, 0, 0)
		pose.thighs[i] = jointPoint(pose.hip, .124*k, 0, 0)
		pose.feet[i] = v3(k*(.18+.06*t), .122, .13+.38*t)
		pose.hands[i] = v3(k*(.33+.414*animStep(u/.9)), .897-.737*t, .14-.99*t)
		pose.elbows[i] = rl.Vector3Lerp(pose.shoulders[i], pose.hands[i], .53)
		pose.elbows[i].Z -= .17 * (1 - t)
	}
	return pose, u
}
