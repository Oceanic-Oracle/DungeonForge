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
