package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

// Grayscale masks share one additive pass. Geometry stays in world space,
// so walls and characters occlude it and the same pass works in both modes.
const (
	lightBloom = iota
	lightStar
	lightRay
	lightSpark
	lightSeal
	lightFeather
	lightArc
	lightRipple
)

func skillLightAtlas() rl.Texture2D {
	const size = 256
	pixels := make([]byte, 4*8*size*size)
	for y := range size {
		for x := range size {
			u, v := (float64(x)+.5)/size*2-1, (float64(y)+.5)/size*2-1
			r, theta := math.Hypot(u, v), math.Atan2(v, u)
			abs, exp := math.Abs, math.Exp
			fall := func(x float64) float64 { return max(0, 1-abs(x)) }
			line := func(d, w float64) float64 { return fall(d/w) + .26*exp(-abs(d)/(3*w)) }
			edge := min(1, 14*fall(max(abs(u), abs(v))))
			glow := exp(-5*r*r)*.45 + exp(-19*r*r)*.55
			star := exp(-55*abs(v))*fall(u)*fall(u) + exp(-68*abs(u))*fall(v) + .55*exp(-38*r*r)
			ray := .4*exp(-5*v*v) + .72*exp(-88*v*v)
			spark := ray * math.Sqrt(fall(u))
			// Twelve pointed sun with a fine, interrupted outer band.
			angle := math.Remainder(theta, math.Pi/6)
			a, b := r*math.Cos(angle), abs(r*math.Sin(angle))
			seal := .8*line(r-.87, .009) + line(r-.71, .012) + .5*line(r-.66, .007)
			if a > .53 && a < .99 {
				seal += line(b-.31*min(.99-a, a-.53), .011)
			}
			if a > .74 && a < .837 {
				seal += .72 * line(b-.19, .011)
			}
			if abs(angle) > .074 {
				seal += .65 * line(r-.92, .008)
			}
			// Curved shaft and staggered barbs. Long axis runs from -1 to +1.
			h := v - .22*(1-u*u)
			width := max(.001, math.Sqrt(max(0, 1-u*u))*(.77-.22*u))
			barb := .65 + .35*math.Sin(59*(u-.48*abs(h)))
			feather := line(h, .036)*min(1, fall(u)*6) + min(1, fall(h/width)*4)*barb*min(1, fall(u)*8)
			arc := line(v, .055)*(.73+.24*math.Sin(3*u+v)) + .19*line(v-.4*math.Sin(4*u), .023)
			wave := .74*line(r-.88, .017) + .44*line(r-.78-.035*math.Sin(theta*8), .01) + .27*exp(-18*abs(r-.84))
			for i, mask := range [...]float64{glow, star, ray, spark, seal, feather, arc, wave} {
				j := 4 * ((i/4*size+y)*4*size + i%4*size + x)
				pixels[j], pixels[j+1], pixels[j+2], pixels[j+3] = 255, 255, 255, byte(255*edge*min(1, max(0, mask)))
			}
		}
	}
	tex := rl.LoadTextureFromImage(rl.NewImage(pixels, size*4, size*2, 1, rl.UncompressedR8g8b8a8))
	rl.GenTextureMipmaps(&tex)
	rl.SetTextureFilter(tex, rl.FilterTrilinear)
	return tex
}

type skillLightQuad struct {
	corners [4]point3
	mask    int
	tint    color.RGBA
}
type skillLightBatch struct {
	quads          []skillLightQuad
	mat            rl.Material
	right, up, eye point3
	nearBodies     [3]p.Vec2
	bodyCount      int
}

func (b *skillLightBatch) init() {
	b.mat = rl.LoadMaterialDefault()
	b.mat.GetMap(rl.MapDiffuse).Texture = skillLightAtlas()
}

func (b *skillLightBatch) begin(camera rl.Camera3D) {
	b.quads = b.quads[:0]
	b.bodyCount = 0
	b.eye = rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, camera.Target))
	b.right = rl.Vector3Normalize(rl.Vector3CrossProduct(camera.Up, b.eye))
	b.up = rl.Vector3CrossProduct(b.eye, b.right)
}

// Soften local decorative particles around living party members, regardless
// of hidden enemy presence. The existing seal/ripple, shield, beams and
// impact star silhouettes are not altered. Bounded by the three hero slots.
func (b *skillLightBatch) combatants(s p.Snapshot, d *dungeon.Dungeon) {
	b.bodyCount = 0
	for _, h := range s.Players {
		if h.Dead || (d != nil && !d.Lit(h.Position)) || b.bodyCount == len(b.nearBodies) {
			continue
		}
		b.nearBodies[b.bodyCount] = h.Position
		b.bodyCount++
	}
}

func (b *skillLightBatch) decorativeOpacity(at point3) float32 {
	if at.Y < .22 || at.Y > 2.45 {
		return 1
	}
	scale := float32(1)
	for _, h := range b.nearBodies[:b.bodyCount] {
		delta := p.Vec2{X: at.X, Y: at.Z}.Sub(h)
		d2 := delta.Dot(delta)
		if d2 < 2.25 {
			scale = min(scale, .54+.46*d2/2.25)
		}
	}
	return scale
}

func (b *skillLightBatch) close() {
	if b.mat.Maps != nil {
		rl.UnloadMaterial(b.mat)
		b.mat = rl.Material{}
	}
}

// The combat fire pass runs immediately afterwards and rewrites this streaming
// vertex buffer. No additional mesh allocation or per-particle draw calls.
func (b *skillLightBatch) draw(stream *flameBatch) {
	if len(b.quads) == 0 {
		return
	}
	rl.DrawRenderBatchActive()
	rl.BeginBlendMode(rl.BlendAdditive)
	rl.DisableBackfaceCulling()
	rl.DisableDepthMask()
	n := 0
	for _, q := range b.quads {
		if 3*(n+6) > len(stream.xyz) {
			stream.flush(n, b.mat)
			n = 0
		}
		for _, j := range [...]int{0, 1, 2, 2, 3, 0} {
			v := q.corners[j]
			stream.xyz[3*n], stream.xyz[3*n+1], stream.xyz[3*n+2] = v.X, v.Y, v.Z
			stream.uv[2*n] = float32(q.mask%4+[4]int{0, 1, 1, 0}[j]) * .25
			stream.uv[2*n+1] = float32(q.mask/4+j/2) * .5
			stream.rgba[4*n], stream.rgba[4*n+1], stream.rgba[4*n+2], stream.rgba[4*n+3] = q.tint.R, q.tint.G, q.tint.B, q.tint.A
			n++
		}
	}
	stream.flush(n, b.mat)
	rl.EnableDepthMask()
	rl.EnableBackfaceCulling()
	rl.EndBlendMode()
}
func (b *skillLightBatch) quad(mask int, a, c, d, e point3, hex uint32, alpha float32) {
	if alpha <= .004 {
		return
	}
	if mask == lightBloom || mask == lightSpark {
		center := rvScale(rvAdd(rvAdd(a, c), rvAdd(d, e)), .25)
		alpha *= b.decorativeOpacity(center)
	}
	b.quads = append(b.quads, skillLightQuad{[4]point3{a, c, d, e}, mask, rvPaint(hex, alpha)})
}
func (b *skillLightBatch) plane(mask int, center, x, y point3, hex uint32, alpha float32) {
	l, r := rl.Vector3Subtract(center, x), rvAdd(center, x)
	b.quad(mask, rl.Vector3Subtract(l, y), rl.Vector3Subtract(r, y), rvAdd(r, y), rvAdd(l, y), hex, alpha)
}
func (b *skillLightBatch) floor(mask int, q p.Vec2, r, angle float32, hex uint32, alpha float32) {
	if r <= 0 || alpha <= 0 {
		return
	}
	x := p.Vec2{X: rvCos(angle) * r, Y: rvSin(angle) * r}
	b.plane(mask, worldPosition(q, .078), worldPosition(x, 0), worldPosition(x.Perp(), 0), hex, alpha)
}
func (b *skillLightBatch) glow(q point3, r float32, hex uint32, alpha float32) {
	b.plane(lightBloom, q, rvScale(b.right, r), rvScale(b.up, r), hex, alpha)
}
func (b *skillLightBatch) star(q point3, r float32, hex uint32, alpha float32) {
	b.glow(q, r*.65, hex, alpha*.8)
	b.plane(lightStar, q, rvScale(b.right, r), rvScale(b.up, r*.82), hex, alpha)
}
func (b *skillLightBatch) strip(mask int, a, c point3, start, end float32, hex uint32, alpha float32) {
	if alpha <= 0 {
		return
	}
	axis := rl.Vector3Normalize(rl.Vector3CrossProduct(b.eye, rl.Vector3Subtract(c, a)))
	x, y := rvScale(axis, start), rvScale(axis, end)
	b.quad(mask, rl.Vector3Subtract(a, x), rl.Vector3Subtract(c, y), rvAdd(c, y), rvAdd(a, x), hex, alpha)
}
func (b *skillLightBatch) beam(a, c point3, width float32, hex uint32, alpha float32) {
	b.strip(lightRay, a, c, width, width, hex, alpha)
	b.strip(lightRay, a, c, width*.24, width*.24, 0xfff6df, alpha*.92)
}

// Deterministic ballistic sparks with motion trails, independent of frame rate.
func (b *skillLightBatch) burst(at point3, t, r float32, hex uint32, count int) {
	if t < 0 || t >= .5 {
		return
	}
	t *= 2
	if motion.reduced {
		b.glow(at, r*.54, hex, .65*(1-t))
		return
	}
	fade := 1 - t*t
	b.star(at, r*(1.4-t), hex, fade)
	for i := range count {
		angle := float32(i) * 2.39996
		vel := v3(rvCos(angle), .5+.94*rvSin(angle*3.1), rvSin(angle))
		vel = rvScale(vel, r*(.66+.43*rvCos(angle*2.7)))
		pos := func(k float32) point3 {
			q := rvAdd(at, rvScale(vel, k))
			q.Y = max(.06, q.Y-1.32*k*k)
			return q
		}
		end := pos(t)
		b.strip(lightSpark, pos(max(0, t-.16)), end, .023, .086, hex, fade)
		if i%3 == 0 {
			b.glow(end, .13, 0xfff2bd, fade)
		}
	}
}
