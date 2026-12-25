package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestMorgraveWeaponPresentationUsesLockedAttackWindow(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	id := protocol.EntityID(99)
	king := &protocol.KingState{ID: id, Phase: 1, Action: protocol.Approach, Start: 1, End: 150}
	enemy := protocol.EnemyState{ID: id, Kind: protocol.Morgrave, RoomID: "king", HP: 900, MaxHP: 900}
	idle := protocol.PlayerState{ID: 1, Class: protocol.Guardian, RoomID: "king", Aim: protocol.Vec2{X: 1}}
	attack := idle
	attack.Aim = protocol.Vec2{Y: 1}
	attack.AttackPending = true
	attack.SwordStep = 2
	attack.AttackDuration = float32(config.SwordChain[1].Ticks) / protocol.TickRate
	attack.AttackStateLeft = attack.AttackDuration - 1./protocol.TickRate
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, King: king, Enemies: []protocol.EnemyState{enemy}, Players: []protocol.PlayerState{idle}}, now)
	i.Add(protocol.Snapshot{Tick: 102, RunID: 1, King: king, Enemies: []protocol.EnemyState{enemy}, Players: []protocol.PlayerState{attack}}, now)
	for _, alpha := range []float64{0, .25, .49, .5, .75, 1} {
		raw := i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha)))
		s := i.KingWeaponPresentation(raw)
		got := s.Players[0]
		if raw.Players[0].AttackPending != true {
			t.Fatal("changed input attack state")
		}
		if raw.SwarmTick < 101 {
			if got.AttackPending {
				t.Fatal("visual sword began before server contact window", alpha, got)
			}
		} else {
			if !got.AttackPending || got.Aim != attack.Aim || got.SwordStep != 2 {
				t.Fatal("visible sword on wrong aim/window", alpha, got)
			}
		}
	}
	// A boss stun can cancel an in-progress attack between packets.
	attack.AttackStateLeft = attack.AttackDuration - 7./protocol.TickRate
	i.Add(protocol.Snapshot{Tick: 108, RunID: 1, King: king, Enemies: []protocol.EnemyState{enemy}, Players: []protocol.PlayerState{attack}}, now)
	cancel := attack
	cancel.AttackPending = false
	cancel.Conditions = &protocol.Conditions{}
	cancel.Conditions[protocol.Stun] = protocol.ConditionTimer{Source: id, Start: 109, End: 120}
	i.Add(protocol.Snapshot{Tick: 110, RunID: 1, King: king, Enemies: []protocol.EnemyState{enemy}, Players: []protocol.PlayerState{cancel}}, now)
	for _, alpha := range []float64{.1, .4, .5, .75, 1} {
		raw := i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha)))
		s := i.KingWeaponPresentation(raw)
		if s.Players[0].AttackPending != (raw.SwarmTick < 109) {
			t.Fatal("attack stopped before/after rendered stun", alpha, s.Players[0])
		}
		if raw.Players[0].AttackPending {
			t.Fatal("visual method resumed input attack")
		}
	}
}
func TestMorgraveProjectileFractionalHitAndHPNoDoubleRollback(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	id := protocol.EntityID(99)
	k := &protocol.KingState{ID: id, Phase: 2, Action: protocol.Pounce, Pass: 2, Start: 90, End: 115, Direction: protocol.Vec2{X: 1}}
	e := protocol.EnemyState{ID: id, Kind: protocol.Morgrave, RoomID: "king", HP: 900, MaxHP: 900}
	h := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 100, MaxHP: 100}}
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, King: k, Enemies: []protocol.EnemyState{e}, Players: []protocol.PlayerState{h}}, now)
	e.HP = 885
	h.Resources.HP = 88
	hit := protocol.HitEffect{ID: 2, TargetID: id, Tick: 102, BossLead: .75, Damage: 15}
	incoming := protocol.HitEffect{ID: 1, TargetID: 1, Tick: 101, Boss: true, BossLead: .25, Damage: 12}
	i.Add(protocol.Snapshot{Tick: 102, RunID: 1, King: k, Enemies: []protocol.EnemyState{e}, Players: []protocol.PlayerState{h}, Hits: []protocol.HitEffect{incoming, hit}}, now)
	for _, alpha := range []float64{0, .35, .4, .5, .6, .625, .75, 1} {
		s := i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha)))
		visual := i.KingWeaponPresentation(s)
		wantBoss, wantHero := float32(900), float32(100)
		count := 0
		if s.SwarmTick >= 101.25 {
			wantBoss = 885
			count++
		}
		if s.SwarmTick >= 100.75 {
			wantHero = 88
			count++
		}
		if visual.Enemies[0].HP != wantBoss || visual.Players[0].Resources.HP != wantHero || len(visual.Hits) != count {
			t.Fatal("incorrect fractional HP/hit presentation", alpha, s.SwarmTick, visual.Enemies[0].HP, visual.Players[0].Resources.HP, visual.Hits)
		}
		if s.Enemies[0].HP != 885 || i.Latest().Players[0].Resources.HP != 88 {
			t.Fatal("presentation altered live server data")
		}
	}
}
