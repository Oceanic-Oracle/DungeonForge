package render

import (
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

// Two vec4 uniforms per source fit the minimum GLSL 330 fragment budget.
const combatBatchSize = 64
const combatLayer = 5

func (b *flameBatch) beginVolume(camera point3, t, y float32) rl.Material {
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	rl.SetShaderValue(b.brazier, b.clock, []float32{t}, rl.ShaderUniformFloat)
	rl.SetShaderValue(b.brazier, b.eyeFuel, []float32{camera.X, camera.Y, camera.Z, y}, rl.ShaderUniformVec4)
	mat := b.mat
	mat.Shader = b.brazier
	return mat
}
func endVolume() {
	rl.EnableBackfaceCulling()
	rl.EnableDepthMask()
}

// The incoming camera is expressed in the same sheared coordinates as the
// ray in GLSL. Only entry faces contribute, including when a tip bends back.
func (b *flameBatch) combatBox(n, index int, eye point3, f flame, t float32) int {
	if f.palette == bladeFire || f.palette == boltFire {
		// One volume runs from the hilt to the tip, or from the bolt to its wake.
		v := f.wind
		mid := rl.Vector3Add(f.root, rl.Vector3Scale(v, .5))
		src := b.params[index*8:]
		src[0], src[1], src[2], src[3] = f.root.X, f.root.Y, f.root.Z, f.width
		src[4], src[5], src[6], src[7] = v.X, v.Y, v.Z, f.seed
		extent := func(x float32) float32 { return max(x, -x)*.5 + f.width }
		return b.volumeFaces(n, mid, rl.Vector3Subtract(eye, mid), v3(extent(v.X), 0, 0), v3(0, extent(v.Y), 0), v3(0, 0, extent(v.Z)), color.RGBA{R: 7, G: byte(index), B: byte(f.palette), A: byte(f.alpha * 255)})
	}
	width := f.width
	height := max(.04, f.height*firePower(t, f.seed)*1.32)
	wind := rl.Vector3ClampValue(v3(f.wind.X, 0, f.wind.Z), 0, min(.6, height*.8))
	src := b.params[index*8:]
	src[0], src[1], src[2], src[3] = f.root.X, f.root.Y, f.root.Z, width
	src[4], src[5], src[6], src[7] = wind.X, wind.Z, height, float32(math.Mod(float64(f.seed), 251))
	center := rl.Vector3Add(f.root, rl.Vector3Scale(rl.Vector3Add(wind, v3(0, height, 0)), .5))
	d := rl.Vector3Subtract(eye, center)
	d.X -= wind.X * d.Y / height
	d.Z -= wind.Z * d.Y / height
	dx, dy, dz := v3(width*.58, 0, 0), v3(wind.X*.5, height*.5, wind.Z*.5), v3(0, 0, width*.58)
	return b.volumeFaces(n, center, d, dx, dy, dz, color.RGBA{R: combatLayer, G: byte(index), B: byte(f.palette), A: byte(255 * min(1, f.alpha))})
}
func (b *flameBatch) volumeFaces(n int, center, d, dx, dy, dz point3, meta color.RGBA) int {
	face := func(distance, extent float32, normal, u, v point3) {
		if max(distance, -distance) <= extent {
			return
		}
		if distance < 0 {
			normal = rl.Vector3Negate(normal)
		}
		c := rl.Vector3Add(center, normal)
		for _, sign := range [6][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, -1}, {1, 1}, {-1, 1}} {
			q := rl.Vector3Add(c, rl.Vector3Add(rl.Vector3Scale(u, sign[0]), rl.Vector3Scale(v, sign[1])))
			b.xyz[n*3], b.xyz[n*3+1], b.xyz[n*3+2] = q.X, q.Y, q.Z
			b.rgba[n*4], b.rgba[n*4+1], b.rgba[n*4+2], b.rgba[n*4+3] = meta.R, meta.G, meta.B, meta.A
			n++
		}
	}
	face(d.X, dx.X, dx, dy, dz)
	face(d.Y, dy.Y, dy, dx, dz)
	face(d.Z, dz.Z, dz, dx, dy)
	return n
}
func (r *Renderer) drawCombatFire(t float32) {
	b := &r.flames
	if len(b.items) == 0 {
		return
	}
	mat := b.beginVolume(r.camera.Position, t, 0)
	for items := b.items; len(items) > 0; {
		count := min(combatBatchSize, len(items))
		n := 0
		for i, f := range items[:count] {
			n = b.combatBox(n, i, r.camera.Position, f, t)
		}
		rl.SetShaderValueV(b.brazier, b.sources, b.params[:count*8], rl.ShaderUniformVec4, int32(count*2))
		b.flush(n, mat)
		items = items[count:]
	}
	b.items = b.items[:0]
	endVolume()
}
