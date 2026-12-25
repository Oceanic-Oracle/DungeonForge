package render

import "fmt"

type Mode string

const (
	ModeVoxel    Mode = "voxel"
	ModeStylized Mode = "3d"
)

type Options struct {
	DisableShadows bool
	Renderer       string
	Debug          bool
	AssetRoot      string
}

func ParseMode(value string) (Mode, error) {
	switch Mode(value) {
	case ModeVoxel:
		return ModeVoxel, nil
	case ModeStylized:
		return ModeStylized, nil
	default:
		return "", fmt.Errorf("unknown renderer %q (voxel or 3d)", value)
	}
}
