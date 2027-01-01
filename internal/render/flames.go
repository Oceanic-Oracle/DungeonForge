package render

import (
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"unsafe"
)

const (
	ember = iota
	hostileFire
	sacredFire
	bladeFire
	boltFire
	flameFrames = 64
	fw          = 40
	fh          = 64
)

type flame struct {
	root, wind                 point3
	width, height, seed, alpha float32
	palette                    int
}
type flameBatch struct {
	wake                    clericWakeBatch
	trails                  []trailMask
	usedTrails              int
	pixels                  []color.RGBA
	brazier                 rl.Shader
	clock, eyeFuel, sources int32
	params                  []float32
	atlas                   rl.Texture2D
	items                   []flame
	mesh                    rl.Mesh
	mat                     rl.Material
	xyz, uv                 []float32
	rgba                    []byte
}

// Periodic advection. The wide eddies bend the plume, the short waves
// erode the necks and detach small pockets above the fuel.
func flamePixels() []byte {
	data := make([]byte, fw*8*fh*24*4)
	clamp := func(v float64) float64 { return min(1, max(0, v)) }
	for i := range flameFrames {
		t := 2 * math.Pi * float64(i) / flameFrames
		for y := range fh {
			v := float64(y) / (fh - 1)
			a := 8*v - 2*t
			for x := range fw {
				u := float64(x)*2/(fw-1) - 1
				q := u - v*(.22*math.Sin(a)+.11*math.Cos(17*v-3*t))
				noise := .16*math.Sin(7*q+a) + .11*math.Cos(12*q-14*v+3*t) + .07*math.Sin(21*q+23*v-5*t)
				d := .68 - .86*v - math.Abs(q) + (.42+v)*noise
				alpha := clamp(d*6+.45) * clamp((1-math.Abs(u))*10) * clamp((1-v)*9) * clamp(v*24)
				heat := clamp(1.48*d + .19 - .21*v)
				for k := range 3 {
					n := 4 * ((k*8*fh+(i/8)*fh+y)*8*fw + (i%8)*fw + x)
					g, b := .27+.73*heat, .035+.67*heat*heat
					if k == hostileFire {
						g = .05 + .69*heat
						b = .025 + .11*heat
					}
					if k == sacredFire {
						g = .62 + .38*heat
						b = .14 + .85*heat
					}
					data[n], data[n+1], data[n+2], data[n+3] = 255, byte(255*g), byte(255*b), byte(245*alpha)
				}
			}
		}
	}
	return data
}
func (b *flameBatch) init() {
	// raylib receives this slice through cgo: keep its backing array separate
	// from Renderer, which also owns maps, slices and other Go pointers.
	b.params = make([]float32, combatBatchSize*8)
	b.wake.init()
	b.brazier = rl.LoadShaderFromMemory(brazierVertex, brazierFragment)
	if rl.IsShaderValid(b.brazier) && b.brazier.ID != rl.GetShaderIdDefault() {
		b.clock = rl.GetShaderLocation(b.brazier, "seconds")
		b.eyeFuel = rl.GetShaderLocation(b.brazier, "eyeFuel")
		b.sources = rl.GetShaderLocation(b.brazier, "sources[0]")
		if b.eyeFuel < 0 || b.sources < 0 {
			b.clock = -1
		}
	} else {
		b.clock = -1
	}
	img := rl.NewImage(flamePixels(), fw*8, fh*24, 1, rl.UncompressedR8g8b8a8)
	b.atlas = rl.LoadTextureFromImage(img)
	rl.SetTextureFilter(b.atlas, rl.FilterBilinear)
	b.mat = rl.LoadMaterialDefault()
	b.mat.GetMap(rl.MapDiffuse).Texture = b.atlas
	const vertices = 12 * 256
	b.xyz = make([]float32, vertices*3)
	b.uv = make([]float32, vertices*2)
	b.rgba = make([]byte, vertices*4)
	b.mesh = uploadDynamicMesh(rl.Mesh{VertexCount: vertices, TriangleCount: vertices / 3, Vertices: &b.xyz[0], Texcoords: &b.uv[0], Colors: &b.rgba[0]})
}
func (b *flameBatch) close() {
	b.releaseTrails()
	if b.wake.shader.ID != 0 {
		rl.UnloadShader(b.wake.shader)
	}
	if rl.IsShaderValid(b.brazier) && b.brazier.ID != rl.GetShaderIdDefault() {
		rl.UnloadShader(b.brazier)
	}
	releaseSculpture(b.mesh)
	// The material owns the atlas.
	rl.UnloadMaterial(b.mat)
}
func (b *flameBatch) flush(n int, mat rl.Material) {
	if n == 0 {
		return
	}
	m := b.mesh
	m.VertexCount = int32(n)
	m.TriangleCount = int32(n / 3)
	rl.UpdateMeshBuffer(m, 0, unsafe.Slice((*byte)(unsafe.Pointer(&b.xyz[0])), 12*n), 0)
	rl.UpdateMeshBuffer(m, 1, unsafe.Slice((*byte)(unsafe.Pointer(&b.uv[0])), 8*n), 0)
	rl.UpdateMeshBuffer(m, 3, b.rgba[:4*n], 0)
	rl.DrawMesh(m, mat, rl.MatrixIdentity())
}
func (b *flameBatch) add(f flame) {
	if b != nil && f.alpha > 0 && f.height > 0 {
		if b.clock < 0 && (f.palette == bladeFire || f.palette == boltFire) {
			if f.palette == bladeFire {
				rl.DrawCylinderEx(f.root, rl.Vector3Add(f.root, f.wind), .11, .05, 8, rl.Fade(rl.Orange, f.alpha))
			} else {
				rl.DrawCylinderEx(f.root, rl.Vector3Add(f.root, f.wind), .19, .01, 8, rl.Gold)
			}
			return
		}
		f.root.Y = max(.035, f.root.Y)
		b.items = append(b.items, f)
	}
}
func firePower(t, seed float32) float32 {
	return .88 + .09*float32(math.Sin(float64(t*11+seed))) + .06*float32(math.Cos(float64(t*17+2*seed)))
}
func (b *flameBatch) draw(t float32) {
	if len(b.items) == 0 {
		return
	}
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	count := 0
	for _, f := range b.items {
		speed := .87 + .16*float32(math.Sin(float64(f.seed)))
		phase := t*speed + f.seed
		height := f.height * firePower(t, f.seed)
		for j := range 2 {
			frame := int(phase*flameFrames+float32(j*23)) & 63
			u, v := float32(frame%8)/8, float32(frame/8+8*f.palette)/24
			axis := rl.Vector3Scale(radial(float64(f.seed)+float64(j)*math.Pi/2), f.width*.5)
			top := rl.Vector3Add(f.root, f.wind)
			top.Y += height
			corners := [4]point3{rl.Vector3Subtract(f.root, axis), rl.Vector3Add(f.root, axis), rl.Vector3Add(top, axis), rl.Vector3Subtract(top, axis)}
			for _, k := range [...]int{0, 1, 2, 0, 2, 3} {
				q := corners[k]
				x, y := u, v
				if k == 1 || k == 2 {
					x += 1. / 8
				}
				if k >= 2 {
					y += 1. / 24
				}
				b.uv[count*2], b.uv[count*2+1] = x, y
				b.xyz[count*3], b.xyz[count*3+1], b.xyz[count*3+2] = q.X, q.Y, q.Z
				j := count * 4
				b.rgba[j], b.rgba[j+1], b.rgba[j+2], b.rgba[j+3] = 255, 255, 255, uint8(235*min(1, f.alpha))
				count++
				if count*4 == len(b.rgba) {
					b.flush(count, b.mat)
					count = 0
				}
			}
		}
	}
	b.flush(count, b.mat)
	for _, f := range b.items {
		if f.height < .37 {
			continue
		}
		u := float32(math.Mod(math.Abs(float64(t*.83+f.seed)), 1))
		q := rl.Vector3Add(f.root, rl.Vector3Scale(f.wind, u))
		q.X += u * .26 * float32(math.Sin(float64(5*u+f.seed)))
		q.Y += f.height * (.42 + .85*u)
		if u < .54 {
			rl.DrawLine3D(q, rl.Vector3Add(q, v3(.017, .073, 0)), rl.Fade(gold, f.alpha*(1-u)))
		}
		if f.alpha < .65 || f.height > .8 {
			rl.DrawSphereEx(q, .05+.11*u, 3, 5, rl.Fade(rgb(0x756d69), .095*(1-u)))
		}
	}
	rl.DrawRenderBatchActive()
	rl.EnableBackfaceCulling()
	rl.EnableDepthMask()
	b.items = b.items[:0]
}
func (r *Renderer) fires(s p.Snapshot) {
	t := frameTime(s)
	r.drawBraziers(t)
	r.enemyTrails(s, t)

	for _, h := range s.Players {
		if !h.Dead && float32(h.IgnitedUntil)/p.TickRate > t {
			for i := range 2 {
				q := worldPosition(h.Position, .96)
				q.X += float32(i)*.56 - .28
				r.flames.add(flame{q, worldPosition(h.Velocity.Mul(-.04), 0), .43, .83, float32(i) * 3, .85, hostileFire})
			}
		}
	}
	if r.flames.clock < 0 {
		r.flames.draw(t)
	} else {
		r.drawCombatFire(t)
	}
}

// Fire-bearing enemies can have the trait without a temporary burn debuff.
func (b *flameBatch) enemyFire(e p.EnemyState, t float32, roots [3]point3) {
	if e.Dead || e.Trait != p.BurningTrail && e.BurnUntil <= t {
		return
	}
	alpha := min(1, (e.BurnUntil-t)*3)
	if e.Trait == p.BurningTrail {
		alpha = 1
	}
	size := float32(1)
	if e.Kind == p.BoneRat || e.Kind == p.ExplodingSkull {
		size = .46
	}
	for i, q := range roots {
		b.add(flame{q, worldPosition(e.Velocity.Mul(-.038), 0), .64 * size, (.88 + .07*float32(i)) * size, float32(e.ID%799) + float32(i)*3.1, .94 * alpha, hostileFire})
	}
}
func bodyFireRoots(base point3, yaw float32) [3]point3 {
	return [3]point3{modelPoint(base, yaw, -.37, 1.27, 0), modelPoint(base, yaw, .37, 1.27, 0), modelPoint(base, yaw, 0, .96, .08)}
}
