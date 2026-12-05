package render

import (
	"path/filepath"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestQuaterniusSkinBindPoseUsesInverseBindMatrices(t *testing.T) {
	for _, name := range []string{"warrior_quaternius", "ranger_quaternius", "cleric_quaternius"} {
		path := filepath.Join("..", "..", "assets", "stylized", "models", name+".glb")
		pose, err := readSkinBindPose(path)
		if err != nil {
			t.Fatalf("read %s bind pose: %v", name, err)
		}
		if len(pose) != 32 {
			t.Fatalf("%s bind pose has %d bones, want 32", name, len(pose))
		}
		for index, transform := range pose {
			if length := rl.QuaternionLength(transform.Rotation); length < .9999 || length > 1.0001 {
				t.Fatalf("%s bone %d rotation length = %f", name, index, length)
			}
		}
		weapon := pose[22]
		if weapon.Translation.X > -1.2 || weapon.Translation.Y < 1.8 {
			t.Fatalf("%s weapon bind position %+v is not in the body T-pose", name, weapon.Translation)
		}
	}
}

func setTestBoneName(bone *rl.BoneInfo, name string) {
	for index := range name {
		bone.Name[index] = int8(name[index])
	}
}

func TestApplySkinBindPosePreservesLegRig(t *testing.T) {
	bones := make([]rl.BoneInfo, 32)
	setTestBoneName(&bones[22], "Weapon.R")
	setTestBoneName(&bones[25], "UpperLeg.L")
	defaults := make([]rl.Transform, 32)
	for index := range defaults {
		defaults[index] = rl.Transform{
			Translation: rl.Vector3{Y: float32(index + 10)},
			Rotation:    rl.Quaternion{W: 1},
			Scale:       rl.Vector3{X: 1, Y: 1, Z: 1},
		}
	}
	model := rl.Model{BoneCount: 32, Bones: &bones[0], BindPose: &defaults[0]}
	path := filepath.Join("..", "..", "assets", "stylized", "models", "warrior_quaternius.glb")
	if err := applySkinBindPose(model, path); err != nil {
		t.Fatalf("apply bind pose: %v", err)
	}
	if got := model.GetBindPose()[25]; got.Translation.Y != 35 {
		t.Fatalf("leg bind position changed to %+v", got)
	}
	if got := model.GetBindPose()[22]; got.Translation.X > -1.2 || got.Translation.Y < 1.8 {
		t.Fatalf("weapon bind position was not corrected: %+v", got)
	}
}
