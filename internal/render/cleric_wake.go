package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A short floor burn doesn't need a 3D raymarch. A masked coal bed and
// staggered atlas tongues share one material/draw, with the same door and
// wall clipping applied to both. The precomputed flame atlas already has
// 64 animation frames of rising, curling sacred fire.
const wakeMaskSize = 40
const wakeFragment = `#version 330
in vec3 world;
in vec2 uv;
flat in vec4 meta;
uniform vec4 bounds;
uniform sampler2D texture0;
uniform sampler2D texture1;
out vec4 finalColor;
void main(){
    vec2 st=(world.xz-bounds.xy)/bounds.zw;
    float heat=texture(texture0,st).r;
    if(heat<.03) discard;
    if(meta.r<.5) {
        float core=smoothstep(.22,.96,heat);
        vec2 q=world.xz;
        float vein=.5+.26*sin(q.x*17.+q.y*8.+2.*sin(q.y*11.-q.x*7.))+.24*cos(q.x*11.-q.y*19.);
        float ember=smoothstep(.51,.91,vein)*core;
        finalColor=vec4(mix(vec3(.94,.23,.012),vec3(1.,.79,.23),core*.53+ember*.47),
                        smoothstep(.03,.50,heat)*(.13+.24*core+.25*ember)*meta.a);
    } else {
        vec4 fire=texture(texture1,uv);
        float a=fire.a*smoothstep(.055,.28,world.y)*smoothstep(.04,.44,heat)*meta.a;
        if(a<.012) discard;
        finalColor=vec4(fire.r,fire.g*(.66+.34*fire.b),fire.b*(.65+.35*fire.b),a*.87);
    }
}`

type wakeTongue struct {
	at                                p.Vec2
	width, height, speed, phase, skew float32
}
type clericWake struct {
	trailMask
	tongues []wakeTongue
}
type clericWakeBatch struct {
	shader rl.Shader
	bounds int32
	slots  []clericWake
	used   int
	pixels []color.RGBA
}

func (b *clericWakeBatch) init() {
	shader := rl.LoadShaderFromMemory(brazierVertex, wakeFragment)
	if !rl.IsShaderValid(shader) || shader.ID == rl.GetShaderIdDefault() {
		return
	}
	b.shader = shader
	b.bounds = rl.GetShaderLocation(shader, "bounds")
	shader.UpdateLocation(rl.ShaderLocMapNormal, rl.GetShaderLocation(shader, "texture1"))
}
func (b *clericWakeBatch) release() {
	for _, m := range b.slots {
		if m.texture.ID != 0 {
			rl.UnloadTexture(m.texture)
		}
	}
	b.used = 0
	b.slots = nil
}

// Advance by arc length, not by server samples, including around bends.
// Stagger the plumes on either bank independently to avoid a picket fence.
func wakeTongues(dst []wakeTongue, f firePath) []wakeTongue {
	dst = dst[:0]
	var carried float32
	idx := 0
	for i := 1; i < len(f.path); i++ {
		start := f.path[i-1]
		delta := f.path[i].Sub(start)
		length := delta.Length()
		if length < .00001 {
			continue
		}
		axis := delta.Mul(1 / length)
		for carried < length {
			seed := float64(idx) * 2.399963
			offset := float32(math.Sin(seed)) * .26 * f.radius
			point := start.Add(axis.Mul(carried)).Add(axis.Perp().Mul(offset))
			width := (1.17 + .29*float32(math.Cos(2*seed))) * f.radius
			dst = append(dst, wakeTongue{point, width, .83 + .28*float32(math.Sin(1.7*seed)) + .13*float32(math.Cos(.8*seed)), .86 + .13*float32(math.Cos(seed)), float32(idx) * .38197, .68 * float32(math.Cos(seed+.6))})
			carried += .255 + .055*float32(math.Cos(1.9*seed))
			idx++
		}
		carried -= length
	}
	return dst
}

func (b *clericWakeBatch) slot(d *dungeon.Dungeon, f firePath) *clericWake {
	// Sorting and expiry of snapshot areas must not force a second mask upload
	// for another still-burning strip. Reuse higher slots before rebuilding.
	for i := b.used; i < len(b.slots); i++ {
		if b.slots[i].matches(d, f) {
			if i != b.used {
				b.slots[i], b.slots[b.used] = b.slots[b.used], b.slots[i]
			}
			m := &b.slots[b.used]
			b.used++
			return m
		}
	}
	if b.used == len(b.slots) {
		b.slots = append(b.slots, clericWake{})
	}
	m := &b.slots[b.used]
	b.used++
	// UpdateTexture may read this storage through cgo. Do not embed its
	// backing array in the renderer; allocate it once on the first miss.
	if b.pixels == nil {
		b.pixels = make([]color.RGBA, wakeMaskSize*wakeMaskSize)
	}
	m.buildAt(d, f, b.pixels, wakeMaskSize)
	m.tongues = wakeTongues(m.tongues, f)
	if m.texture.ID == 0 {
		img := rl.GenImageColor(wakeMaskSize, wakeMaskSize, rl.Blank)
		m.texture = rl.LoadTextureFromImage(img)
		rl.UnloadImage(img)
		rl.SetTextureFilter(m.texture, rl.FilterBilinear)
		rl.SetTextureWrap(m.texture, rl.WrapClamp)
	}
	rl.UpdateTexture(m.texture, b.pixels)
	return m
}

func (r *Renderer) drawClericWake(f firePath, t, fade float32) {
	b := &r.flames
	wake := &b.wake
	m := wake.slot(r.dungeon, f)
	mat := b.mat
	mat.Shader = wake.shader
	diffuse, normal := mat.GetMap(rl.MapDiffuse), mat.GetMap(rl.MapNormal)
	oldDiffuse, oldNormal := diffuse.Texture, normal.Texture
	diffuse.Texture, normal.Texture = m.texture, b.atlas
	rl.DrawRenderBatchActive()
	rl.DisableBackfaceCulling()
	rl.DisableDepthMask()
	rl.SetShaderValue(mat.Shader, wake.bounds, []float32{m.origin.X, m.origin.Y, m.span.X, m.span.Y}, rl.ShaderUniformVec4)
	n := 0
	alpha := byte(min(1, fade) * 255)
	quad := func(vertices [4]point3, u, v, du, dv float32, plume byte) {
		if n+6 > len(b.rgba)/4 {
			b.flush(n, mat)
			n = 0
		}
		for _, k := range [...]int{0, 1, 2, 0, 2, 3} {
			q := vertices[k]
			x, y := u, v
			if k == 1 || k == 2 {
				x += du
			}
			if k >= 2 {
				y += dv
			}
			b.xyz[3*n], b.xyz[3*n+1], b.xyz[3*n+2] = q.X, q.Y, q.Z
			b.uv[2*n], b.uv[2*n+1] = x, y
			b.rgba[4*n], b.rgba[4*n+1], b.rgba[4*n+2], b.rgba[4*n+3] = plume, 0, 0, alpha
			n++
		}
	}
	lo, hi := m.origin, m.origin.Add(m.span)
	quad([4]point3{v3(lo.X, .059, lo.Y), v3(hi.X, .059, lo.Y), v3(hi.X, .059, hi.Y), v3(lo.X, .059, hi.Y)}, 0, 0, 0, 0, 0)
	side := p.Vec2{X: r.camera.Position.Z - r.camera.Target.Z, Y: r.camera.Target.X - r.camera.Position.X}.Normalize()
	if side == (p.Vec2{}) {
		side.X = 1
	}
	eye := p.Vec2{X: r.camera.Position.X, Y: r.camera.Position.Z}
	backwards := eye.Distance(f.path[0]) < eye.Distance(f.path[len(f.path)-1])
	for j := range m.tongues {
		i := j
		if backwards {
			i = len(m.tongues) - 1 - j
		}
		q := m.tongues[i]
		// One facing card instead of two crossed sheets. Sample texel centers
		// so adjacent animation frames cannot bleed into a flame's edge.
		k := int((t*q.speed+q.phase)*flameFrames) & (flameFrames - 1)
		u, v := (float32(k%8*fw)+.5)/(8*fw), (float32((k/8+8*sacredFire)*fh)+.5)/(24*fh)
		half := side.Add(side.Perp().Mul(q.skew)).Mul(q.width * .5)
		l, rr := q.at.Sub(half), q.at.Add(half)
		quad([4]point3{worldPosition(l, .064), worldPosition(rr, .064), worldPosition(rr, .064+q.height), worldPosition(l, .064+q.height)}, u, v, (fw-1.)/(8*fw), (fh-1.)/(24*fh), 255)
	}
	b.flush(n, mat)
	diffuse.Texture, normal.Texture = oldDiffuse, oldNormal
	endVolume()
}
