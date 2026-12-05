package render

import (
	"math"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestAttachmentPoseKeepsGripAtCurrentJoint(t *testing.T) {
	bind := rl.Transform{
		Translation: rl.Vector3{X: .4, Y: 1.2, Z: -.3},
		Rotation:    rl.QuaternionFromAxisAngle(rl.Vector3{Y: 1}, .7),
		Scale:       rl.Vector3{X: 1, Y: 1, Z: 1},
	}
	matrix := attachmentPoseMatrix(bind, bind)
	got := rl.Vector3Transform(rl.Vector3{}, matrix)
	if rl.Vector3Distance(got, bind.Translation) > .0001 {
		t.Fatalf("bind pose moved grip to %+v, want %+v", got, bind.Translation)
	}
	current := bind
	current.Translation = rl.Vector3Add(current.Translation, rl.Vector3{X: .5, Y: -.2, Z: .8})
	current.Rotation = rl.QuaternionMultiply(rl.QuaternionFromAxisAngle(rl.Vector3{Z: 1}, .4), current.Rotation)
	got = rl.Vector3Transform(rl.Vector3{}, attachmentPoseMatrix(current, bind))
	if rl.Vector3Distance(got, current.Translation) > .0001 {
		t.Fatalf("animated pose moved grip to %+v, want %+v", got, current.Translation)
	}
}

func TestAttachmentPoseMatchesQuaternionRotation(t *testing.T) {
	bind := rl.Transform{Rotation: rl.Quaternion{W: 1}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1}}
	current := rl.Transform{
		Translation: rl.Vector3{X: .4, Y: 1.2, Z: -.3},
		Rotation:    rl.QuaternionFromAxisAngle(rl.Vector3{Z: 1}, math.Pi/2),
		Scale:       rl.Vector3{X: 1, Y: 1, Z: 1},
	}
	direction := rl.Vector3{X: 1}
	got := rl.Vector3Transform(direction, attachmentPoseMatrix(current, bind))
	want := rl.Vector3Add(current.Translation, rl.Vector3RotateByQuaternion(direction, current.Rotation))
	if rl.Vector3Distance(got, want) > .0001 {
		t.Fatalf("attachment rotated to %+v, want %+v", got, want)
	}
}

func TestAttachmentPoseTransfersEquipmentBetweenBindPoses(t *testing.T) {
	sourceBind := rl.Transform{
		Rotation: rl.QuaternionFromAxisAngle(rl.Vector3{Z: 1}, math.Pi/2),
		Scale:    rl.Vector3{X: 1, Y: 1, Z: 1},
	}
	targetCurrent := rl.Transform{
		Translation: rl.Vector3{X: .4, Y: 1.2, Z: -.3},
		Rotation:    rl.QuaternionFromAxisAngle(rl.Vector3{Y: 1}, math.Pi/2),
		Scale:       rl.Vector3{X: 1, Y: 1, Z: 1},
	}
	localDirection := rl.Vector3{X: 1}
	centeredSourceDirection := rl.Vector3RotateByQuaternion(localDirection, sourceBind.Rotation)
	got := rl.Vector3Transform(centeredSourceDirection, attachmentPoseMatrix(targetCurrent, sourceBind))
	want := rl.Vector3Add(targetCurrent.Translation, rl.Vector3RotateByQuaternion(localDirection, targetCurrent.Rotation))
	if rl.Vector3Distance(got, want) > .0001 {
		t.Fatalf("shared attachment rotated to %+v, want %+v", got, want)
	}
}

func TestAttachmentBonePoseUsesCurrentJointInModelSpace(t *testing.T) {
	bind := rl.Transform{Translation: rl.Vector3{X: .4, Y: 1.2, Z: -.3}, Rotation: rl.Quaternion{W: 1}, Scale: rl.Vector3{X: 1, Y: 1, Z: 1}}
	got := rl.Vector3Transform(rl.Vector3{}, attachmentBonePoseMatrix(rl.MatrixScale(1, 1, 1), bind))
	if rl.Vector3Distance(got, bind.Translation) > .0001 {
		t.Fatalf("bind pose moved grip to %+v, want %+v", got, bind.Translation)
	}
	got = rl.Vector3Transform(rl.Vector3{}, attachmentBonePoseMatrix(rl.MatrixTranslate(.5, -.2, .8), bind))
	want := rl.Vector3Add(bind.Translation, rl.Vector3{X: .5, Y: -.2, Z: .8})
	if rl.Vector3Distance(got, want) > .0001 {
		t.Fatalf("animated pose moved grip to %+v, want %+v", got, want)
	}
}

func TestAttachmentModelMatrixAppliesActorTransformAfterJointPose(t *testing.T) {
	attachment := rl.MatrixMultiply(
		rl.MatrixMultiply(rl.MatrixScale(1.1, .9, 1), rl.MatrixRotateZ(.4)),
		rl.MatrixTranslate(.4, 1.2, -.3),
	)
	model := rl.MatrixMultiply(
		rl.MatrixMultiply(rl.MatrixScale(1.5, .75, 1.25), rl.MatrixRotateY(.8)),
		rl.MatrixTranslate(3, .2, -2),
	)
	grip := rl.Vector3{X: .1, Y: .2, Z: .3}
	got := rl.Vector3Transform(grip, attachmentModelMatrix(model, attachment))
	want := rl.Vector3Transform(rl.Vector3Transform(grip, attachment), model)
	if rl.Vector3Distance(got, want) > .0001 {
		t.Fatalf("actor transform moved attachment to %+v, want %+v", got, want)
	}
}
