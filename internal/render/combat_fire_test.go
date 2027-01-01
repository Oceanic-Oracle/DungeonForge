package render

import (
	"image/color"
	"os"
	"runtime"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestAvatarDashCopies(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL and the Guardian rig")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "Avatar dash")
	defer rl.CloseWindow()
	r := New()
	defer r.Close()
	r.InstallMap(1, dungeon.Standard())
	if r.flames.clock < 0 || r.stylized.cryptActors["guardian"] == nil {
		t.Fatal("missing flame shader or Guardian rig")
	}
	h := p.PlayerState{ID: 1, Class: p.Guardian, Position: p.Vec2{X: 2}, Aim: p.Vec2{X: 1}, AvatarUntil: 8, AvatarStart: 30}
	s := p.Snapshot{Tick: 90, Players: []p.PlayerState{h}, Dashes: []p.DashEffect{{EntityID: h.ID, From: p.Vec2{X: -2}, To: h.Position, StartTick: 88}}}
	r.effects.update(s)
	r.effects.fire = &r.flames
	r.stylized.effects = &r.effects
	r.UpdateCamera(s, h.ID, 1)
	r.stylized.Update(s, r.camera, r.cameraTarget, 1./60)
	rl.BeginDrawing()
	defer rl.EndDrawing()
	rl.BeginMode3D(r.camera)
	defer rl.EndMode3D()
	// The shadow pass leaves the live blade in the scene before the five copies.
	r.stylized.blade = r.effects.motion(h)
	r.drawDashEffects(s)
	if r.effects.aura.ready || len(r.flames.items) != 0 {
		t.Fatalf("copies wrote sockets or emitted %d flames", len(r.flames.items))
	}
	r.stylized.DrawPlayer(h, s.Tick)
	r.effects.aura.draw(h, frameTime(s), false, &r.flames, 1)
	if !r.effects.aura.ready || len(r.flames.items) != 9 || r.flames.items[0].palette != bladeFire {
		t.Fatalf("one sword and eight armor sockets expected, got %d", len(r.flames.items))
	}
	if loc, ok := r.stylized.locations["armorHeat"]; !ok || loc < 0 {
		t.Fatal("missing armor shader")
	}
	if r.effects.aura.roots[6].Y >= r.effects.aura.roots[4].Y || r.effects.aura.roots[4].Y >= r.effects.aura.roots[0].Y {
		t.Fatal("incorrect armor anchors", r.effects.aura.roots)
	}
	for _, q := range r.effects.aura.roots {
		if rl.Vector3Distance(q, worldPosition(h.Position, 1)) > 1.3 {
			t.Fatalf("stale socket %v", q)
		}
	}
}

func TestAvatarWindDiscontinuities(t *testing.T) {
	for _, fps := range []float32{30, 60} {
		var f skillFrame
		h := p.PlayerState{ID: 1, Class: p.Guardian, AvatarStart: 1, AvatarUntil: 15}
		s := p.Snapshot{Tick: 60, Players: []p.PlayerState{h}, Dashes: []p.DashEffect{{EntityID: 1, StartTick: 60, To: p.Vec2{X: 4}}}}
		for i := 0; i <= int(fps/15); i++ {
			s.FrameOffset = float32(i) / fps
			h.Position.X = 60 * s.FrameOffset
			s.Players = []p.PlayerState{h}
			f.update(s)
		}
		speed := f.aura.wind.X
		if speed < 4 || speed > 8 {
			t.Fatal(fps, speed)
		}
		s.Tick = 62
		s.FrameOffset = 1 / fps
		f.update(s)
		if f.aura.wind.X >= speed || f.aura.wind.X <= 0 {
			t.Fatal("did not ease to rest")
		}
		f.embers.count = 2
		s.Tick = 64
		s.Dashes = []p.DashEffect{{Teleport: true, EntityID: 1, StartTick: 63}}
		f.update(s)
		if f.embers.count != 0 || f.aura.wind.Length() != 0 {
			t.Fatal("teleport retained history")
		}
	}
}

func TestHolyTrailCornersAndDoor(t *testing.T) {
	path := []p.Vec2{{}, {X: .3}, {X: .3}, {X: .3, Y: .51}}
	door := &dungeon.Door{Closed: true, Width: 3, Position: p.Vec2{X: .8}, Inward: p.Vec2{X: 1}}
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{{Bounds: dungeon.Rect{Min: p.Vec2{X: -1, Y: -1}, Max: p.Vec2{X: 2, Y: 2}}}}, Doors: map[string]*dungeon.Door{"a": door}}
	f := firePath{path: path, radius: .9}
	var m trailMask
	m.build(d, f, make([]color.RGBA, trailSize*trailSize))
	if !m.matches(d, f) || f.sample(d, p.Vec2{X: .3, Y: .02}).R < 240 {
		t.Fatal("missing bend")
	}
	if f.sample(d, p.Vec2{X: 1.1}).R != 0 {
		t.Fatal("crossed closed door")
	}
	door.Closed = false
	if m.matches(d, f) || f.sample(d, p.Vec2{X: 1.1}).R == 0 {
		t.Fatal("stale door clipping")
	}
}

func TestBurningTrailCarrierAndFootprint(t *testing.T) {
	var b flameBatch
	e := p.EnemyState{ID: 5, Kind: p.SkeletonWarrior, Trait: p.BurningTrail}
	b.enemyFire(e, 15, bodyFireRoots(point3{}, 0))
	if len(b.items) != 3 || b.items[0].root.Y <= 1 || b.items[0].palette != hostileFire {
		t.Fatal("missing shoulder flames on a carrier without a burn debuff")
	}
	b.items = b.items[:0]
	e.Dead = true
	b.enemyFire(e, 15, bodyFireRoots(point3{}, 0))
	if len(b.items) != 0 {
		t.Fatal("dead carrier still burning")
	}
	f := firePath{path: []p.Vec2{{}, {X: 1.5}}, hostile: true, radius: .7}
	mid := f.sample(nil, p.Vec2{X: .75})
	if mid.R != 255 {
		t.Fatal("gap in active path", mid)
	}
	if mid != f.sample(nil, f.path[1]) {
		t.Fatal("uneven trail")
	}
}

func TestHolyFireCastAndWake(t *testing.T) {
	h := p.PlayerState{Class: p.Cleric, HolyFireUntil: 32}
	cast := clericCastPose(h, 20)
	if clip, _ := playerAnimation(cast); clip != "Spellcast_Shoot" || cast.AttackStateLeft != cast.AttackDuration*.5 || clericCastPose(h, 32).AttackPending {
		t.Fatal("cast timing")
	}
	var r Renderer
	r.drawProjectile(p.ProjectileState{Kind: p.FireBolt, Velocity: p.Vec2{X: 12}})
	if len(r.flames.items) != 1 {
		t.Fatal("expected one bolt")
	}
	f := r.flames.items[0]
	if f.palette != boltFire || f.wind.X >= 0 || f.wind.Y != 0 || f.wind.Z != 0 {
		t.Fatal(f)
	}
}

func TestAvatarBoundaryTeleport(t *testing.T) {
	var f skillFrame
	h := p.PlayerState{ID: 1, Class: p.Guardian, AvatarUntil: 10, Velocity: p.Vec2{X: 4}}
	s := p.Snapshot{Tick: 60, Players: []p.PlayerState{h}}
	f.update(s)
	s.Tick = 62
	f.update(s)
	f.embers.count = 2
	s.Tick = 64
	h.Position.X = .8
	s.Players = []p.PlayerState{h}
	s.Dashes = []p.DashEffect{{EntityID: h.ID, StartTick: 62, Teleport: true}}
	f.update(s)
	if f.embers.count != 0 || f.aura.wind.Length() != 0 {
		t.Fatal("boundary teleport kept old motion")
	}
	s.FrameOffset = 1. / 60
	f.update(s)
	if f.aura.wind.X <= 0 {
		t.Fatal("repeated reset")
	}
}

func TestAtlasTrailSpacing(t *testing.T) {
	d := &dungeon.Dungeon{Rooms: []*dungeon.Room{{Bounds: dungeon.Rect{Min: p.Vec2{X: -1, Y: -1}, Max: p.Vec2{X: 2, Y: 2}}}}}
	f := firePath{path: []p.Vec2{{}, {X: .3}, {X: .3}, {X: .3, Y: .51}}, radius: .9}
	var b flameBatch
	b.atlasTrail(d, f, .6)
	want := []p.Vec2{{}, {X: .24}, {X: .3, Y: .18}, {X: .3, Y: .42}}
	if len(b.items) != len(want) {
		t.Fatal(b.items)
	}
	for i, q := range want {
		v := b.items[i]
		if rl.Vector3Distance(v.root, worldPosition(q, .08)) > .0001 || v.palette != sacredFire || v.alpha != .6 {
			t.Fatal(i, v)
		}
	}
}
