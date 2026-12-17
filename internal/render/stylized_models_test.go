package render

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readFixtureMetadata(t *testing.T, name string) []meshMetadata {
	t.Helper()
	metadata, err := readModelMetadata(filepath.Join("..", "..", "assets", "stylized", "models", name+".glb"))
	if err != nil {
		t.Fatalf("read %s metadata: %v", name, err)
	}
	return metadata
}

func readFixtureJoints(t *testing.T, name string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "assets", "stylized", "models", name+".glb"))
	if err != nil {
		t.Fatalf("read %s rig: %v", name, err)
	}
	if len(data) < 20 {
		t.Fatalf("%s has no GLB JSON chunk", name)
	}
	length := int(binary.LittleEndian.Uint32(data[12:16]))
	var document gltfMetadata
	if err := json.Unmarshal(data[20:20+length], &document); err != nil {
		t.Fatalf("decode %s rig: %v", name, err)
	}
	joints := make(map[string]bool)
	for _, skin := range document.Skins {
		for _, index := range skin.Joints {
			joints[document.Nodes[index].Name] = true
		}
	}
	return joints
}

func metadataByName(t *testing.T, metadata []meshMetadata, name string) meshMetadata {
	t.Helper()
	for _, info := range metadata {
		if info.name == name {
			return info
		}
	}
	t.Fatalf("mesh %q not found", name)
	return meshMetadata{}
}

func TestKayKitAttachmentsFollowNamedBones(t *testing.T) {
	tests := []struct {
		model, mesh, bone string
	}{
		{"knight", "1H_Sword", "handslot.r"},
		{"knight", "Round_Shield", "handslot.l"},
		{"knight", "Knight_Helmet", "head"},
		{"rogue", "2H_Crossbow", "handslot.r"},
		{"mage", "2H_Staff", "handslot.r"},
		{"mage", "Spellbook", "handslot.l"},
	}
	for _, test := range tests {
		info := metadataByName(t, readFixtureMetadata(t, test.model), test.mesh)
		if info.boneName != test.bone || info.skinned {
			t.Fatalf("%s/%s has bone %q, skinned=%v; want %q, false", test.model, test.mesh, info.boneName, info.skinned, test.bone)
		}
	}
	body := metadataByName(t, readFixtureMetadata(t, "knight"), "Knight_Body")
	if !body.skinned {
		t.Fatal("skinned body was mistaken for a static attachment")
	}
}

func TestQuaterniusPartyHasRiggedBodiesAndAttachedEquipment(t *testing.T) {
	for _, model := range []string{"warrior_quaternius", "ranger_quaternius", "cleric_quaternius"} {
		metadata := readFixtureMetadata(t, model)
		body := map[string]string{"warrior_quaternius": "Warrior_Body", "ranger_quaternius": "Ranger", "cleric_quaternius": "Cleric"}[model]
		weapon := map[string]string{"warrior_quaternius": "Warrior_Sword", "ranger_quaternius": "Ranger_Bow", "cleric_quaternius": "Cleric_Staff"}[model]
		if !metadataByName(t, metadata, body).skinned {
			t.Fatalf("%s body is not skinned", model)
		}
		info := metadataByName(t, metadata, weapon)
		if info.skinned || info.boneName != "Weapon.R" {
			t.Fatalf("%s weapon has bone %q, skinned=%v", model, info.boneName, info.skinned)
		}
	}
}

func TestSharedSkeletonWeaponsExist(t *testing.T) {
	for target, attachments := range sharedActorAttachments {
		joints := readFixtureJoints(t, target)
		for _, attachment := range attachments {
			metadata := readFixtureMetadata(t, attachment.source)
			info := metadataByName(t, metadata, attachment.mesh)
			if info.boneName == "" {
				t.Fatalf("%s attachment %s/%s has no source bone", target, attachment.source, attachment.mesh)
			}
			if !joints[attachment.targetBone] {
				t.Errorf("%s attachment %s/%s targets missing bone %q", target, attachment.source, attachment.mesh, attachment.targetBone)
			}
		}
	}
}

func TestDoorLeafIsSeparateFromArch(t *testing.T) {
	metadata := readFixtureMetadata(t, "doorway")
	metadataByName(t, metadata, "wall_doorway")
	metadataByName(t, metadata, "wall_doorway_door")
}

func TestActorMeshVisibilityUsesNamedVariants(t *testing.T) {
	tests := []struct {
		model, mesh string
		visible     bool
	}{
		{"guardian", "Warrior_Body", true},
		{"guardian", "Warrior_Sword", true},
		{"guardian", "Knight_Body", false},
		{"ranger", "Ranger", true},
		{"ranger", "Ranger_Bow", true},
		{"ranger", "Rogue_Body", false},
		{"cleric", "Cleric", true},
		{"cleric", "Cleric_Staff", true},
		{"cleric", "ShoulderPads", true},
		{"cleric", "Mage_Hat", false},
		{"knight", "Knight_ArmLeft", true},
		{"knight", "1H_Sword", true},
		{"knight", "2H_Sword", false},
		{"rogue", "2H_Crossbow", true},
		{"rogue", "1H_Crossbow", false},
		{"mage", "Mage_Hat", true},
		{"mage", "2H_Staff", true},
		{"skeleton_warrior", "Skeleton", true},
		{"skeleton_warrior", "Weapon_Dagger", false},
	}
	for _, test := range tests {
		if got := actorMeshVisible(test.model, meshMetadata{name: test.mesh}); got != test.visible {
			t.Errorf("%s/%s visible=%v, want %v", test.model, test.mesh, got, test.visible)
		}
	}
}

func TestEnemyRigResources(t *testing.T) {
	root := filepath.Join("..", "..", "assets", "stylized")
	for _, paths := range []ResourcePaths{defaultResourcePaths(), loadResourcePaths(root)} {
		for _, path := range []string{paths.SkeletonWarrior, paths.SkeletonArcher, paths.SkeletonCleric} {
			name := filepath.Base(path)
			joints := readFixtureJoints(t, name[:len(name)-len(filepath.Ext(name))])
			for _, bone := range []string{"head", "hips", "chest", "upperarm.l", "upperarm.r", "lowerarm.l", "lowerarm.r", "hand.l", "hand.r", "handslot.l", "handslot.r", "upperleg.l", "upperleg.r", "lowerleg.l", "lowerleg.r", "foot.l", "foot.r"} {
				if !joints[bone] {
					t.Errorf("%s lacks %s required by makeCryptRig", path, bone)
				}
			}
		}
	}
}
