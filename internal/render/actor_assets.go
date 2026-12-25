package render

import (
	"fmt"
	"path/filepath"
)

// A valid raylib.Model can be a default cube produced when the native GLB
// loader failed. Verify the actual runtime path before joining a live game.
// A custom model path may use the existing named-mesh path instead of our rig.
func (s *StylizedScene) requiredActorError() error {
	defaults := StylizedScene{resources: defaultResourcePaths()}
	for _, name := range []string{"guardian", "ranger", "cleric", "skeleton_warrior", "skeleton_archer", "skeleton_cleric"} {
		m, ok := s.models[name]
		meta := s.modelMeshes[name]
		clips := s.animations[name]
		_, idle := actorAnimation(clips, name, "Idle")
		path := s.configuredModelPath(name)
		fileErr := func(why string) error { return fmt.Errorf("%s: %s (%s)", name, filepath.Base(path), why) }
		if !ok || m.MeshCount < 1 || len(meta) != int(m.MeshCount) {
			return fileErr("model")
		}
		if rig := s.cryptActors[name]; rig != nil && idle && m.BoneCount > 0 && len(rig.parts) > gearPart {
			valid := true
			for _, p := range rig.parts {
				if p.VertexCount < 3 || p.VaoID == 0 {
					valid = false
					break
				}
			}
			if valid {
				continue
			}
		}
		if path == defaults.configuredModelPath(name) {
			return fileErr("rig/animation")
		}
		// Keep support for custom, fully imported actor geometry. Do not equate
		// an arbitrary bone layout with a broken install of the bundled hero.
		visible := false
		for i, p := range meta {
			mesh := m.GetMeshes()[i]
			if p.name != "" && actorMeshVisible(name, p) && mesh.VertexCount >= 3 && mesh.TriangleCount > 0 && mesh.VaoID != 0 {
				visible = true
				break
			}
		}
		if !visible {
			return fileErr("meshes")
		}
	}
	return nil
}

func (r *Renderer) ActorLoadError() error {
	if r.stylized != nil {
		return r.stylized.requiredActorError()
	}
	return nil
}
