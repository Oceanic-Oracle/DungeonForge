package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"math"
	"testing"
	"time"
)

// The actual server applies the combo at the first whole tick at/after
// 60%. At that tick both hit and miss reach the centre of the swing;
// only a confirmed hit pauses and drops the visible Morgrave HP.
func TestMorgraveGuardianConfirmedHitAndTrueMissShareBladeClock(t *testing.T) {
	for n, step := range config.SwordChain {
		duration := float32(step.Ticks) / protocol.TickRate
		center := duration * .6
		contactTicks := uint64(math.Ceil(float64(step.Ticks)*.6 - .0001))
		for _, hit := range []bool{false, true} {
			i := view.NewInterpolator()
			f := skillFrame{}
			now := time.Now()
			const start = 100
			makeSnap := func(tick uint64) protocol.Snapshot {
				p := protocol.PlayerState{ID: 1, Class: protocol.Guardian, RoomID: "king", Aim: protocol.Vec2{Y: 1}, SwordStep: uint8(n + 1), AttackPending: true, AttackDuration: duration, AttackStateLeft: max(float32(0), duration-float32(tick-start)/protocol.TickRate)}
				e := protocol.EnemyState{ID: 99, Kind: protocol.Morgrave, RoomID: "king", HP: 900, MaxHP: 900, Position: protocol.Vec2{Y: 2}}
				s := protocol.Snapshot{Tick: tick, RunID: 1, Players: []protocol.PlayerState{p}, King: &protocol.KingState{ID: e.ID, Action: protocol.Approach, Phase: 1, Start: 1, End: 1000, Direction: protocol.Vec2{Y: -1}}, Enemies: []protocol.EnemyState{e}}
				if hit && tick >= start+contactTicks {
					s.Hits = []protocol.HitEffect{{ID: 1, TargetID: e.ID, Damage: step.Damage, Tick: start + contactTicks, Sword: &protocol.SwordContact{Owner: 1, Step: uint8(n + 1), Direction: p.Aim}}}
					s.Enemies[0].HP -= step.Damage
				}
				return s
			}
			i.Add(makeSnap(start+contactTicks-1), now)
			i.Add(makeSnap(start+contactTicks+1), now)
			for _, alpha := range []float64{0, .25, .5, .75, 1} {
				raw := i.Sample(1, now.Add(time.Duration(float64(2*(time.Second/30))*alpha)))
				s := i.KingWeaponPresentation(raw)
				s = f.prepareSwords(s)
				f.snapshot = s
				h := s.Players[0]
				shown := h.AttackDuration - h.AttackStateLeft
				if alpha < .5 {
					if shown >= center || len(s.Hits) != 0 || s.Enemies[0].HP != 900 {
						t.Fatal("blade or HP before contact", n, hit, alpha, shown, s.Hits)
					}
				} else if alpha == .5 {
					if math.Abs(float64(shown-center)) > .00001 {
						t.Fatal("visible cut missed exact server centre", n, hit, shown, center)
					}
					if hit && len(s.Hits) != 1 || !hit && len(s.Hits) != 0 {
						t.Fatal("fake/missing confirmed hit")
					}
					if hit && math.Abs(float64(combatHitAge(s, s.Hits[0]))) > .00001 {
						t.Fatal("damage clock did not match contact")
					}
				} else if hit {
					if math.Abs(float64(shown-center)) > .00001 {
						t.Fatal("confirmed hit lost contact pause", n, alpha, shown, center)
					}
				} else if shown <= center {
					t.Fatal("miss falsely paused like a hit", n, alpha, shown)
				}
			}
		}
	}
}

func TestMorgraveGuardianContactAcrossLongPacketGapAtMultipleFPS(t *testing.T) {
	step := config.SwordChain[2]
	duration := float32(step.Ticks) / protocol.TickRate
	const start = 100
	contact := uint64(start) + uint64(math.Ceil(float64(step.Ticks)*.6-.0001))
	centre := duration * .6
	snap := func(tick uint64) protocol.Snapshot {
		hero := protocol.PlayerState{ID: 1, Class: protocol.Guardian, RoomID: "king", Aim: protocol.Vec2{Y: 1}, SwordStep: 3, AttackPending: true, AttackDuration: duration, AttackStateLeft: duration - float32(tick-start)/protocol.TickRate}
		boss := protocol.EnemyState{ID: 99, Kind: protocol.Morgrave, RoomID: "king", HP: 900, MaxHP: 900}
		s := protocol.Snapshot{Tick: tick, RunID: 1, Players: []protocol.PlayerState{hero}, Enemies: []protocol.EnemyState{boss}, King: &protocol.KingState{ID: 99, Phase: 2, Action: protocol.Pounce, Pass: 3, Start: 100, End: 125}}
		if tick >= contact {
			s.Hits = []protocol.HitEffect{{ID: 1, TargetID: 99, Tick: contact, Damage: step.Damage, Sword: &protocol.SwordContact{Owner: 1, Step: 3, Direction: hero.Aim}}}
			s.Enemies[0].HP -= step.Damage
		}
		return s
	}
	for _, fps := range []float64{30, 60, 120, 144} {
		now := time.Now()
		i := view.NewInterpolator()
		f := skillFrame{}
		i.Add(snap(contact-3), now)
		i.Add(snap(contact+3), now)
		prev := float32(0)
		for frame := 0; float64(frame)/fps <= .2; frame++ {
			raw := i.Sample(1, now.Add(time.Duration(float64(frame)/fps*float64(time.Second))))
			s := i.KingWeaponPresentation(raw)
			s = f.prepareSwords(s)
			f.snapshot = s
			shown := duration - s.Players[0].AttackStateLeft
			if shown < prev-.00001 {
				t.Fatal("buffered blade rewound across skipped packet", fps, frame, shown, prev)
			}
			prev = shown
			age := s.SwarmTick - float64(contact)
			if age < -.00001 {
				if len(s.Hits) != 0 || s.Enemies[0].HP != 900 || shown >= centre {
					t.Fatal("premature displayed contact", fps, age, shown)
				}
			} else if age > .00001 && age < float64(swordThirdPause)*protocol.TickRate-.00001 {
				if len(s.Hits) != 1 || math.Abs(float64(shown-centre)) > .00001 || s.Enemies[0].HP != 900-step.Damage {
					t.Fatal("confirmed contact was not paused on matching frame", fps, age, shown)
				}
			}
		}
	}
}
