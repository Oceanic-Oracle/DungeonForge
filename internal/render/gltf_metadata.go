package render

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type meshMetadata struct {
	name     string
	boneName string
	bone     int
	skinned  bool
	bind     rl.Transform
	hasBind  bool
}

type gltfNode struct {
	Name     string `json:"name"`
	Mesh     *int   `json:"mesh"`
	Skin     *int   `json:"skin"`
	Children []int  `json:"children"`
}

type gltfPrimitive struct {
	Mode *int `json:"mode"`
}

type gltfMesh struct {
	Name       string          `json:"name"`
	Primitives []gltfPrimitive `json:"primitives"`
}

type gltfSkin struct {
	Joints []int `json:"joints"`
}

type gltfMetadata struct {
	Nodes  []gltfNode `json:"nodes"`
	Meshes []gltfMesh `json:"meshes"`
	Skins  []gltfSkin `json:"skins"`
}

func readModelMetadata(path string) ([]meshMetadata, error) {
	meta, _, err := readModelMetadataBank(path, "")
	return meta, err
}

// Fingerprint only the three specific bundled roles, using the same bytes
// already opened for metadata. No extra reads or cache for arbitrary assets.
func readModelMetadataBank(path, role string) ([]meshMetadata, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	meta, err := parseModelMetadata(path, data)
	if err != nil {
		return nil, false, err
	}
	return meta, recognizedSkeletonBank(role, data), nil
}
func parseModelMetadata(path string, data []byte) ([]meshMetadata, error) {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		if len(data) < 20 || string(data[:4]) != "glTF" || binary.LittleEndian.Uint32(data[4:8]) != 2 || uint64(binary.LittleEndian.Uint32(data[8:12])) != uint64(len(data)) {
			return nil, fmt.Errorf("invalid GLB header")
		}
		length := int(binary.LittleEndian.Uint32(data[12:16]))
		if length < 0 || len(data) < 20+length || binary.LittleEndian.Uint32(data[16:20]) != 0x4e4f534a {
			return nil, fmt.Errorf("invalid GLB JSON chunk")
		}
		data = data[20 : 20+length]
	}
	var document gltfMetadata
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	parents := make(map[int]int, len(document.Nodes))
	for index, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = index
		}
	}
	joints := make(map[int]string)
	if len(document.Skins) > 0 {
		for _, nodeIndex := range document.Skins[0].Joints {
			if nodeIndex >= 0 && nodeIndex < len(document.Nodes) {
				joints[nodeIndex] = document.Nodes[nodeIndex].Name
			}
		}
	}
	var result []meshMetadata
	for nodeIndex, node := range document.Nodes {
		if node.Mesh == nil || *node.Mesh < 0 || *node.Mesh >= len(document.Meshes) {
			continue
		}
		mesh := document.Meshes[*node.Mesh]
		for _, primitive := range mesh.Primitives {
			if primitive.Mode != nil && *primitive.Mode != 4 {
				continue
			}
			name := node.Name
			if name == "" {
				name = mesh.Name
			}
			boneName := ""
			for ancestor, ok := nodeIndex, true; ok; ancestor, ok = parents[ancestor] {
				if joints[ancestor] != "" {
					boneName = joints[ancestor]
					break
				}
			}
			result = append(result, meshMetadata{name: name, boneName: boneName, bone: -1, skinned: node.Skin != nil})
		}
	}
	return result, nil
}

func boneInfoName(bone rl.BoneInfo) string {
	name := make([]byte, 0, len(bone.Name))
	for _, value := range bone.Name {
		if value == 0 {
			break
		}
		name = append(name, byte(value))
	}
	return string(name)
}

func modelBoneIndex(model rl.Model, name string) int {
	for index, bone := range model.GetBones() {
		if boneInfoName(bone) == name {
			return index
		}
	}
	return -1
}

func resolveMeshBones(model rl.Model, metadata []meshMetadata) {
	bones := make(map[string]int, model.BoneCount)
	for index, bone := range model.GetBones() {
		bones[boneInfoName(bone)] = index
	}
	bindPose := model.GetBindPose()
	for index := range metadata {
		metadata[index].bone = -1
		metadata[index].hasBind = false
		if bone, ok := bones[metadata[index].boneName]; ok {
			metadata[index].bone = bone
			if bone >= 0 && bone < len(bindPose) {
				metadata[index].bind = bindPose[bone]
				metadata[index].hasBind = true
			}
		}
	}
}
