package render

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type gltfBindDocument struct {
	Accessors   []gltfBindAccessor   `json:"accessors"`
	BufferViews []gltfBindBufferView `json:"bufferViews"`
	Skins       []gltfBindSkin       `json:"skins"`
}

type gltfBindAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type gltfBindBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteStride int `json:"byteStride"`
}

type gltfBindSkin struct {
	Joints              []int `json:"joints"`
	InverseBindMatrices *int  `json:"inverseBindMatrices"`
}

func readSkinBindPose(path string) ([]rl.Transform, error) {
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 28 || string(data[:4]) != "glTF" {
		return nil, fmt.Errorf("invalid GLB header")
	}
	jsonLength := int(binary.LittleEndian.Uint32(data[12:16]))
	jsonEnd := 20 + jsonLength
	if jsonLength < 0 || jsonEnd < 20 || jsonEnd+8 > len(data) || binary.LittleEndian.Uint32(data[16:20]) != 0x4e4f534a {
		return nil, fmt.Errorf("invalid GLB JSON chunk")
	}
	binLength := int(binary.LittleEndian.Uint32(data[jsonEnd : jsonEnd+4]))
	binStart := jsonEnd + 8
	if binLength < 0 || binStart < 0 || binStart+binLength > len(data) || binary.LittleEndian.Uint32(data[jsonEnd+4:jsonEnd+8]) != 0x004e4942 {
		return nil, fmt.Errorf("invalid GLB binary chunk")
	}
	var document gltfBindDocument
	if err := json.Unmarshal(data[20:jsonEnd], &document); err != nil {
		return nil, err
	}
	if len(document.Skins) == 0 || document.Skins[0].InverseBindMatrices == nil {
		return nil, nil
	}
	skin := document.Skins[0]
	accessorIndex := *skin.InverseBindMatrices
	if accessorIndex < 0 || accessorIndex >= len(document.Accessors) {
		return nil, fmt.Errorf("invalid inverse bind matrix accessor")
	}
	accessor := document.Accessors[accessorIndex]
	if accessor.BufferView == nil || *accessor.BufferView < 0 || *accessor.BufferView >= len(document.BufferViews) {
		return nil, fmt.Errorf("invalid inverse bind matrix buffer view")
	}
	if accessor.ComponentType != 5126 || accessor.Type != "MAT4" || accessor.Count < len(skin.Joints) {
		return nil, fmt.Errorf("unsupported inverse bind matrix accessor")
	}
	view := document.BufferViews[*accessor.BufferView]
	if view.Buffer != 0 {
		return nil, fmt.Errorf("unsupported inverse bind matrix buffer")
	}
	stride := view.ByteStride
	if stride == 0 {
		stride = 64
	}
	if stride < 64 {
		return nil, fmt.Errorf("invalid inverse bind matrix stride")
	}
	pose := make([]rl.Transform, len(skin.Joints))
	for index := range pose {
		offset := binStart + view.ByteOffset + accessor.ByteOffset + index*stride
		if offset < binStart || offset+64 > binStart+binLength {
			return nil, fmt.Errorf("inverse bind matrix outside binary chunk")
		}
		var values [16]float32
		for component := range values {
			bits := binary.LittleEndian.Uint32(data[offset+component*4 : offset+component*4+4])
			values[component] = math.Float32frombits(bits)
		}
		inverseBind := rl.Matrix{
			M0: values[0], M1: values[1], M2: values[2], M3: values[3],
			M4: values[4], M5: values[5], M6: values[6], M7: values[7],
			M8: values[8], M9: values[9], M10: values[10], M11: values[11],
			M12: values[12], M13: values[13], M14: values[14], M15: values[15],
		}
		bind := rl.MatrixInvert(inverseBind)
		transform := rl.Transform{Translation: rl.Vector3{X: bind.M12, Y: bind.M13, Z: bind.M14}, Rotation: rl.Quaternion{W: 1}}
		a, b, c := bind.M0, bind.M4, bind.M8
		d, e, f := bind.M1, bind.M5, bind.M9
		g, h, i := bind.M2, bind.M6, bind.M10
		det := a*(e*i-f*h) + b*(f*g-d*i) + c*(d*h-e*g)
		scale := rl.Vector3{
			X: rl.Vector3Length(rl.Vector3{X: a, Y: b, Z: c}),
			Y: rl.Vector3Length(rl.Vector3{X: d, Y: e, Z: f}),
			Z: rl.Vector3Length(rl.Vector3{X: g, Y: h, Z: i}),
		}
		if det < 0 {
			scale = rl.Vector3Negate(scale)
		}
		transform.Scale = scale
		if !rl.FloatEquals(det, 0) {
			rotationMatrix := bind
			rotationMatrix.M0 /= scale.X
			rotationMatrix.M4 /= scale.X
			rotationMatrix.M8 /= scale.X
			rotationMatrix.M1 /= scale.Y
			rotationMatrix.M5 /= scale.Y
			rotationMatrix.M9 /= scale.Y
			rotationMatrix.M2 /= scale.Z
			rotationMatrix.M6 /= scale.Z
			rotationMatrix.M10 /= scale.Z
			transform.Rotation = rl.QuaternionNormalize(rl.QuaternionFromMatrix(rotationMatrix))
		}
		pose[index] = transform
	}
	return pose, nil
}

func applySkinBindPose(model rl.Model, path string) error {
	pose, err := readSkinBindPose(path)
	if err != nil || len(pose) == 0 {
		return err
	}
	if len(pose) != int(model.BoneCount) {
		return fmt.Errorf("skin bind pose has %d bones, model has %d", len(pose), model.BoneCount)
	}
	bindPose := model.GetBindPose()
	bones := model.GetBones()
	for index := range pose {
		if index < len(bones) && lowerBodyBone(boneInfoName(bones[index])) {
			pose[index] = bindPose[index]
		}
	}
	copy(bindPose, pose)
	return nil
}
