package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestLich46cRelockedSalvos(t *testing.T) {
	for phase := 1; phase <= 3; phase++ {
		w := lichFixture(t, phase, p.Guardian)
		l, h := w.lich, w.Players[1]
		o := l.boss.Position
		h.Position = o.Add(p.Vec2{X: 6})
		h.InvulnerableUntil = w.Time + 60 // isolate action and contact cadence
		h.Velocity = p.Vec2{Y: config.PlayerSpeed}
		requireLichCast(t, w, p.LichVolley)
		if lead := l.Target.Sub(h.Position); lead.Y <= 0 || lead.Length() > config.LichVolleyLeadMax+.001 {
			t.Fatal("aim ignored or overpredicted visible motion", lead)
		}
		var previous p.Vec2
		for wave := 0; wave < phase; wave++ {
			start, end, locked, aim := l.Start, l.End, l.Target, l.Direction
			wantCue := uint64(config.LichVolleyTicks)
			if wave > 0 {
				wantCue = config.LichVolleyFollowTicks
			}
			if l.Action != p.LichVolley || end-start != config.LichTempo(phase, wantCue) || (wave > 0 && aim.Distance(previous) < .02) {
				t.Fatal("missing new readably locked wave", phase, wave, l)
			}
			previous = aim
			// Run in a different direction during the windup: no homing.
			h.Input.Move = p.Vec2{Y: 1}
			h.InputAge = 0
			kingSteps(w, int(end-w.Tick)-1)
			if l.Direction != aim || l.Target != locked {
				t.Fatal("aim changed after commitment")
			}
			for _, shot := range w.Projectiles {
				if shot.lichVolley == start {
					t.Fatal("shot released before authoritative contact")
				}
			}
			kingSteps(w, 1)
			seen := map[int]bool{}
			for _, shot := range w.Projectiles {
				if shot.Kind != p.LichBolt || shot.lichVolley != start {
					continue
				}
				for i := 0; i < config.LichVolleyCount; i++ {
					dir := combat.Rotate(aim, float32(i-config.LichVolleyCount/2)*config.LichVolleySpread)
					if dir.Distance(shot.Velocity.Normalize()) < .001 {
						seen[i] = true
					}
				}
			}
			if len(seen) != config.LichVolleyCount || l.Contact != end || l.Action != p.LichRecover || l.LastAction != p.LichVolley {
				t.Fatal("bad five-ray fan, release tick or recovery", phase, wave, seen, l)
			}
			if wave+1 < phase {
				if l.End-l.Start != config.LichVolleyBurstRecover(phase) {
					t.Fatal("not a rapid repeat attack")
				}
				// Move across the field while recovering, visibly changing
				// target direction before the next independently locked cue.
				h.Position = o.Add(p.Vec2{X: -4 - 3*float32(wave), Y: 2 + 3*float32(wave)})
				h.Input.Move = p.Vec2{X: -1}
				h.InputAge = 0
				lichUntilEnd(w)
			} else if l.End-l.Start != config.LichTempo(phase, config.LichVolleyRecover) || l.volleyLeft != 0 {
				t.Fatal("endless burst or missing final response window")
			}
		}
	}
}

func TestLich46cPartySalvoTargetAndDedupe(t *testing.T) {
	w := lichFixture(t, 2, p.Guardian, p.Ranger)
	l, a, b := w.lich, w.Players[1], w.Players[2]
	o := l.boss.Position
	a.Position = o.Add(p.Vec2{X: 5})
	b.Position = o.Add(combat.Rotate(p.Vec2{X: 5}, config.LichVolleySpread*2))
	l.boss.Threat[a.ID] = 100
	requireLichCast(t, w, p.LichVolley)
	if l.target != a {
		t.Fatal("bad initial target")
	}
	first := l.Start
	lichUntilEnd(w)
	hpA, hpB := a.Resources.HP, b.Resources.HP
	// At five metres the shots contact before or shortly after the next lock.
	lichUntilEnd(w)
	if l.Action != p.LichVolley || l.target != b || l.Start <= first {
		t.Fatal("second party salvo did not choose another live hero")
	}
	kingSteps(w, 3)
	checkValue(t, hpA-a.Resources.HP, config.LichVolleyDamage)
	checkValue(t, hpB-b.Resources.HP, config.LichVolleyDamage)
	if len(l.volleys[first]) != 2 {
		t.Fatal("party contact deduplication missing")
	}
	// Killing or crossing a phase before the second release cancels the
	// unlaunched salvo, without resurrecting its state via nextCast.
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichThird, a.ID)
	if l.Phase != 3 || l.Action != p.LichCollapse || l.volleyLeft != 0 || l.PhaseStart != w.Tick {
		t.Fatal("phase transition left stale barrage queued")
	}
}

func TestLich46cReapTravelAndBounds(t *testing.T) {
	w := lichFixture(t, 3, p.Guardian, p.Ranger, p.Cleric)
	l, a, b, c := w.lich, w.Players[1], w.Players[2], w.Players[3]
	o := l.boss.Position
	a.Position = o.Add(p.Vec2{X: 2})
	b.Position = o.Add(p.Vec2{Y: 7})
	// A near-maximum diagonal corner lies beyond the travelling blade.
	c.Position = o.Add(p.Vec2{X: 8, Y: 8})
	if !w.Dungeon.CanOccupy(c.Position, config.PlayerRadius) {
		t.Fatal("fixture not open")
	}
	hpA, hpB, hpC := a.Resources.HP, b.Resources.HP, c.Resources.HP
	bossHP := l.boss.HP
	requireLichCast(t, w, p.LichReap)
	if l.End-l.Start != config.LichReapTicks || len(l.zones) != 1 || l.zones[0].Radius != config.LichReapRadius || l.zones[0].Position != o {
		t.Fatal("missing real committed wave cue")
	}
	launch := l.End
	lichUntilEnd(w)
	if hpA != a.Resources.HP || hpB != b.Resources.HP || hpC != c.Resources.HP {
		t.Fatal("launch damaged full radius instantly")
	}
	if l.Contact != launch || l.zones[0].End != launch+config.LichReapWaveTicks+config.LichReapWaveFade {
		t.Fatal("bad launch/state persistence")
	}
	expected := func(distance float32) uint64 {
		return launch + uint64(math.Ceil(float64((distance-config.PlayerRadius-config.LichReapWaveHalfWidth)*config.LichReapWaveTicks/config.LichReapRadius)))
	}
	closeTick, farTick := expected(2), expected(7)
	for w.Tick < closeTick-1 {
		kingSteps(w, 1)
	}
	if hpA != a.Resources.HP || hpB != b.Resources.HP {
		t.Fatal("early wave contact")
	}
	kingSteps(w, 1)
	checkValue(t, hpA-a.Resources.HP, config.LichReapDamage)
	if hpB != b.Resources.HP {
		t.Fatal("far hero hit by near front")
	}
	var hit *p.HitEffect
	for i := range w.HitEffects {
		if w.HitEffects[i].TargetID == a.ID {
			hit = &w.HitEffects[i]
		}
	}
	if hit == nil || !hit.Boss || hit.Tick != closeTick || hit.BossLead <= 0 || hit.BossLead > 1 || hit.Position != a.Position {
		t.Fatal("contact not synchronized to moving blade", hit)
	}
	// No double hit even if this player moves to meet a later front.
	a.Position = o.Add(p.Vec2{X: 6})
	kingSteps(w, int(farTick-w.Tick)-1)
	if hpB != b.Resources.HP || hpA-a.Resources.HP != config.LichReapDamage {
		t.Fatal("far hit early or near hero re-hit")
	}
	kingSteps(w, 1)
	checkValue(t, hpB-b.Resources.HP, config.LichReapDamage)
	if l.Action == p.LichRecover && l.LastAction == p.LichReap {
		t.Fatal("wave failed to persist beyond recovery")
	}
	checkValue(t, l.boss.HP-bossHP, 2*config.LichReapHeal)
	// Isolate the wave's terminal visual echo from the next new cast.
	l.cancelCue()
	l.set(p.LichIdle, w.Tick, 50, l.boss.Position, nil)
	kingSteps(w, int(launch+config.LichReapWaveTicks+1-w.Tick))
	c.Position = o.Add(p.Vec2{X: -9.5}) // entering residual echo is safe
	kingSteps(w, config.LichReapWaveFade)
	if hpC != c.Resources.HP || hpA-a.Resources.HP != config.LichReapDamage || hpB-b.Resources.HP != config.LichReapDamage || len(l.zones) != 0 {
		t.Fatal("residual visual or repeated wave damage", a.Resources.HP, b.Resources.HP, c.Resources.HP, hpA, hpB, hpC, l.zones)
	}
}

func TestLich46cReapSweptMotionAndWall(t *testing.T) {
	all := func(float32) bool { return true }
	// Relative motion must use simultaneous time, not the union of all
	// player locations and all radii. These paths differ even at high velocity.
	if _, ok := reapSweep(p.Vec2{X: 2}, p.Vec2{X: 3}, 1, 2, .4, all); ok {
		t.Fatal("parallel outrunning path incorrectly hit")
	}
	if f, ok := reapSweep(p.Vec2{X: 2.4}, p.Vec2{X: 1.4}, 1, 2, .4, all); !ok || math.Abs(float64(f-.5)) > .002 {
		t.Fatal("missed exact crossing between endpoints", f, ok)
	}
	if _, ok := reapSweep(p.Vec2{X: -.8}, p.Vec2{X: .8}, 0, .1, .2, all); !ok {
		t.Fatal("missed fast crossing of small shell")
	}
	if _, ok := reapSweep(p.Vec2{X: 2.4}, p.Vec2{X: 1.4}, 1, 2, .4, func(float32) bool { return false }); ok {
		t.Fatal("occluded geometry hit")
	}
	w := lichFixture(t, 3, p.Guardian, p.Ranger)
	l, a, b := w.lich, w.Players[1], w.Players[2]
	o := l.boss.Position
	a.Position, b.Position = o.Add(p.Vec2{X: 6}), o.Add(p.Vec2{Y: 6})
	// A very thin rotated prop must still cut the wave exactly as VFX.
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: 3.04}), Half: p.Vec2{X: .008, Y: 1}, Yaw: .6})
	hpA, hpB := a.Resources.HP, b.Resources.HP
	requireLichCast(t, w, p.LichReap)
	lichUntilEnd(w)
	l.set(p.LichIdle, w.Tick, 60, l.boss.Position, nil)
	kingSteps(w, config.LichReapWaveTicks+config.LichReapWaveFade)
	if a.Resources.HP != hpA || hpB-b.Resources.HP != config.LichReapDamage {
		t.Fatal("wall-clipped blade mismatch", a.Resources.HP, b.Resources.HP)
	}
}

func TestLich46cBoltRelativeContact(t *testing.T) {
	for _, tc := range []struct {
		name          string
		shot, a, b    p.Vec2
		wall, wantHit bool
	}{
		// The hero moves only .17m (one ordinary movement step). At the
		// after-step position the shot would miss entirely, while the actual
		// earlier same-time crossing intersects the hero's body.
		{"earlier contact", p.Vec2{X: -.42}, p.Vec2{Y: .67}, p.Vec2{Y: .84}, false, true},
		// The endpoint lies near where the bolt began, but the projectile
		// has already passed by the time the hero reaches it.
		{"not at same time", p.Vec2{X: -.65}, p.Vec2{X: -.65, Y: .83}, p.Vec2{X: -.65, Y: .66}, false, false},
		{"thin wall", p.Vec2{X: -.2}, p.Vec2{X: .8}, p.Vec2{X: .8}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := lichFixture(t, 1, p.Guardian)
			l, h := w.lich, w.Players[1]
			o := l.boss.Position
			h.Position = o.Add(tc.b)
			if tc.wall {
				w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: o.Add(p.Vec2{X: .1}), Half: p.Vec2{X: .005, Y: .6}})
			}
			shot := w.spawnProjectile(p.LichBolt, l.ID, true, o.Add(tc.shot), p.Vec2{X: 1}, config.LichVolleySpeed, config.LichVolleyDamage, config.LichVolleyRadius, 2.4)
			shot.lichVolley = w.Tick
			hp := h.Resources.HP
			w.lichBoltStep(shot, config.FixedDelta, map[*Player]p.Vec2{h: o.Add(tc.a)})
			if (h.Resources.HP < hp) != tc.wantHit {
				t.Fatal("wrong same-time/occlusion result", h.Resources.HP, hp)
			}
			if tc.wantHit {
				checkValue(t, hp-h.Resources.HP, config.LichVolleyDamage)
				hit := w.HitEffects[len(w.HitEffects)-1]
				if !hit.Boss || hit.BossLead <= 0 || hit.BossLead >= 1 || hit.Position == h.Position || hit.Position == o.Add(tc.a) {
					t.Fatal("bad swept bolt contact metadata", hit)
				}
			}
		})
	}
}

func TestLich46cFinalTransitionRelocatesEarly(t *testing.T) {
	w := lichFixture(t, 2, p.Guardian)
	l, h := w.lich, w.Players[1]
	h.InvulnerableUntil = w.Time + 60
	w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichThird, h.ID)
	entry := w.Tick
	if l.Phase != 3 || l.PhaseStart != entry || l.Action != p.LichCollapse {
		t.Fatal("wrong final phase entry")
	}
	lichUntilEnd(w)
	lichUntilEnd(w)
	if l.Action != p.LichTeleport || l.PhaseStart != entry {
		t.Fatal("final stand camps its starting anchor")
	}
	old, target := l.Origin, l.Target
	lichUntilEnd(w)
	if l.boss.Position != target || target.Distance(old) < 7 || l.LastAction != p.LichTeleport {
		t.Fatal("no actual early relocation")
	}
	lichUntilEnd(w)
	if l.Action != p.LichReap || l.zones[len(l.zones)-1].Position != target {
		t.Fatal("post-teleport wave emitted from stale anchor")
	}
}
