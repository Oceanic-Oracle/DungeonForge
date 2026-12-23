package render

import (
	"math"
	"reflect"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSwordContact(t *testing.T) {
	h := protocol.PlayerState{ID: 1, Class: protocol.Guardian, AttackPending: true, AttackDuration: .5, AttackStateLeft: .2, SwordStep: 1}
	s := protocol.Snapshot{Tick: 9, FrameOffset: .03}
	miss := new(swordSwing).pose(s, h)
	s.Hits = []protocol.HitEffect{{TargetID: 2, Tick: 9, Sword: &protocol.SwordContact{Owner: 1, Step: 1, Direction: protocol.Vec2{X: 1}}}}
	if miss.AttackStateLeft >= .19 || math.Abs(float64(new(swordSwing).pose(s, h).AttackStateLeft-.2)) > .0001 {
		t.Fatal("contact hold")
	}
	a, ok := swordRecoil(s, 2)
	s.Hits[0].Sword.Step = 2
	b, _ := swordRecoil(s, 2)
	if !ok || a.shoulders.Z*b.shoulders.Z >= 0 || new(swordSwing).pose(s, h).AttackStateLeft != miss.AttackStateLeft {
		t.Fatal("direction or stale contact")
	}
	s.Tick += 9
	if _, ok := swordRecoil(s, 2); ok {
		t.Fatal("persistent recoil")
	}
}

func TestSwordPauseTimeline(t *testing.T) {
	for _, fps := range []int{30, 60, 120} {
		for _, tc := range []struct {
			step        uint8
			heavy, kill bool
			pause       float32
		}{{1, false, false, .04}, {2, false, false, .04}, {3, false, false, .05}, {3, true, false, .08}, {1, true, true, .09}, {2, false, false, 0}} {
			var f skillFrame
			i := view.NewInterpolator()
			duration := int(config.SwordChain[tc.step-1].Ticks)
			release := int(math.Ceil(float64(duration) * .6))
			first := (release + 1) / 2 * 2
			holdStart := float32(first) / protocol.TickRate
			hero := protocol.PlayerState{ID: 1, Class: protocol.Guardian, SwordStep: tc.step, AttackPending: true, AttackDuration: float32(duration) / protocol.TickRate}
			ally := protocol.PlayerState{ID: 2, Class: protocol.Ranger, AttackPending: true, AttackStateLeft: .27, AttackDuration: .4}
			var prev, held float32
			for frame := 0; frame <= duration*fps/30; frame++ {
				now := time.Unix(0, 0).Add(time.Duration(frame) * time.Second / time.Duration(fps))
				tick := frame * 30 / fps
				if frame%(fps/15) == 0 {
					hero.AttackStateLeft = hero.AttackDuration - float32(tick)/30
					s := protocol.Snapshot{Tick: uint64(40 + tick), Players: []protocol.PlayerState{hero, ally}}
					if tc.pause > 0 && tick >= release {
						for j := 0; j < 3; j++ {
							s.Hits = append(s.Hits, protocol.HitEffect{Tick: uint64(40 + release), ID: protocol.EntityID(10 + j), TargetID: protocol.EntityID(20 + j), Heavy: j == 1 && tc.heavy,
								Sword: &protocol.SwordContact{Owner: hero.ID, Step: tc.step, Kill: j == 2 && tc.kill}})
						}
					}
					i.Add(s, now)
					i.Add(s, now.Add(time.Millisecond))
				}
				raw := i.Sample(1, now)
				before := raw.Players[0]
				visual := f.prepareSwords(raw)
				f.update(visual)
				if !reflect.DeepEqual(before, raw.Players[0]) || !reflect.DeepEqual(visual.Players[1], ally) || visual.Tick != raw.Tick || visual.FrameOffset != raw.FrameOffset {
					t.Fatal("snapshot or other player changed")
				}
				elapsed := float32(frame) / float32(fps)
				shown := hero.AttackDuration - visual.Players[0].AttackStateLeft
				if shown < prev-.00001 {
					t.Fatalf("%d fps %+v rollback %.4f -> %.4f", fps, tc, prev, shown)
				}
				if tc.pause == 0 || tick < first {
					if (frame > 0 && shown <= prev) || (raw.FrameOffset == 0 && math.Abs(float64(shown-elapsed)) > .00001) {
						t.Fatal("unconfirmed hold", fps, tc, elapsed, shown)
					}
				} else {
					if frame == first*fps/30 {
						held = shown
						if math.Abs(float64(held-.6*hero.AttackDuration)) > .00001 {
							t.Fatal("passed contact before confirmation", fps, tc, held)
						}
					}
					if elapsed <= holdStart+tc.pause+.00001 && shown != held || elapsed > holdStart+tc.pause+.00001 && shown <= held {
						t.Fatalf("%d fps %+v at %.4f: held %.4f got %.4f", fps, tc, elapsed, held, shown)
					}
					if math.Abs(float64(f.swords[1].resume-holdStart-tc.pause)) > .00001 {
						t.Fatal("stacked or repeated hold", fps, tc)
					}
				}
				prev = shown
			}
			if math.Abs(float64(prev-hero.AttackDuration)) > .00001 {
				t.Fatal("did not return to guard", fps, tc, prev)
			}
		}
	}
}

func TestSwordLateAndRoom(t *testing.T) {
	var f skillFrame
	h := protocol.PlayerState{ID: 1, RoomID: "a", Class: protocol.Guardian, AttackPending: true, SwordStep: 3, AttackDuration: .7, AttackStateLeft: .7 - 14.0/30}
	hit := protocol.HitEffect{ID: 7, Tick: 43, TargetID: 2, Sword: &protocol.SwordContact{Owner: 1, Step: 3, Direction: protocol.Vec2{Y: 1}}}
	s := protocol.Snapshot{Tick: 44, FrameOffset: .025, Players: []protocol.PlayerState{h}}
	before := f.prepareSwords(s).Players[0]
	s.Tick, s.FrameOffset = 46, 0
	s.Players[0].AttackStateLeft = .7 - 16.0/30
	s.Hits = []protocol.HitEffect{hit}
	late := f.prepareSwords(s)
	if late.Players[0].AttackStateLeft != before.AttackStateLeft || f.swords[1].resume == 0 {
		t.Fatal("rewound or skipped late contact")
	}
	s.FrameOffset = .06
	resumed := f.prepareSwords(s)
	if resumed.Players[0].AttackStateLeft >= before.AttackStateLeft || !reflect.DeepEqual(resumed, f.prepareSwords(s)) {
		t.Fatal("replayed contact")
	}
	f.swords[1].trail.count = 3
	s.Tick, s.FrameOffset = 48, 0
	s.Players[0].RoomID = "b"
	s.Players[0].AttackStateLeft = .1
	s.Hits = append(s.Hits, protocol.HitEffect{ID: 8, Tick: 48})
	v := f.prepareSwords(s)
	if len(v.Hits) != 1 || v.Hits[0].ID != 8 || len(s.Hits) != 2 || f.swords[1].resume != 0 || f.swords[1].trail.count != 0 {
		t.Fatal("room retained contact or lost unrelated hit")
	}
	if _, ok := swordRecoil(v, 2); ok {
		t.Fatal("stale kick")
	}
	f.update(v)
	s.Training.Epoch++
	s.Tick = 44
	s.Players[0].AttackStateLeft = .7 - 14.0/30
	reset := f.prepareSwords(s)
	if len(reset.Hits) != 2 || f.swords[1].resume == 0 {
		t.Fatal("previous room filtered the new session")
	}
}

func TestSwordOldContactDuringRecovery(t *testing.T) {
	h := protocol.PlayerState{ID: 1, Class: protocol.Guardian, SwordStep: 1, AttackPending: true, AttackDuration: .5, AttackStateLeft: 1.0 / 30}
	s := protocol.Snapshot{Tick: 44, FrameOffset: .01, Players: []protocol.PlayerState{h}, Hits: []protocol.HitEffect{{
		ID: 1, Tick: 39, TargetID: 2, Sword: &protocol.SwordContact{Owner: 1, Step: 1, Kill: true},
	}}}
	var f skillFrame
	v := f.prepareSwords(s)
	if v.Players[0].AttackStateLeft >= h.AttackStateLeft || f.swords[1].resume != 0 {
		t.Fatal("late kill interrupted recovery")
	}
	s.Tick = 46
	s.Players[0].AttackStateLeft = .5 - 1.0/30
	f.prepareSwords(s)
	s.Tick = 54
	s.Players[0].AttackStateLeft = .2
	f.prepareSwords(s)
	if f.swords[1].resume != 0 {
		t.Fatal("reused previous contact")
	}
}

func TestSwordSurfaceAndArc(t *testing.T) {
	for step := uint8(1); step <= 3; step++ {
		for _, yaw := range []float32{0, math.Pi / 2, -1.7} {
			tip := func(at float32) point3 {
				hand, axis, _ := swordArc(step, at).voxelSwordPose(yaw)
				return rl.Vector3Add(hand, rl.Vector3Scale(axis, 1.25))
			}
			sweep := rl.Vector3Normalize(rl.Vector3Subtract(tip(.61), tip(.59)))
			aim := protocol.Vec2{X: float32(math.Sin(float64(yaw))), Y: float32(math.Cos(float64(yaw)))}
			hit := protocol.HitEffect{ID: 8, Tick: 44, TargetID: 2, Sword: &protocol.SwordContact{Owner: 1, Step: step, Direction: aim}}
			s := protocol.Snapshot{Tick: 44, Hits: []protocol.HitEffect{hit}, Enemies: []protocol.EnemyState{{ID: 2, Kind: protocol.SkeletonWarrior, Dead: true}}}
			impact := impactAt(s, hit)
			s.FrameOffset = .05
			reaction, ok := swordRecoil(s, 2)
			kick := reaction.shoulders
			if !ok || !impact.metal || rl.Vector3DotProduct(sweep, impact.tangent) < .9 || rl.Vector3DotProduct(sweep, rl.Vector3Normalize(kick)) < .65 || step == 3 && kick.Y != 0 {
				t.Fatal("wrong arc", step, yaw, sweep, kick)
			}
			s.Enemies[0].Kind = protocol.SkeletonArcher
			if impactAt(s, hit).metal {
				t.Fatal("bone sparks")
			}
			hit.Low = true
			if impactAt(s, hit).origin.Y > .4 {
				t.Fatal("low target")
			}
			var scene StylizedScene
			scene.registerHitParticles(s)
			scene.registerHitParticles(s)
			if scene.ActiveParticles() != 0 {
				t.Fatal("second burst in 3D")
			}
		}
	}
}
