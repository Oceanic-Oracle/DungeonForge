package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSkeletonFollowThrough(t *testing.T) {
	e := p.EnemyState{ID: 8, Kind: p.SkeletonWarrior, State: "attack"}
	s := p.Snapshot{Tick: 60, Hits: []p.HitEffect{{TargetID: e.ID, Tick: 60,
		Sword: &p.SwordContact{Owner: 1, Step: 3, Direction: p.Vec2{Y: 1}}}}}
	at := func(ms int) bodyReaction {
		s.Tick, s.FrameOffset = 60+uint64(ms*30/1000), float32(ms*30%1000)/30000
		return enemyReaction(s, e)
	}
	early, middle, late := at(16), at(30), at(60)
	if early.shoulders.X <= 0 || early.head != (point3{}) || early.weapon != (point3{}) ||
		middle.head.X <= 0 || middle.weapon != (point3{}) || late.weapon.X <= 0 {
		t.Fatal("joint order", early, middle, late)
	}
	if peak := at(92); peak.head.X <= late.head.X || peak.weapon.X <= late.weapon.X || peak.shoulders.X >= late.shoulders.X {
		t.Fatal("follow-through", peak)
	}
	for ms := 93; ms <= 260; ms++ {
		a, b := at(ms-1), at(ms)
		if b.shoulders.X > a.shoulders.X || b.head.X > a.head.X || b.weapon.X > a.weapon.X {
			t.Fatal("second kick", ms, a, b)
		}
	}
	if end := at(259); end.shoulders.X > .0001 || end.head.X > .0001 || end.weapon.X > .0001 || at(260) != (bodyReaction{}) {
		t.Fatal("abrupt return", end)
	}
	e.Dead = true
	if at(70) != (bodyReaction{}) {
		t.Fatal("death retained reaction")
	}
}

func TestSkeletonOverlappingHits(t *testing.T) {
	e := p.EnemyState{ID: 8}
	a := p.HitEffect{TargetID: e.ID, ID: 11, Tick: 60, Sword: &p.SwordContact{Owner: 1, Step: 1, Direction: p.Vec2{Y: 1}}}
	b := p.HitEffect{TargetID: e.ID, ID: 12, Tick: 60, Sword: &p.SwordContact{Owner: 2, Step: 2, Direction: p.Vec2{Y: 1}}}
	s := p.Snapshot{Tick: 62}
	pose := func(hits ...p.HitEffect) bodyReaction {
		s.Hits = hits
		return enemyReaction(s, e)
	}
	want := pose(b)
	if want.shoulders.X >= 0 || pose(a, b, b) != want || pose(b, a) != want || enemyReaction(s, e) != want {
		t.Fatal("simultaneous or replayed hit stacked")
	}
	s.LightPulses = []p.LightPulse{{Tick: 62, Skill: p.Wave, Foes: []p.LightContact{{ID: e.ID, At: p.Vec2{X: 1}}}}}
	if pose(b) != want || pose().wave.X == 0 {
		t.Fatal("wave and sword combined")
	}
	b.Tick = 62
	if pose(a, b) != pose(a) {
		t.Fatal("new contact reset previous pose")
	}
	s.FrameOffset = .03
	blend := pose(a, b)
	if blend.shoulders.X >= pose(a).shoulders.X || blend.shoulders.X <= pose(b).shoulders.X || blend.weapon != pose(a).weapon {
		t.Fatal("discontinuous handoff", blend)
	}
	s.Tick++
	if pose(a, b).shoulders != pose(b).shoulders {
		t.Fatal("previous impulse accumulated")
	}
}

func TestSkeletonRigReaction(t *testing.T) {
	rig := &cryptRig{hip: 1, head: 2, chest: 3, grip: 4, shield: 5,
		legs: [2][3]int{{6, 7, 8}, {9, 10, 11}}, arms: [2][3]int{{12, 13, 14}, {15, 16, 17}}}
	r := bodyReaction{shoulders: v3(.19, -.07, .04), head: v3(.07, -.03, .02), weapon: v3(.02, -.01, .01)}
	for _, yaw := range []float32{0, 1.57, -2.4} {
		local := r.local(yaw)
		pivot := v3(.3, 1, .4)
		for i := 1; i <= 17; i++ {
			want := point3{}
			switch i {
			case 2:
				want = r.head
			case 3, 12, 15:
				want = r.shoulders
			case 4, 5, 14, 17:
				want = r.weapon
			case 13, 16:
				want = rl.Vector3Lerp(r.shoulders, r.weapon, .5)
			}
			delta := rl.Vector3Subtract(local.joint(rig, i, pivot), pivot)
			world := rl.Vector3Transform(delta, modelTransform(point3{}, v3(1, 1, 1), yaw))
			if rl.Vector3Distance(world, want) > .00001 {
				t.Fatal("joint drift", i, yaw, world, want)
			}
		}
		up := rl.Vector3RotateByQuaternion(v3(0, 1, 0), local.rotate(rig, rig.chest, rl.QuaternionIdentity()))
		if rl.Vector3DotProduct(up, v3(local.shoulders.X, 0, local.shoulders.Z)) <= 0 {
			t.Fatal("torso tilted against the strike")
		}
	}
}
