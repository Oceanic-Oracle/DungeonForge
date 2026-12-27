package render

import (
	"math"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Both the planted boot and the physical flagstones share this exact
// event time, including interpolation. A buffered future cast may cue
// the actor's small boot lift, but no ground moves before actual contact.
func shoutAge(s p.Snapshot, a p.Area) float32 {
	now := s.SwarmTick
	if now <= 0 {
		now = float64(s.Tick) + float64(s.FrameOffset)*p.TickRate
	}
	return float32((now - float64(a.CastTick)) / p.TickRate)
}

const shoutRippleLife = float32(.55)
const shoutTileLimit = 192

type shoutGroundTile struct {
	center                    p.Vec2
	corners                   [8]p.Vec2
	n                         int
	base, delay, height, tilt float32
	direction                 p.Vec2
	tint                      uint32
}
type shoutRippleKey struct {
	d      *dungeon.Dungeon
	owner  p.EntityID
	cast   uint64
	center p.Vec2
	radius float32
	mode   Mode
}
type shoutRipplePlan struct {
	key   shoutRippleKey
	tiles [shoutTileLimit]shoutGroundTile
	n     int
}

// Only four short, overlapping presentation events are retained. The
// all-room paving random stream is replayed once per cast, not per frame.
// The VBO itself is the existing kingFractureFX buffer reused by bosses.
type shoutRippleFX struct {
	plans [4]shoutRipplePlan
	next  int
}

func (f *shoutRippleFX) plan(a p.Area, d *dungeon.Dungeon, s p.Snapshot, mode Mode) *shoutRipplePlan {
	key := shoutRippleKey{d: d, owner: a.Owner, cast: a.CastTick, center: a.Center, radius: a.Radius, mode: mode}
	for i := range f.plans {
		if f.plans[i].key == key {
			return &f.plans[i]
		}
	}
	b := &f.plans[f.next%len(f.plans)]
	f.next++
	b.build(key, a, s)
	return b
}
func (b *shoutRipplePlan) build(key shoutRippleKey, a p.Area, s p.Snapshot) {
	b.n = 0
	b.key = key
	d := key.d
	if d == nil || key.radius <= 0 {
		return
	}
	// Use the very same room index that the real paving uses. A cast
	// from a passage is restricted to that actual corridor floor.
	var room p.RoomID
	var bounds dungeon.Rect
	var variant int
	found := false
	for i, r := range d.AllRooms() {
		if r.Bounds.Contains(a.Center) {
			room = r.ID
			bounds = r.Bounds
			variant = i
			found = true
			break
		}
	}
	if !found {
		for _, c := range d.Corridors {
			if c.Contains(a.Center) {
				bounds = c
				found = true
				break
			}
		}
	}
	if !found {
		return
	}
	// Actual exact radial clip, including thin furniture and shut gates.
	// At the outer edge only the existing tile's impacted portion rises.
	// Tiles blocked by props are left intact; no wave leaps through walls.
	clip := func(q p.Vec2) (p.Vec2, bool) {
		delta := q.Sub(a.Center)
		dist := delta.Length()
		if dist < .00001 {
			return q, true
		}
		dir := delta.Normalize()
		if room != "" {
			limit := d.GroundReach(room, a.Center, dir, a.Radius)
			if limit+.012 < min(dist, a.Radius) {
				return q, false
			}
		} else if !d.LineClear(a.Center, a.Center.Add(dir.Mul(min(dist, a.Radius)))) {
			return q, false
		}
		return a.Center.Add(dir.Mul(min(dist, a.Radius-.012))), true
	}
	foot := shoutContactPoint(a)
	add := func(tile shoutGroundTile) {
		if b.n >= len(b.tiles) {
			return
		}
		tile.center = bounds.Project(tile.center)
		for i := range tile.corners[:tile.n] {
			tile.corners[i] = bounds.Project(tile.corners[i])
		}
		distance := tile.center.Distance(a.Center)
		if distance > a.Radius-.035 {
			return
		}
		if _, ok := clip(tile.center); !ok {
			return
		}
		for i, q := range tile.corners[:tile.n] {
			at, ok := clip(q)
			if !ok || !bounds.Contains(at) {
				return
			}
			tile.corners[i] = at
		}
		seed := float32(b.n)*2.399963 + float32(a.CastTick%97)*.37
		strength := .56 + .44*kingCos(seed)*kingCos(seed)
		// Contact starts under the planted boot, then reaches the true
		// area radius in roughly .28 seconds. Small uneven delays keep
		// the stone wave organic, not an artificial circular outline.
		tile.delay = max(0, (distance-.48)/max(.2, a.Radius-.48)*.28+.012*kingSin(seed*2.7))
		if tile.center.Distance(foot) < .80 {
			tile.delay = 0
		}
		tile.height = (.30 + .13*(1-distance/a.Radius)) * strength
		tile.tilt = .115 + .085*kingSin(seed*.73)*kingSin(seed*.73)
		tile.direction = tile.center.Sub(a.Center).Normalize()
		if tile.direction.Dot(tile.direction) < .9 {
			tile.direction = p.Vec2{Y: 1}
		}
		b.tiles[b.n] = tile
		b.n++
	}
	if key.mode != ModeVoxel {
		center := bounds.Center()
		eachCryptFlagstone(bounds, variant, func(stone cryptFlagstone) {
			tile := shoutGroundTile{center: p.Vec2{X: center.X + stone.center.X, Y: center.Y + stone.center.Z}, n: 8, base: stone.center.Y, tint: stone.tint}
			for i, q := range stone.top {
				tile.corners[i] = p.Vec2{X: center.X + q.X, Y: center.Y + q.Z}
			}
			add(tile)
		})
		return
	}
	// Voxel uses a flat shader-gridded floor, so temporarily lift square
	// game tiles aligned to its actual world-space grid, using the same
	// resting floor shade, not the Lich's purple broken masonry.
	color := uint32(0x373a43)
	if room == "" {
		color = 0x30333b
	}
	if r := d.Room(room); r != nil && r.Visited && r.Role == dungeon.RoleRest {
		color = 0x2d4146
	}
	for _, r := range s.Rooms {
		if r.ID == room && r.State == dungeon.RoomActive {
			color = 0x463234
		}
	}
	span := a.Radius + max(abs32(bounds.ShiftX), abs32(bounds.ShiftY))*.5
	for y := max(bounds.Min.Y, float32(math.Floor(float64(a.Center.Y-span)))); y < min(bounds.Max.Y, a.Center.Y+span); y = float32(math.Floor(float64(y))) + 1 {
		nextY := min(bounds.Max.Y, float32(math.Floor(float64(y)))+1)
		for x := max(bounds.Min.X, float32(math.Floor(float64(a.Center.X-span)))); x < min(bounds.Max.X, a.Center.X+span); x = float32(math.Floor(float64(x))) + 1 {
			nextX := min(bounds.Max.X, float32(math.Floor(float64(x)))+1)
			if nextX-x < .09 || nextY-y < .09 {
				continue
			}
			tile := shoutGroundTile{center: p.Vec2{X: (x + nextX) * .5, Y: (y + nextY) * .5}, n: 4, base: -.025, tint: color}
			tile.corners[0] = p.Vec2{X: x + .014, Y: y + .014}
			tile.corners[1] = p.Vec2{X: nextX - .014, Y: y + .014}
			tile.corners[2] = p.Vec2{X: nextX - .014, Y: nextY - .014}
			tile.corners[3] = p.Vec2{X: x + .014, Y: nextY - .014}
			add(tile)
		}
	}
}

// A fast upstroke, softer settling and complete return to the original
// surface. Tiny stagger offsets are fixed at cast time, no per-frame RNG.
func shoutTileWeight(age, delay float32) float32 {
	if age < 0 || age >= shoutRippleLife {
		return 0
	}
	t := age - delay
	if t < -.006 || t >= .255 {
		return 0
	}
	return faultEase((t+.018)/.060) * (1 - faultEase((t-.064)/.191))
}
func (t shoutGroundTile) write(mesh *kingFractureFX, age float32) {
	w := shoutTileWeight(age, t.delay)
	if w < .012 {
		return
	}
	var top, bottom [8]point3
	up := w * t.height
	center := worldPosition(t.center, t.base+up+.009)
	for j, q := range t.corners[:t.n] {
		// Leading edge rises, rear edge follows through. The entire
		// intact flagstone tilts as a unit and settles; no lasting crack.
		slope := q.Sub(t.center).Dot(t.direction) * t.tilt * w
		top[j] = worldPosition(q, t.base+max(.005, up+slope)+.009)
		bottom[j] = worldPosition(q, t.base-.024)
	}
	for j := 0; j < t.n; j++ {
		k := (j + 1) % t.n
		mesh.tri(center, top[j], top[k], t.tint)
		mesh.quad(bottom[j], bottom[k], top[k], top[j], t.tint-0x101010)
	}
}
func (b *shoutRipplePlan) emit(mesh *kingFractureFX, age float32, flush func()) {
	if age < 0 || age >= shoutRippleLife {
		return
	}
	mesh.storage()
	for _, tile := range b.tiles[:b.n] {
		if shoutTileWeight(age, tile.delay) < .012 {
			continue
		}
		if mesh.count+9*tile.n > fractureVerts {
			flush()
			mesh.count = 0
		}
		tile.write(mesh, age)
	}
}
func (r *Renderer) drawShoutGround(s p.Snapshot, a p.Area) {
	age := shoutAge(s, a)
	if age < 0 || age >= shoutRippleLife || a.Radius <= 0 {
		return
	}
	plan := r.shoutGround.plan(a, r.dungeon, s, r.mode)
	mesh := &r.fracture
	mesh.count = 0
	flush := func() { mesh.drawMesh(r) }
	plan.emit(mesh, age, flush)
	flush()
	mesh.count = 0
}
