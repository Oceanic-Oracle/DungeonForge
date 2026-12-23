package render

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"time"
)

var voxelDark = color.RGBA{R: 24, G: 27, B: 32, A: 255}

func modelPoint(base rl.Vector3, yaw, side, up, forward float32) rl.Vector3 {
	offset := view.OrbitOffset(yaw, side, forward)
	return rl.Vector3Add(base, rl.Vector3{X: offset.X, Y: up, Z: offset.Y})
}
func (r *Renderer) modelCube(base rl.Vector3, yaw, side, up, forward, width, height, depth float32, tint color.RGBA) {
	r.geometry.Draw(ShapeCube, modelPoint(base, yaw, side, up, forward), rl.Vector3{X: width, Y: height, Z: depth}, yaw, r.modelTint(tint))
}
func modelBob(velocity protocol.Vec2, id protocol.EntityID) float32 {
	if velocity.Length() < .1 {
		return 0
	}
	phase := motionPhase(velocity, id)
	return float32(1+math.Cos(float64(phase*2))) * .02
}
func (r *Renderer) drawHumanHead(base rl.Vector3, yaw float32, skin color.RGBA) {
	r.modelCube(base, yaw, 0, 1.58, 0, .46, .46, .42, skin)
	for _, side := range []float32{-.105, .105} {
		r.modelCube(base, yaw, side, 1.63, .222, .075, .075, .035, voxelDark)
	}
	r.modelCube(base, yaw, 0, 1.48, .225, .09, .07, .04, color.RGBA{R: 170, G: 115, B: 85, A: 255})
}
func (r *Renderer) drawQuiver(base rl.Vector3, yaw float32, tint color.RGBA) {
	r.modelCube(base, yaw, -.22, 1.03, -.3, .24, .65, .24, tint)
	for index := -1; index <= 1; index++ {
		position := modelPoint(base, yaw, -.22+float32(index)*.065, 1.55, -.3)
		rl.DrawCylinderEx(position, rl.Vector3Add(position, rl.Vector3{Y: .38}), .025, .025, 5, r.modelTint(color.RGBA{R: 210, G: 180, B: 105, A: 255}))
	}
}
func motionPhase(velocity protocol.Vec2, id protocol.EntityID) float32 {
	speed := velocity.Length()
	if speed < .1 {
		return 0
	}
	seconds := float64(time.Now().UnixNano()) / float64(time.Second)
	return view.MotionPhase(seconds, speed, uint64(id))
}
func (r *Renderer) drawVoxelLeg(base rl.Vector3, yaw, side, width float32, tint color.RGBA, pose view.StepPose) {
	tint = r.modelTint(tint)
	const hipY = float32(.7)
	footY := float32(.08) + pose.Lift*.22
	footForward := pose.Stride * .32
	kneeY := (hipY+footY)*.52 + pose.Knee*.06
	kneeForward := footForward*.35 + pose.Knee*.12
	hip := modelPoint(base, yaw, side, hipY, 0)
	knee := modelPoint(base, yaw, side, kneeY, kneeForward)
	foot := modelPoint(base, yaw, side, footY, footForward)
	rl.DrawCylinderEx(hip, knee, width, width, 4, tint)
	rl.DrawCylinderEx(knee, foot, width*.85, width*.85, 4, tint)
	r.modelCube(base, yaw, side, kneeY, kneeForward, width*2.2, width*2.2, width*2.2, tint)
	r.modelCube(base, yaw, side, footY, footForward+.06, width*2.4, width*1.4, width*4, tint)
}
func (r *Renderer) drawModelLegs(base rl.Vector3, yaw float32, velocity protocol.Vec2, id protocol.EntityID, tint color.RGBA, width float32) {
	left, right := view.StepPose{}, view.StepPose{}
	if velocity.Length() >= .1 {
		left, right = view.GaitPose(motionPhase(velocity, id))
	}
	r.drawVoxelLeg(base, yaw, -.16, width, tint, left)
	r.drawVoxelLeg(base, yaw, .16, width, tint, right)
}
func (r *Renderer) drawSkeletonArms(base rl.Vector3, yaw float32, velocity protocol.Vec2, id protocol.EntityID, reaction bodyReaction) {
	left, right := view.GaitOffsets(motionPhase(velocity, id))
	const width = .055
	shoulders := rl.Vector3Add(base, reaction.shoulders)
	hands := rl.Vector3Add(base, reaction.weapon)
	elbows := rl.Vector3Lerp(shoulders, hands, .5)
	for i, phase := range []float32{right, left} {
		side := float32(2*i-1) * .37
		shoulder := modelPoint(shoulders, yaw, side, 1.28, 0)
		elbow := modelPoint(elbows, yaw, side, (1.28+.76)*.52, phase*.12)
		hand := modelPoint(hands, yaw, side, .76, phase*.28)
		rl.DrawCylinderEx(shoulder, elbow, width, width, 4, boneColor)
		rl.DrawCylinderEx(elbow, hand, width*.85, width*.85, 4, boneColor)
		r.modelCube(elbows, yaw, side, (1.28+.76)*.52, phase*.12, width*2.2, width*2.2, width*2.2, boneColor)
	}
}
