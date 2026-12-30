package render

import (
	"math"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func shoutFixture() (*dungeon.Dungeon, p.Area, p.Snapshot) {
	room := &dungeon.Room{ID: "stomp", Role: dungeon.RoleStart, Visited: true, Bounds: dungeon.Rect{Min: p.Vec2{X: -10, Y: -10}, Max: p.Vec2{X: 10, Y: 10}}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{room}}
	a := p.Area{Skill: p.Shout, Owner: 1, CastTick: 100, Center: p.Vec2{}, Direction: p.Vec2{Y: 1}, Radius: 6, Until: float32(100)/p.TickRate + .55}
	s := p.Snapshot{Tick: 100, Areas: []p.Area{a}, Rooms: []p.RoomState{{ID: room.ID, State: dungeon.RoomActive, Visited: true}}}
	return d, a, s
}

func TestShoutGroundPhysicalClockAndTopology46e(t *testing.T) {
	d, a, s := shoutFixture()
	var cache shoutRippleFX
	var mesh kingFractureFX
	var light skillLightBatch
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		plan := cache.plan(a, d, s, mode)
		if plan.n < 70 || plan.n > shoutTileLimit {
			t.Fatal("wrong complete physical tile field", mode, plan.n)
		}
		if mode == ModeStylized {
			// Fully interior tiles exactly match authored flagstones, not
			// a second random floor floating over the original paving.
			matched := 0
			eachCryptFlagstone(d.Room("stomp").Bounds, 0, func(tile cryptFlagstone) {
				at := p.Vec2{X: tile.center.X, Y: tile.center.Z}
				if at.Length() > 3.5 {
					return
				}
				for _, q := range plan.tiles[:plan.n] {
					if q.center != at {
						continue
					}
					matched++
					if q.tint != tile.tint || q.n != 8 || q.base != tile.center.Y {
						t.Fatal("changed authored stone", q, tile)
					}
					for i, corner := range q.corners {
						if corner.Distance(p.Vec2{X: tile.top[i].X, Y: tile.top[i].Z}) > .0001 {
							t.Fatal("offset authored floor vertices", corner, tile.top[i])
						}
					}
					break
				}
			})
			if matched < 20 {
				t.Fatal("missing exact interior authored tiles", matched)
			}
		}
		// Inspect every submitted batch, even when the real ring front
		// crosses more tiles than a single retained VBO can hold.
		var early, late, height float32
		for _, age := range []float32{-.05, 0, .065, .15, .25, .34, .45, .54, .55, .7} {
			mesh.count = 0
			total, batches := 0, 0
			var far, top float32
			flush := func() {
				if mesh.count == 0 {
					return
				}
				batches++
				total += mesh.count
				if mesh.count > fractureVerts {
					t.Fatal("ripple VBO overflow", mesh.count)
				}
				for i := 0; i < mesh.count; i++ {
					q := p.Vec2{X: mesh.xyz[3*i], Y: mesh.xyz[3*i+2]}
					if math.IsNaN(float64(q.X)) || math.IsNaN(float64(q.Y)) || math.IsNaN(float64(mesh.xyz[3*i+1])) || q.Distance(a.Center) > a.Radius+.015 {
						t.Fatal("ripple outside exact server footprint", mode, age, q)
					}
					far = max(far, q.Distance(a.Center))
					top = max(top, mesh.xyz[3*i+1])
				}
			}
			plan.emit(&mesh, &light, age, flush)
			flush()
			if (age < 0 || age >= shoutRippleLife) && total > 0 {
				t.Fatal("floor moved before/after real cast", age, total)
			}
			if age >= 0 && age < .46 && total == 0 {
				t.Fatal("no physical upward stone movement", age)
			}
			if batches > 3 || total > 11000 {
				t.Fatal("too many ground draw batches", age, total, batches)
			}
			if age == .065 {
				early = far
			}
			if age == .34 {
				late = far
			}
			height = max(height, top)
		}
		if !(early > 0 && late > early+2.2 && late >= a.Radius-.12 && height >= .25) {
			t.Fatal("ground wave did not propagate/raise actual slabs", mode, early, late, height)
		}
		mesh.storage()
		if allocs := testing.AllocsPerRun(30, func() { mesh.count = 0; plan.emit(&mesh, &light, .24, func() { mesh.count = 0 }) }); allocs != 0 {
			t.Fatal("floor wave per-frame allocations", mode, allocs)
		}
		if cache.plan(a, d, s, mode) != plan {
			t.Fatal("repeat cast plan was regenerated")
		}
	}
	before := s
	before.Tick = 102
	before.SwarmTick = 99.5
	if age := shoutAge(before, a); age >= 0 || age < -.017 {
		t.Fatal("used receipt time instead of buffered contact", age)
	}
	at := s
	at.SwarmTick = 100
	if shoutAge(at, a) != 0 {
		t.Fatal("cast frame was not exact zero")
	}
	after := s
	after.FrameOffset = .018
	if math.Abs(float64(shoutAge(after, a)-.018)) > .00001 {
		t.Fatal("raw frame offset lost", shoutAge(after, a))
	}
}

func TestShoutPreservesRegionalFloor(t *testing.T) {
	d, a, s := shoutFixture()
	room := d.Room("stomp")
	room.Role = dungeon.RoleCombat
	start := &dungeon.Room{ID: "start", Role: dungeon.RoleStart, Bounds: dungeon.Rect{Min: p.Vec2{X: -4, Y: -22}, Max: p.Vec2{X: 4, Y: -14}}}
	d.Rooms = append(d.Rooms, start)
	d.Corridors = []dungeon.Rect{{Min: p.Vec2{X: -2, Y: -14}, Max: p.Vec2{X: 2, Y: -10}}}
	d.Transitions = []dungeon.Transition{{From: start.ID, To: room.ID}}
	var cache shoutRippleFX
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		for region := dungeon.Fortress; region <= dungeon.Chapel; region++ {
			room.Region = region
			a.CastTick++
			plan := cache.plan(a, d, s, mode)
			if plan.bounds != room.Bounds || plan.stone != roomStone(region) {
				t.Fatal("wrong floor material", mode, region)
			}
			var bare, inlay, water bool
			for _, tile := range plan.tiles[:plan.n] {
				bare = bare || !tile.inlaid
				inlay = inlay || tile.inlaid
				water = water || tile.water
				if tile.inlaid {
					continue
				}
				if room.GroundAt(tile.center) != 0 {
					t.Fatal("lifted a covered tile", mode, region, tile.center)
				}
				for _, pt := range tile.corners[:tile.n] {
					if room.GroundAt(pt) != 0 {
						t.Fatal("slab corner overlaps inlay", mode, region, pt)
					}
				}
			}
			if !bare || !inlay || water != (region == dungeon.Cistern) {
				t.Fatal("wrong distribution of stone, inlays and water", mode, region, bare, inlay, water)
			}
		}
	}
}

func TestShoutPreservesPassageBlend(t *testing.T) {
	d, a, s := shoutFixture()
	from := d.Room("stomp")
	from.Region = dungeon.Cistern
	to := *from
	to.ID, to.Region = "exit", dungeon.Chapel
	to.Bounds.Min.Y, to.Bounds.Max.Y = 20, 40
	d.Rooms = append(d.Rooms, &to)
	corridor := dungeon.Rect{Min: p.Vec2{X: -2, Y: 10}, Max: p.Vec2{X: 2, Y: 20}}
	d.Corridors = []dungeon.Rect{corridor}
	d.Transitions = []dungeon.Transition{{From: from.ID, To: to.ID}}
	a.Center = corridor.Center()
	var cache shoutRippleFX
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		plan := cache.plan(a, d, s, mode)
		if plan.n == 0 || plan.bounds != corridor || plan.stone != passageStone(d, 0) || plan.stone.from == plan.stone.to {
			t.Fatal("lost passage gradient during shout", mode, plan.stone)
		}
	}
}

func TestShoutGroundClipsRoomAndFurniture46e(t *testing.T) {
	d, a, s := shoutFixture()
	room := d.Room("stomp")
	a.Center = p.Vec2{X: 8, Y: 0}
	a.Radius = 5
	d.Props = []dungeon.Prop{{Position: p.Vec2{X: 6}, Half: p.Vec2{X: .1, Y: 1.55}}}
	var cache shoutRippleFX
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		plan := cache.plan(a, d, s, mode)
		if plan.n < 20 {
			t.Fatal("clipped entire floor", mode, plan.n)
		}
		for _, tile := range plan.tiles[:plan.n] {
			for _, q := range tile.corners[:tile.n] {
				if !room.Bounds.Contains(q) || q.Distance(a.Center) > a.Radius+.016 || (q.X < 5.9 && q.Y > -.9 && q.Y < .9) {
					t.Fatal("ripple went through room edge/prop", mode, q)
				}
			}
		}
	}
}

func TestRealStunStarsAndVisibility46e(t *testing.T) {
	_, a, s := shoutFixture()
	e := p.EnemyState{ID: 5, Kind: p.Spearman, State: "stunned", Position: p.Vec2{X: 2}}
	if !enemyStunVisible(s, e) {
		t.Fatal("actual live stunned target lacks status")
	}
	s.SwarmTick = 99.5
	if enemyStunVisible(s, e) {
		t.Fatal("stars preceded stomp contact")
	}
	s.SwarmTick = 100.25
	if !enemyStunVisible(s, e) {
		t.Fatal("stars missing after contact")
	}
	for _, invalid := range []p.EnemyState{{Kind: p.Spearman, State: "move"}, {Kind: p.Spearman, State: "stunned", Dead: true}, {Kind: p.Lich, State: "stunned"}, {Kind: p.Morgrave, State: "stunned"}, {Kind: p.LichAnchor, State: "stunned"}} {
		if enemyStunVisible(s, invalid) {
			t.Fatal("false stun status", invalid.Kind)
		}
	}
	s.Areas = nil
	if !enemyStunVisible(s, e) {
		t.Fatal("stun status incorrectly tied to short floor ripple lifetime")
	}
	at := worldPosition(a.Center, 2.1)
	stars := stunStatusStars(at, 100, e.ID, 1)
	moved := stunStatusStars(at, 106, e.ID, 1)
	if stars == moved || stars != stunStatusStars(at, 100, e.ID, 1) {
		t.Fatal("orbit not animated/deterministic")
	}
	for _, star := range stars {
		q := p.Vec2{X: star.at.X, Y: star.at.Z}
		if q.Distance(a.Center) > .36 || star.at.Y < at.Y-.03 || star.at.Y > at.Y+.09 || star.size < .09 || star.size > .14 {
			t.Fatal("status star not compact above head", star)
		}
	}
	if allocs := testing.AllocsPerRun(32, func() { _ = stunStatusStars(at, 100.5, e.ID, 1) }); allocs != 0 {
		t.Fatal("status generation allocates", allocs)
	}
}
