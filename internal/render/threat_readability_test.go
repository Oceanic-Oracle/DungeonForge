package render

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestThreatWakeStopsAtSpawnAndColumn49B(t *testing.T) {
	d := dungeon.Standard()
	room := d.Room("warrior")
	room.Visited = true
	center := room.Bounds.Center()
	d.Props = []dungeon.Prop{{Kind: dungeon.Column, Position: center.Add(p.Vec2{X: -.84}), Radius: .36}}
	q := p.ProjectileState{Kind: p.SoulSickle, Hostile: true, Position: center, Velocity: p.Vec2{X: config.SickleSpeed}, SpawnPosition: center.Add(p.Vec2{X: -2})}
	if got := threatWakeLength(d, q, 1.05, 2); got <= .1 || got >= .48 {
		t.Fatalf("wake crossed a solid column or disappeared completely: %g", got)
	}
	d.Props = nil
	if got := threatWakeLength(d, q, 1.05, .32); got != .32 {
		t.Fatalf("wake beyond birth: %g", got)
	}
	if got := threatWakeLength(d, q, 1.05, 0); got != 0 {
		t.Fatal("invented a wake on the birth tick")
	}
	room.Visited = false
	if got := threatWakeLength(d, q, 1.05, 2); got != 0 {
		t.Fatal("wake in an undiscovered room")
	}
}

func TestSickleBanksOneCrescent49B(t *testing.T) {
	d, camera, e := lichFXFixture()
	var b kingWakeFX
	at := worldPosition(e.Position, 1.03)
	span := func(back bool) (int, float32) {
		g := newLichSpellMesh(&b, camera, d, e.RoomID, e.Position, false)
		g.sickleShape(at, .25, .73, back)
		lo, hi := float32(100), float32(-100)
		for i := 0; i < b.count; i++ {
			lo, hi = min(lo, b.xyz[3*i+1]), max(hi, b.xyz[3*i+1])
		}
		return b.count, hi - lo
	}
	n, flat := span(false)
	m, banked := span(true)
	if n == 0 || n != m || banked < flat*1.35 {
		t.Fatalf("not one distinctly banked blade: outward=%d/%g return=%d/%g", n, flat, m, banked)
	}
	q := p.ProjectileState{Kind: p.SoulSickle, Position: p.Vec2{X: 4}, Velocity: p.Vec2{X: config.SickleSpeed}, Life: config.SickleLife - 4.0/config.SickleSpeed}
	if sickleReturning(q) {
		t.Fatal("ordinary outbound flight")
	}
	q.Velocity.X = -config.SickleSpeed
	q.Life = config.SickleLife - 4.15/config.SickleSpeed
	if !sickleReturning(q) || sickleWakeTravel(q, true) != 0 {
		t.Fatal("turn without a real inbound wake")
	}
	q.Position.X = -.4
	q.Life = config.SickleLife - 12.0/config.SickleSpeed
	if !sickleReturning(q) {
		t.Fatal("moving caster crossed the original launch position")
	}
}

func TestCorpseWarningAndAllyOpacity49B(t *testing.T) {
	c := p.EnemyState{ID: 1, Kind: p.Necromancer, State: p.CorpseBlast, RoomID: "warrior", PhaseTick: 10, ImpactTick: 38, HealTargetID: 2, SwarmPoint: p.Vec2{X: 2}}
	bone := p.EnemyState{ID: 2, Kind: p.SkeletonWarrior, RoomID: c.RoomID, Dead: true, Position: c.SwarmPoint}
	s := p.Snapshot{Enemies: []p.EnemyState{c, bone, {ID: 3, Dead: true, Position: c.SwarmPoint, RoomID: c.RoomID}}, Players: []p.PlayerState{{ID: 4}, {ID: 5, Dead: true, Position: p.Vec2{X: 4}}}}
	if got, ok := corpseBlastTarget(s, c, 37.5); !ok || got.ID != bone.ID {
		t.Fatal("missed actual remains")
	}
	for _, tick := range []float64{9, 38, 45} {
		if _, ok := corpseBlastTarget(s, c, tick); ok {
			t.Fatal("warning outside actual cast", tick)
		}
	}
	s.Enemies = append(s.Enemies[:1], s.Enemies[2])
	if _, ok := corpseBlastTarget(s, c, 37.5); ok {
		t.Fatal("false warning for different remains")
	}
	var b skillLightBatch
	b.combatants(s, nil)
	near := v3(0, 1.1, 0)
	far := v3(4, 1.1, 0)
	for _, mask := range []int{lightBloom, lightSpark, lightStar, lightSeal, lightRay, lightRipple} {
		b.quad(mask, near, near, near, near, 0xffffff, 1)
		b.quad(mask, far, far, far, far, 0xffffff, 1)
		q0, q1 := b.quads[len(b.quads)-2], b.quads[len(b.quads)-1]
		want := uint8(255)
		if mask == lightBloom || mask == lightSpark {
			want = 137
		}
		if q0.tint.A != want || q1.tint.A != 255 {
			t.Fatalf("changed essential or nonlocal effects: mask=%d alpha=%d/%d", mask, q0.tint.A, q1.tint.A)
		}
	}
	if b.decorativeOpacity(v3(0, .08, 0)) != 1 {
		t.Fatal("floor seal softened")
	}
}

func TestThreatDuplicateHitPacket49B(t *testing.T) {
	var scene StylizedScene
	packet := p.Snapshot{Tick: 17, Hits: []p.HitEffect{{ID: 9, TargetID: 90, Tick: 17}}}
	for range 50 {
		scene.registerHitParticles(packet)
	}
	if scene.particleCursor != 8 || scene.ActiveParticles() != 8 {
		t.Fatalf("replayed contact: cursor=%d", scene.particleCursor)
	}
	packet.Hits[0].ID++
	scene.registerHitParticles(packet)
	if scene.particleCursor != 16 {
		t.Fatal("lost subsequent contact")
	}
}
