package render

import (
	"math"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestLichHandVFX46d(t *testing.T) {
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	h := &p.LichHandState{Origin: p.Vec2{X: -4}, Target: p.Vec2{X: 4}, Start: 100, Release: 100 + config.LichGraspWindup, Finish: 100 + config.LichGraspWindup + config.LichGraspTravel, End: 100 + config.LichGraspWindup + config.LichGraspTravel + config.LichGraspFade}
	for _, tick := range []float64{99.9, float64(h.Start), float64(h.Start) + float64(h.Release-h.Start)*.43, float64(h.Release) - .05, float64(h.Release), float64(h.Release) + float64(h.Finish-h.Release)*.48, float64(h.Finish), float64(h.Finish) + 3.5, float64(h.End)} {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		f, visible := lichHandPose(h, tick)
		g.graspHand(h, tick)
		exists := tick >= float64(h.Start) && tick < float64(h.End)
		active := tick >= float64(h.Release) && tick <= float64(h.Finish)
		if exists != visible || visible != (b.count > 0) || visible && f.active != active {
			t.Fatal("wrong hand lifecycle", tick, visible, b.count, f.active)
		}
		if !visible {
			continue
		}
		if f.center.Distance(config.LichHandPosition(h, tick)) > .00001 {
			t.Fatal("rendered hand center left actual attack path", tick, f.center)
		}
		if b.count > kingWakeVertices || g.batches != 0 || b.count < 500 {
			t.Fatal("hand vertex budget or missing articulated bones", tick, b.count, g.batches)
		}
		lichCheckVertices(t, &b, d.Room(boss.RoomID).Bounds)
		if active {
			for i := 0; i < b.count; i++ {
				q := p.Vec2{X: b.xyz[3*i], Y: b.xyz[3*i+2]}
				// Bone surfaces, not the transparent tattered wrist wisps.
				if b.rgba[4*i+3] > 175 && q.Distance(f.center) > config.LichGraspRadius+.04 {
					t.Fatal("physical hand extended outside real contact footprint", tick, q, f.center)
				}
			}
		}
	}
	load, _ := lichHandPose(h, 107)
	release, _ := lichHandPose(h, float64(h.Release))
	finish, _ := lichHandPose(h, float64(h.Finish))
	if !(load.curl > release.curl+.4 && release.spread > finish.spread+.35 && finish.curl > release.curl+.7) {
		t.Fatal("hand did not open, launch, then visibly curl", load, release, finish)
	}
	if a := testing.AllocsPerRun(25, func() {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.graspHand(h, float64(h.Release)+float64(h.Finish-h.Release)*.53)
	}); a != 0 {
		t.Fatal("giant hand per-frame allocations", a)
	}
}

func TestLichThreadVFX46d(t *testing.T) {
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	anchor := p.EnemyState{ID: 124, Kind: p.LichAnchor, RoomID: boss.RoomID, Position: p.Vec2{X: 6, Y: boss.Position.Y}, HP: config.LichAnchorHP}
	thread := &p.LichThreadState{Anchor: anchor.ID, Position: anchor.Position, Start: 100, Active: 100 + config.LichThreadWindup, End: 100 + config.LichThreadWindup + config.LichThreadTravel}
	k := p.LichState{ID: boss.ID, Phase: 2, Action: p.LichThread, Start: 100, End: thread.End, Thread: thread}
	s := p.Snapshot{Tick: 110, Lich: &k, Enemies: []p.EnemyState{boss, anchor}}
	core := worldPosition(boss.Position, 1.3)
	for _, tick := range []float64{99.9, 110, 123.99, 124, 145.5, 193.9, 194} {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.soulThread(s, boss, core, tick)
		exists := tick >= float64(thread.Start) && tick < float64(thread.End)
		active := tick >= float64(thread.Active) && tick < float64(thread.End)
		if exists != (b.count > 0) {
			t.Fatal("thread visible outside true state", tick, b.count)
		}
		if !exists {
			continue
		}
		var strength uint8
		minX, maxX := float32(100), float32(-100)
		for i := 0; i < b.count; i++ {
			strength = max(strength, b.rgba[4*i+3])
			minX = min(minX, b.xyz[3*i])
			maxX = max(maxX, b.xyz[3*i])
			if math.Abs(float64(b.xyz[3*i+2]-boss.Position.Y)) > config.LichThreadHalfWidth+.03 {
				t.Fatal("thread escaped actual cable width", tick, i, b.xyz[3*i+2], boss.Position.Y)
			}
		}
		if minX > boss.Position.X+.02 || maxX < anchor.Position.X-.02 {
			t.Fatal("thread does not connect actual anchor and mage", minX, maxX)
		}
		if active && strength < 215 || !active && strength > 140 {
			t.Fatal("dim warning and live damaging thread indistinguishable", tick, strength)
		}
	}
	// Thread follows the actual moving lich endpoint, not stale cast Aim.
	boss.Position = p.Vec2{X: 2, Y: 4}
	core = worldPosition(boss.Position, 1.42)
	s.Enemies[0] = boss
	g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.soulThread(s, boss, core, 140)
	var maxY float32 = -100
	for i := 0; i < b.count; i++ {
		maxY = max(maxY, b.xyz[3*i+2])
	}
	if maxY < boss.Position.Y-.02 {
		t.Fatal("thread did not move with lich", maxY)
	}
	// Destroyed/missing/stale/foreign anchors cancel exactly.
	for _, e := range []p.EnemyState{{Kind: p.LichAnchor, ID: anchor.ID, RoomID: boss.RoomID, Position: anchor.Position, Dead: true}, {Kind: p.LichCrystal, ID: anchor.ID, RoomID: boss.RoomID, Position: anchor.Position}, {Kind: p.LichAnchor, ID: 999, RoomID: boss.RoomID, Position: anchor.Position}, {Kind: p.LichAnchor, ID: anchor.ID, RoomID: "elsewhere", Position: anchor.Position}, {Kind: p.LichAnchor, ID: anchor.ID, RoomID: boss.RoomID, Position: p.Vec2{X: 100}}} {
		s.Enemies[1] = e
		g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.soulThread(s, boss, core, 140)
		if b.count > 0 {
			t.Fatal("rendered ghost thread from a non-existent anchor", e)
		}
	}
	s.Enemies[1] = anchor
	d.Props = []dungeon.Prop{{Position: anchor.Position.Add(boss.Position).Mul(.5), Radius: .45}}
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.soulThread(s, boss, core, 140)
	if b.count != 0 {
		t.Fatal("thread visual ran through a blocked stone path")
	}
	d.Props = nil
	if a := testing.AllocsPerRun(25, func() {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.soulThread(s, boss, core, 140.5)
	}); a != 0 {
		t.Fatal("thread per-frame heap allocations", a)
	}
}

func TestLichAnchorMeshAndQuietGlide46d(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		mesh := carveLichAnchor(voxel)
		var top, rad float32
		for _, part := range mesh {
			n := len(part.vertices) / 3
			if n < 60 || n > 3000 || len(part.paint) != n*4 || len(part.normals) != n*3 {
				t.Fatal("invalid cached anchor mesh", voxel, n)
			}
			for i := 0; i < n; i++ {
				q := p.Vec2{X: part.vertices[3*i], Y: part.vertices[3*i+2]}
				rad = max(rad, q.Length())
				top = max(top, part.vertices[3*i+1])
			}
		}
		if rad > config.LichAnchorRadius+.05 || rad < .45 || top < 1.46 || top > 1.64 {
			t.Fatal("anchor geometry did not match actual collider/bar", voxel, rad, top)
		}
	}
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	k := p.LichState{ID: boss.ID, Action: p.LichGlide, Start: 50, End: 82, Phase: 3}
	s := p.Snapshot{Tick: 63, Lich: &k, Enemies: []p.EnemyState{boss}}
	for _, action := range []p.LichAction{p.LichGlide, p.LichIdle} {
		k.Action = action
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.casts(s, boss, lichNow(s))
		if b.count != 0 {
			t.Fatal("fake cast sparkle during ordinary locomotion", action, b.count)
		}
	}
}

func TestLichAllRealHandsAndPrisonLock46e(t *testing.T) {
	d, camera, boss := lichFXFixture()
	var b kingWakeFX
	hands := []p.LichHandState{}
	for _, y := range []float32{0, -config.LichGraspLaneSpacing, config.LichGraspLaneSpacing} {
		hands = append(hands, p.LichHandState{Origin: p.Vec2{X: -4, Y: y}, Target: p.Vec2{X: 4, Y: y}, Start: 100, Release: 100 + config.LichGraspWindup, Finish: 100 + config.LichGraspWindup + config.LichGraspTravel, End: 100 + config.LichGraspWindup + config.LichGraspTravel + config.LichGraspFade})
	}
	now := float64(hands[0].Release) + float64(config.LichGraspTravel)*.44
	k := p.LichState{ID: boss.ID, Hand: &hands[0], Hands: hands}
	wanted := 0
	for i, h := range hands {
		g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
		g.graspHand(&h, now)
		wanted += lichMeshCount(g)
		f, ok := lichHandPose(&h, now)
		if !ok || f.center.Distance(config.LichHandPosition(&hands[i], now)) > .00001 {
			t.Fatal("wrong actual parallel hand trajectory", i, f)
		}
	}
	g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.graspHands(&k, now)
	if total := lichMeshCount(g); total != wanted || g.batches+1 > 3 {
		t.Fatal("primary duplicated or actual flank missing", total, wanted, g.batches)
	}
	if a := testing.AllocsPerRun(30, func() { g := newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false); g.graspHands(&k, now) }); a != 0 {
		t.Fatal("multi-hand rendering allocates", a)
	}
	k.Hands = nil
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.graspHands(&k, now)
	if n := lichMeshCount(g); n == 0 || n >= wanted {
		t.Fatal("wrong compatible single hand fallback", n, wanted)
	}
	k.Hands = hands
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.graspHands(&k, float64(hands[0].End))
	if lichMeshCount(g) > 0 {
		t.Fatal("expired hand array lingered")
	}

	z := p.LichZone{Kind: p.LichPrisonCast, Position: p.Vec2{X: -4, Y: 1}, Radius: config.LichPrisonRadius, Start: 160, Impact: 190, End: 190 + config.LichCastEcho}
	lock := z.Impact - config.LichPrisonLockAhead
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, 170, lock)
	tracking := lichMeshCount(g)
	var trackHeight float32
	for i := 0; i < b.count; i++ {
		trackHeight = max(trackHeight, b.xyz[3*i+1])
	}
	z.Position = p.Vec2{X: 4, Y: 1}
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, 185, lock)
	var height, minX float32 = 0, 100
	for i := 0; i < b.count; i++ {
		height = max(height, b.xyz[3*i+1])
		minX = min(minX, b.xyz[3*i])
	}
	if tracking == 0 || lichMeshCount(g) <= tracking || height < trackHeight+.45 || minX < 2.0 {
		t.Fatal("tracking vs locked cage apparition not distinct or stale target", tracking, lichMeshCount(g), height, trackHeight, minX)
	}
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, 191, lock)
	for i := 0; i < b.count; i++ {
		if b.xyz[3*i+1] > .62 {
			t.Fatal("duplicate phantom cage above actual breakable model", b.xyz[3*i+1])
		}
	}
	g = newLichSpellMesh(&b, camera, d, boss.RoomID, boss.Position, false)
	g.zone(z, 197, lock)
	if lichMeshCount(g) != 0 {
		t.Fatal("old phantom prison kept drawing after actual contact")
	}
}
