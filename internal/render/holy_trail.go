package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
	"slices"
)

const trailSize = 96

// A mask is shared by the whole path, including bends and end caps.
// Distance to the nearest segment drives both flame and ground glow.
type firePath struct {
	path    []p.Vec2
	hostile bool
	radius  float32
}
type trailMask struct {
	firePath
	world         *dungeon.Dungeon
	doorCount     int
	clipRooms     []*dungeon.Room
	clipCorridors []dungeon.Rect
	clipDoors     map[string]*dungeon.Door
	doors         map[*dungeon.Door]bool
	origin, span  p.Vec2
	texture       rl.Texture2D
}

func (m *trailMask) matches(d *dungeon.Dungeon, f firePath) bool {
	if f.radius != m.radius || !slices.Equal(m.path, f.path) || m.world != d || len(d.Doors) != m.doorCount {
		return false
	}
	for door, blocked := range m.doors {
		if blocked != door.Blocked() {
			return false
		}
	}
	return true
}

func (f firePath) sample(d *dungeon.Dungeon, q p.Vec2) color.RGBA {
	best := f.radius * f.radius
	var pixel color.RGBA
	for j, a := range f.path {
		if j == 0 && len(f.path) > 1 {
			continue
		}
		near := a
		if j > 0 {
			from := f.path[j-1]
			axis := a.Sub(from)
			u := min(1, max(0, q.Sub(from).Dot(axis)/max(.000001, axis.Dot(axis))))
			near = from.Add(axis.Mul(u))
		}
		v := q.Sub(near)
		ds := v.Dot(v)
		if ds >= best || d != nil && !d.LineClear(near, q) {
			continue
		}
		best = ds
	}
	pixel.R = byte(255 * max(0, 1-float32(math.Sqrt(float64(best)))/f.radius))
	return pixel
}

func (m *trailMask) build(d *dungeon.Dungeon, f firePath, pixels []color.RGBA) {
	m.buildAt(d, f, pixels, trailSize)
}

func (m *trailMask) buildAt(d *dungeon.Dungeon, f firePath, pixels []color.RGBA, size int) {
	m.world, m.doorCount = d, len(d.Doors)
	m.path = append(m.path[:0], f.path...)
	m.radius = f.radius
	if m.doors == nil {
		m.doors = make(map[*dungeon.Door]bool)
	}
	clear(m.doors)
	lo, hi := f.path[0], f.path[0]
	for _, q := range f.path[1:] {
		lo.X, lo.Y = min(lo.X, q.X), min(lo.Y, q.Y)
		hi.X, hi.Y = max(hi.X, q.X), max(hi.Y, q.Y)
	}
	margin := p.Vec2{X: f.radius + .12, Y: f.radius + .12}
	lo, hi = lo.Sub(margin), hi.Add(margin)
	m.origin, m.span = lo, hi.Sub(lo)
	// Restrict visibility checks to nearby doors. Inside one unobstructed
	// rectangular room every segment is visible by convexity.
	nearby := dungeon.Dungeon{Rooms: m.clipRooms[:0], Corridors: m.clipCorridors[:0], Doors: m.clipDoors}
	clear(nearby.Doors)
	overlaps := func(r dungeon.Rect) bool {
		return r.Max.X >= lo.X && r.Min.X <= hi.X && r.Max.Y >= lo.Y && r.Min.Y <= hi.Y
	}
	for _, room := range d.Rooms {
		if overlaps(room.Bounds) {
			nearby.Rooms = append(nearby.Rooms, room)
		}
	}
	for _, corridor := range d.Corridors {
		if overlaps(corridor.Envelope()) {
			nearby.Corridors = append(nearby.Corridors, corridor)
		}
	}
	for key, door := range d.Doors {
		reach := door.Width*.5 + .22
		pos := door.Position
		if pos.X >= lo.X-reach && pos.X <= hi.X+reach && pos.Y >= lo.Y-reach && pos.Y <= hi.Y+reach {
			m.doors[door] = door.Blocked()
			if !door.Blocked() {
				continue
			}
			if nearby.Doors == nil {
				nearby.Doors = make(map[string]*dungeon.Door)
			}
			nearby.Doors[key] = door
		}
	}
	m.clipRooms, m.clipCorridors, m.clipDoors = nearby.Rooms, nearby.Corridors, nearby.Doors
	clip := &nearby
	if len(nearby.Doors) == 0 {
		for _, room := range nearby.Rooms {
			if room.Bounds.Contains(lo) && room.Bounds.Contains(hi) {
				clip = nil
				break
			}
		}
	}
	for j := range size {
		for i := range size {
			q := lo.Add(p.Vec2{X: (float32(i) + .5) * m.span.X / float32(size), Y: (float32(j) + .5) * m.span.Y / float32(size)})
			pixels[j*size+i] = f.sample(clip, q)
		}
	}
}

func (b *flameBatch) releaseTrails() {
	for _, m := range b.trails {
		if m.texture.ID != 0 {
			rl.UnloadTexture(m.texture)
		}
	}
	b.wake.release()
	b.trails = nil
	b.usedTrails = 0
}

// Keep atlas flames overlapping at a fixed distance along the entire path.
// Duplicate points and the number of segments must not change the rhythm.
func (b *flameBatch) atlasTrail(d *dungeon.Dungeon, f firePath, fade float32) {
	palette := sacredFire
	if f.hostile {
		palette = hostileFire
	}
	seed := float32(0)
	emit := func(q p.Vec2) {
		b.add(flame{worldPosition(q, .08), point3{}, f.radius * 1.6, .86, seed, fade, palette})
		seed += 3.79
	}
	const step = float32(.24)
	emit(f.path[0])
	next := step
	for i, to := range f.path[1:] {
		from := f.path[i]
		axis := to.Sub(from)
		length := axis.Length()
		if length == 0 {
			continue
		}
		if !d.LineClear(from, to) {
			emit(to)
			next = step
			continue
		}
		for ; next <= length; next += step {
			emit(from.Add(axis.Mul(next / length)))
		}
		next -= length
	}
}

func (r *Renderer) fireStrip(f firePath, t, fade float32) {
	if len(f.path) == 0 || f.radius <= 0 || fade <= 0 {
		return
	}
	b := &r.flames
	hostile := f.hostile
	if b.clock < 0 {
		b.atlasTrail(r.dungeon, f, fade)
		return
	}
	if b.usedTrails == len(b.trails) {
		b.trails = append(b.trails, trailMask{})
	}
	m := &b.trails[b.usedTrails]
	b.usedTrails++
	if !m.matches(r.dungeon, f) {
		if b.pixels == nil {
			b.pixels = make([]color.RGBA, trailSize*trailSize)
		}
		m.build(r.dungeon, f, b.pixels)
		if m.texture.ID == 0 {
			img := rl.GenImageColor(trailSize, trailSize, rl.Blank)
			m.texture = rl.LoadTextureFromImage(img)
			rl.UnloadImage(img)
			rl.SetTextureFilter(m.texture, rl.FilterBilinear)
			rl.SetTextureWrap(m.texture, rl.WrapClamp)
		}
		rl.UpdateTexture(m.texture, b.pixels)
	}
	mat := b.beginVolume(r.camera.Position, t, 0)
	mat.GetMap(rl.MapDiffuse).Texture = m.texture
	// Rasterize the entry faces of one slab. The shader traces the clipped
	// path inside it, so no extra volumes overlap on the turns.
	const height = float32(1.38)
	center := v3(m.origin.X+m.span.X*.5, height*.5, m.origin.Y+m.span.Y*.5)
	delta := rl.Vector3Subtract(r.camera.Position, center)
	meta := color.RGBA{R: 6, A: byte(255 * min(1, fade))}
	if hostile {
		meta.G = 255
	}
	dx, dy, dz := v3(m.span.X*.5, 0, 0), v3(0, height*.5, 0), v3(0, 0, m.span.Y*.5)
	n := b.volumeFaces(0, center, delta, dx, dy, dz, meta)
	rl.SetShaderValue(b.brazier, b.sources, []float32{m.origin.X, m.origin.Y, m.span.X, m.span.Y}, rl.ShaderUniformVec4)
	b.flush(n, mat)
	mat.GetMap(rl.MapDiffuse).Texture = b.atlas
	endVolume()
}

func (r *Renderer) holyTrail(a p.Area, t float32) {
	if len(a.Path) >= 2 {
		fade := min(1, (a.Until-t)*4)
		if fade <= 0 || a.Radius <= 0 {
			return
		}
		path := firePath{path: a.Path, radius: a.Radius}
		if r.flames.wake.shader.ID == 0 {
			r.fireStrip(path, t, fade)
			return
		}
		r.drawClericWake(path, t, fade)
	}
}

// The server emits ordered samples per owner. Only join consecutive
// samples that could be neighbours without passing through a wall.
func (r *Renderer) enemyTrails(s p.Snapshot, t float32) {
	var points [6]p.Vec2
	var owner p.EntityID
	n := 0
	flush := func() {
		if n > 0 {
			r.fireStrip(firePath{points[:n], true, config.FireRadius}, t, 1)
			n = 0
		}
	}
	for _, a := range s.TraitAreas {
		if a.Kind != p.BurningTrail || float32(a.Until)/p.TickRate <= t {
			continue
		}
		if n > 0 && (owner != a.Source || n == len(points) || points[n-1].Distance(a.Position) > config.TrailSpacing+.05 || !r.dungeon.LineClear(points[n-1], a.Position)) {
			flush()
		}
		owner = a.Source
		points[n] = a.Position
		n++
	}
	flush()
}
