package render

import (
	"image/color"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// No postprocess or silhouette pass: shade only fragments of the actual
// animated model and attachments which pass the existing world depth test.
// A missing standard shader uniform leaves the depth-tested foot clasp working.
const heroRimGLSL = `
uniform vec4 focusEye; // camera position + enabled in the local hero colour pass
float heroRim(vec3 normal, vec3 world) {
    float facing = abs(dot(normalize(normal), normalize(focusEye.xyz-world)));
    return 1.0-smoothstep(0.06,0.53,facing);
}
const vec3 focusSilver=vec3(0.55,0.51,0.42);
`

type heroFocusUniform struct {
	shader rl.Shader
	loc    int32
	value  *[4]float32
}

func makeHeroFocusUniform(shader rl.Shader) heroFocusUniform {
	return heroFocusUniform{shader: shader, loc: rl.GetShaderLocation(shader, "focusEye"), value: new([4]float32)}
}

func (u *heroFocusUniform) set(eye rl.Vector3, enabled bool) {
	if u.shader.ID == 0 || u.loc < 0 {
		return
	}
	*u.value = [4]float32{}
	if enabled {
		*u.value = [4]float32{eye.X, eye.Y, eye.Z, 1}
	}
	rl.SetShaderValue(u.shader, u.loc, u.value[:], rl.ShaderUniformVec4)
}

func focusTarget(s protocol.Snapshot, local protocol.PlayerState) protocol.EntityID {
	if local.ID == 0 {
		return 0
	}
	h := spectator(s, local)
	if h.Dead || h.Decoy {
		return 0
	}
	return h.ID
}

// A parted, flat silver clasp rather than another circle. The dark mount is
// visible on glass, the inset on wet stone. A still aid in either motion mode;
// no sprite, pulse, shadow submission or line drawn on top of a wall.
func drawHeroClasp(at protocol.Vec2, axes floorAxes) {
	one := func(side, tip, half, width, height float32, tint color.RGBA) {
		point := func(x, y float32) rl.Vector3 {
			return worldPosition(at.Add(axes.right.Mul(side*x)).Add(axes.forward.Mul(y)), height)
		}
		a, b, c, d := point(tip-.17, -half), point(tip, 0), point(tip-.17, half), point(tip-width, 0)
		// floorAxes.right = forward.Perp(); mirror the winding for the other half.
		if (b.Z-a.Z)*(c.X-a.X)-(b.X-a.X)*(c.Z-a.Z) < 0 {
			a, c = c, a
		}
		rl.DrawTriangle3D(a, b, d, tint)
		rl.DrawTriangle3D(d, b, c, tint)
	}
	for _, side := range [...]float32{-1, 1} {
		one(side, .88, .40, .20, .068, rgb(0x302a27))
		one(side, .846, .31, .110, .070, rgb(0xe4d6b0))
	}
}
