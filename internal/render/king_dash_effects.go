package render

import (
	"image/color"
	"math"
	"unsafe"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A dash leaves an icy, torn wake in the air behind Morgrave, never an
// indicator in front of him. Geometry follows the buffered run position
// instead of wall clock time or a queue of particles at network endpoints.
// A single dynamic mesh handles both renderers and even a cold reconnect.
const kingWakeVertices = 2046

type kingWakeFX struct {
	xyz      []float32
	rgba     []byte
	mesh     rl.Mesh
	material rl.Material
	count    int
}

type wakeVertex struct {
	pt    point3
	color color.RGBA
}
type wakeFrame struct {
	origin, forward, right p.Vec2
	travel, length, speed  float32
	seed                   float32
	up                     point3
	bounds                 dungeon.Rect
	bounded, harmless      bool
}

func kingWakeFrame(s p.Snapshot, e p.EnemyState, d *dungeon.Dungeon, camera rl.Camera3D) (wakeFrame, bool) {
	if s.King == nil || e.Dead {
		return wakeFrame{}, false
	}
	k := s.King
	if k.Phase != 2 || k.Action != p.Pounce || k.RunLength <= 0 || k.Pass == 0 {
		return wakeFrame{}, false
	}
	dir := k.Direction.Normalize()
	if dir.Dot(dir) < .95 {
		return wakeFrame{}, false
	}
	travel := max(float32(0), min(k.RunLength, e.Position.Sub(k.RunOrigin).Dot(dir)))
	speed := min(float32(40), e.Velocity.Length())
	if travel < .045 || speed < 4 {
		return wakeFrame{}, false
	}
	// Limit the wake to about 120ms of real motion, and to the start of
	// this leg. At a reversal the new wake never clips across the old one.
	f := wakeFrame{origin: e.Position, forward: dir, right: dir.Perp(), travel: travel, length: min(travel, speed*.115), speed: speed, seed: float32(k.Pass%4093) * 2.399963, harmless: config.KingHarmlessRun(k.Pass, k.LastAction)}
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, worldPosition(e.Position, .85)))
	f.up = rl.Vector3Normalize(rl.Vector3CrossProduct(worldPosition(dir, 0), eye))
	if rl.Vector3LengthSqr(f.up) < .1 {
		f.up = v3(0, 1, 0)
	}
	if d != nil {
		if room := d.Room(e.RoomID); room != nil {
			f.bounds, f.bounded = room.Bounds, true
		}
	}
	return f, true
}

// All geometry has a longitudinal anchor on the traversed centreline; only
// its transverse offset can be displaced by the camera-facing ribbon width.
// Clamp that offset to the room floor using the real bounds (walls/props
// remain depth-writing solids in front of these transparent strands).
func (f wakeFrame) point(back, side, height float32) point3 {
	back = max(0, min(f.travel, back))
	at := f.origin.Sub(f.forward.Mul(back))
	if f.bounded {
		a, b := float32(-100), float32(100)
		for _, axis := range [][4]float32{{at.X, f.right.X, f.bounds.Min.X + .04, f.bounds.Max.X - .04}, {at.Y, f.right.Y, f.bounds.Min.Y + .04, f.bounds.Max.Y - .04}} {
			if axis[1] == 0 {
				continue
			}
			x, y := (axis[2]-axis[0])/axis[1], (axis[3]-axis[0])/axis[1]
			a = max(a, min(x, y))
			b = min(b, max(x, y))
		}
		if a <= b {
			side = max(a, min(b, side))
		}
	}
	return worldPosition(at.Add(f.right.Mul(side)), max(.018, height))
}
func (f wakeFrame) stripVertex(back, side, height, width float32) point3 {
	lateral := f.up.X*f.right.X + f.up.Z*f.right.Y
	return f.point(back, side+width*lateral, height+width*f.up.Y)
}
func (b *kingWakeFX) storage() {
	if b.xyz == nil {
		b.xyz = make([]float32, kingWakeVertices*3)
		b.rgba = make([]byte, kingWakeVertices*4)
	}
}
func (b *kingWakeFX) vertex(v wakeVertex) {
	i := b.count
	b.xyz[3*i], b.xyz[3*i+1], b.xyz[3*i+2] = v.pt.X, v.pt.Y, v.pt.Z
	b.rgba[4*i], b.rgba[4*i+1], b.rgba[4*i+2], b.rgba[4*i+3] = v.color.R, v.color.G, v.color.B, v.color.A
	b.count++
}
func (b *kingWakeFX) tri(a, c, d wakeVertex)     { b.vertex(a); b.vertex(c); b.vertex(d) }
func (b *kingWakeFX) quad(a, c, d, e wakeVertex) { b.tri(a, c, d); b.tri(a, d, e) }
func wakeColor(col uint32, alpha float32) color.RGBA {
	c := rgb(col)
	c.A = uint8(255 * min(float32(1), max(float32(0), alpha)))
	return c
}

// A retreat or the harmless first breakaway leaves the same physical
// speed silhouette, but its icy edge is softer and less brilliant than
// the charged body on damaging passes. It is not a painted warning.
func wakeRunTint(f wakeFrame, c color.RGBA) color.RGBA {
	if f.harmless {
		mist := rgb(0x8396aa)
		const mute = float32(.57)
		c.R = uint8(float32(c.R)*(1-mute) + float32(mist.R)*mute)
		c.G = uint8(float32(c.G)*(1-mute) + float32(mist.G)*mute)
		c.B = uint8(float32(c.B)*(1-mute) + float32(mist.B)*mute)
		c.A = uint8(float32(c.A) * .53)
	}
	return c
}

// Each filament has a transparent rim and a colored, tapered core. The
// wider dark wisps form a brief, ghostly smudge behind his bent shoulder;
// the narrow high-contrast threads tear away from it as he accelerates.
func (b *kingWakeFX) strand(f wakeFrame, offset, span, side, height, width, alpha, salt float32, near, far uint32) {
	span = min(span, f.length-offset)
	if span < .035 {
		return
	}
	const segs = 9
	var prev [3]wakeVertex
	for i := 0; i <= segs; i++ {
		u := float32(i) / segs
		back := offset + span*u
		// Blend tiny irregular curls into the long shape rather than a
		// ruler-straight neon bar or a permanent trace on the stone floor.
		curl := kingSin(u*6.7+f.seed+salt) * u
		lateral := side*(1+.32*u) + curl*.16
		y := height + .16*u + .08*curl
		w := width * (.72 + .65*kingSin(math.Pi*u)) * (1 - u*.77)
		strength := alpha * (1 - u) * (1 - u) * swingEase(back/.24) * swingEase(f.travel/.42) * wakeSpeedWeight(f.speed)
		if i == segs {
			strength = 0
		}
		col := wakeColor(near, strength)
		end := rgb(far)
		col.R = uint8(float32(col.R) + (float32(end.R)-float32(col.R))*u)
		col.G = uint8(float32(col.G) + (float32(end.G)-float32(col.G))*u)
		col.B = uint8(float32(col.B) + (float32(end.B)-float32(col.B))*u)
		col = wakeRunTint(f, col)
		edge := col
		edge.A = 0
		row := [3]wakeVertex{{f.stripVertex(back, lateral, y, -w), edge}, {f.stripVertex(back, lateral, y, 0), col}, {f.stripVertex(back, lateral, y, w), edge}}
		if i > 0 {
			b.quad(prev[0], prev[1], row[1], row[0])
			b.quad(prev[1], prev[2], row[2], row[1])
		}
		prev = row
	}
}

// Sparse icy flecks rise from the footsteps. They are anchored to the
// traversed world path, advect outwards, then dissolve. Sampling fixed
// distance births prevents jitter at network boundaries and avoids any
// actual particle queue (or the floor suddenly lighting up ahead).
func (b *kingWakeFX) flecks(f wakeFrame) {
	const step = float32(.31)
	j := int(f.travel / step)
	for i := 0; i < 13 && j-i >= 0; i++ {
		n := j - i
		rnd := kingSin(float32(n)*2.39996 + f.seed)
		anchor := float32(n)*step + .10*rnd
		if anchor < 0 || anchor > f.travel {
			continue
		}
		age := (f.travel - anchor) / f.speed
		if age <= .008 || age >= .125 {
			continue
		}
		u := age / .125
		back := f.travel - anchor
		side := (.18 + .36*u) * rnd
		height := .10 + .44*u*(1-u) + .06*kingSin(float32(n)*.91+f.seed)
		span := min(float32(.29), back*.62)
		center := wakeVertex{f.point(back, side, height), wakeRunTint(f, wakeColor(0xa6e5ff, .43*swingEase((1-u)*1.5)*wakeSpeedWeight(f.speed)))}
		transparent := wakeRunTint(f, wakeColor(0x6087b8, 0))
		width := .048 + .025*float32(n%3)
		tips := [4]wakeVertex{{f.point(back-span, side, height), transparent}, {f.stripVertex(back, side, height, width), transparent}, {f.point(back+span*.7, side, height+.035), transparent}, {f.stripVertex(back, side, height, -width), transparent}}
		for q := range tips {
			b.tri(center, tips[q], tips[(q+1)%4])
		}
	}
}

// Braking eliminates both length and intensity; full-speed dashes retain
// their original 44g look.
func wakeSpeedWeight(speed float32) float32 { return swingEase((speed - 4) / 12) }

func (b *kingWakeFX) animate(f wakeFrame) {
	b.count = 0
	b.storage()
	// Broad, low-alpha blue ink is concentrated around the trailing
	// silhouette of the ragged cloak, never across the whole dash lane.
	b.strand(f, .10, f.length*.83, -.20, .77, .24, .17, .3, 0x3271ad, 0x253355)
	b.strand(f, .18, f.length*.94, .22, 1.04, .27, .15, 4.1, 0x54a4d5, 0x263855)
	b.strand(f, .45, f.length*.68, .03, .69, .24, .11, 2.4, 0x6bb2db, 0x345076)
	// Different heights and lengths imply real velocity and emphasize
	// the knight's icy eyes/armor. Soft bright cores echo his sword.
	b.strand(f, .05, f.length*.92, -.37, 1.20, .069, .70, 1.2, 0xd3f7ff, 0x288fd3)
	b.strand(f, .12, f.length*.76, .37, .98, .060, .63, 2.6, 0xb7ecff, 0x387acb)
	b.strand(f, .31, f.length*.85, -.06, .53, .056, .48, 6.1, 0x8feaff, 0x315e9d)
	b.strand(f, .43, f.length*.61, -.43, .30, .043, .48, 4.6, 0x88bdff, 0x4568b6)
	b.strand(f, .52, f.length*.68, .41, .42, .045, .36, 9.2, 0xb5e7ff, 0x3c7b9b)
	b.flecks(f)
}
func (b *kingWakeFX) draw(r *Renderer, s p.Snapshot, e p.EnemyState) {
	b.count = 0
	f, ok := kingWakeFrame(s, e, r.dungeon, r.camera)
	if !ok {
		return
	}
	b.animate(f)
	b.drawMesh()
}

func (b *kingWakeFX) drawMesh() {
	if b.count == 0 {
		return
	}
	if b.mesh.VertexCount == 0 {
		b.mesh = rl.Mesh{VertexCount: kingWakeVertices, TriangleCount: kingWakeVertices / 3, Vertices: &b.xyz[0], Colors: &b.rgba[0]}
		rl.UploadMesh(&b.mesh, true)
		b.material = rl.LoadMaterialDefault()
	}
	m := b.mesh
	m.VertexCount = int32(b.count)
	m.TriangleCount = m.VertexCount / 3
	rl.UpdateMeshBuffer(m, 0, unsafe.Slice((*byte)(unsafe.Pointer(&b.xyz[0])), 12*b.count), 0)
	rl.UpdateMeshBuffer(m, 3, b.rgba[:4*b.count], 0)
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	rl.DisableBackfaceCulling()
	rl.DrawMesh(m, b.material, rl.MatrixIdentity())
	rl.EnableBackfaceCulling()
	rl.EnableDepthMask()
}
func (b *kingWakeFX) close() {
	if b.mesh.VertexCount != 0 {
		releaseSculpture(b.mesh)
		rl.UnloadMaterial(b.material)
		b.mesh = rl.Mesh{}
	}
}
