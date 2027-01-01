package simulation

import (
	c "dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"math"
	"testing"
)

type censerOutcome struct {
	tick           uint64
	hpLoss, damage float32
	caught         int
	priorShot      bool
	firstShot      bool
}

// Real enemy decision, aim, release and contact. Only initial loadout, room
// enemy roster/position and root are controlled fixtures; no fake new shot.
func censerArcherScenario(t *testing.T, near, cast, legend bool) censerOutcome {
	t.Helper()
	dist := float32(6.6)
	if near {
		dist = 3.05
	}
	s := cqScene(t, cqv(0, 0), cqv(dist, 0), cqv(-2, 1.3), cqv(-2, -1.3), cqv(1.3, 0))
	w, h := s.w, s.cleric
	cqBind(h, p.CenserSweep)
	if legend {
		grantSkill(h, p.CenserSweep, "Legendary")
	}
	s.place(h, cqv(0, 0))
	s.place(s.guard, cqv(-2, 1.3))
	s.place(s.ranger, cqv(-2, -1.3))
	s.begin()
	e := s.monster(p.SkeletonArcher, cqv(dist, 0))
	e.RootUntil = 1000
	if cast && near {
		cqCast(t, w, h, p.CenserSweep, h.Position)
	}
	hp, enemyHP := h.Resources.HP, e.HP
	if !near {
		cqRun(w, 20)
		if cast {
			cqCast(t, w, h, p.CenserSweep, h.Position)
		}
	}
	previousLive := false
	for w.Tick < 80 {
		if near && w.Tick >= 30 && w.Tick < 37 {
			footInput(t, w, h, cqv(1, 0), cqv(1, 0))
		} else if near && w.Tick == 37 {
			footInput(t, w, h, p.Vec2{}, cqv(1, 0))
		}
		priorID, preHP := w.nextID, h.Resources.HP
		before, active := cqArea(w, h.ID, p.CenserSweep)
		if near && w.Tick == 37 {
			t.Logf("pre-release tick=%d caster=%v archer=%v state=%s active=%v charges=%d projectiles=%d", w.Tick, h.Position, e.Position, e.State, active, before.VolleyCount, len(w.Projectiles))
		}
		for _, q := range w.Snapshot().Projectiles {
			if q.Hostile && q.Kind == p.Arrow && q.OwnerID == e.ID {
				previousLive = true
			}
		}
		w.Step(c.FixedDelta)
		after, alive := cqArea(w, h.ID, p.CenserSweep)
		changed := alive && after.VolleyCount > before.VolleyCount
		if changed || h.Resources.HP < preHP {
			// No other enemies or hostile sources exist in the fixture, and
			// no player has initiated an attack. A new archer contact with
			// no projectile in the preceding snapshot is a first-step hit.
			out := censerOutcome{w.Tick, hp - h.Resources.HP, enemyHP - e.HP, after.VolleyCount, previousLive, !previousLive && w.nextID > priorID}
			t.Logf("near=%v cast=%v legendary=%v tick=%d active=%v→%v caught=%d→%d hp=%.1f→%.1f enemy=%.1f→%.1f actual credit=%.1f priorShot=%v IDs=%d→%d", near, cast, legend, w.Tick, active, alive, before.VolleyCount, after.VolleyCount, hp, h.Resources.HP, enemyHP, e.HP, h.stats.Skills[p.CenserSweep].Damage, previousLive, priorID, w.nextID)
			cqNear(t, "actual caster damage credit", h.stats.Skills[p.CenserSweep].Damage, out.damage)
			if near {
				// Use the very same authoritative muzzle geometry as updateArcher.
				origin, _ := archerWeaponMuzzle(e.Position, e.Aim.Sub(e.Position).Normalize())
				if !w.Dungeon.LineClear(e.Position, origin) {
					origin = e.Position
				}
				if origin.Distance(h.Position) > 2.4 || !w.Dungeon.LineClear(h.Position, origin) {
					t.Fatal("first shot muzzle outside real Censer circle", origin, h.Position)
				}
				t.Logf("actual archer release muzzle=%v caster=%v dist=%.3f within radius2.4 and LOS=true", origin, h.Position, origin.Distance(h.Position))
			}
			if cast && !active {
				t.Fatal("fixture missed active interval", w.Tick)
			}
			return out
		}
	}
	t.Fatalf("no real archer contact or catch: tick=%d enemy=%s caster=%v", w.Tick, e.State, h.Position)
	return censerOutcome{}
}

func TestCenserActualExistingArrow(t *testing.T) {
	for _, legend := range []bool{false, true} {
		t.Run(fmt.Sprint(legend), func(t *testing.T) {
			x := censerArcherScenario(t, false, true, legend)
			if !x.priorShot || x.caught != 1 || x.hpLoss != 0 {
				t.Fatal("normal in-flight arrow not caught", x)
			}
			want := float32(0)
			if legend {
				want = 13
			}
			cqNear(t, "legendary nearest foe return", x.damage, want)
		})
	}
}

func TestCenserActualNewbornArrow(t *testing.T) {
	neg := censerArcherScenario(t, true, false, false)
	if neg.priorShot || !neg.firstShot || neg.hpLoss != 15 {
		t.Fatal("fixture did not produce first-movement actual arrow contact", neg)
	}
	for _, legend := range []bool{false, true} {
		t.Run(fmt.Sprint(legend), func(t *testing.T) {
			x := censerArcherScenario(t, true, true, legend)
			if x.tick != neg.tick || x.priorShot || !x.firstShot {
				t.Fatal("not paired actual newborn arrow geometry", x, neg)
			}
			if x.caught != 1 || x.hpLoss != 0 {
				t.Errorf("Censer was active, newborn in-range arrow caused no catch and HP loss: %+v", x)
			}
			want := float32(0)
			if legend {
				want = 13
			}
			cqNear(t, "legendary nearest foe return", x.damage, want)
		})
	}
}

// A real SoulSickle is emitted by the Necromancer's normal AI and advances
// on subsequent full steps. Capture it rather than fabricating a blade.
func TestCenserActualNecromancerSickle(t *testing.T) {
	for _, tc := range []struct {
		name                string
		cast, legend, other bool
	}{
		{"no_censer", false, false, false}, {"base", true, false, false}, {"legend", true, true, false}, {"legend_nearest_other", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := cqScene(t, cqv(0, 0), cqv(4, 0), cqv(-2, 1.3), cqv(-2, -1.3), cqv(2.5, .6))
			w, h := s.w, s.cleric
			cqBind(h, p.CenserSweep)
			if tc.legend {
				grantSkill(h, p.CenserSweep, "Legendary")
			}
			s.place(h, cqv(0, 0))
			s.place(s.guard, cqv(-2, 1.3))
			s.place(s.ranger, cqv(-2, -1.3))
			s.begin()
			nec := s.monster(p.Necromancer, cqv(4, 0))
			nec.RootUntil = 1000
			var other *Enemy
			if tc.other {
				other = s.monster(p.SkeletonWarrior, cqv(2.5, .6))
				other.State = "recover"
				other.StateLeft = 1000
			}
			if tc.cast {
				cqCast(t, w, h, p.CenserSweep, h.Position)
			}
			firstHP := h.Resources.HP
			born := p.EntityID(0)
			wasSickleCast := false
			for i := 0; i < 60; i++ {
				if nec.State == p.SickleCast {
					wasSickleCast = true
				}
				for _, q := range w.Snapshot().Projectiles {
					if q.Kind == p.SoulSickle && q.OwnerID == nec.ID && q.Hostile {
						born = q.ID
					}
				}
				prev, _ := cqArea(w, h.ID, p.CenserSweep)
				w.Step(c.FixedDelta)
				post, alive := cqArea(w, h.ID, p.CenserSweep)
				if alive && post.VolleyCount > prev.VolleyCount || h.Resources.HP < firstHP {
					if !wasSickleCast || born == 0 {
						t.Fatal("not a naturally released actual SoulSickle", nec.State, born)
					}
					if tc.cast {
						if post.VolleyCount != 1 || h.Resources.HP != firstHP || w.Projectiles[born] != nil {
							t.Fatal("actual sickle not caught exactly once", post.VolleyCount, h.Resources.HP, w.Projectiles[born])
						}
						want := float32(0)
						if tc.legend {
							want = 13
						}
						if tc.other {
							cqNear(t, "nearest different visible foe", 1000-other.HP, 13)
							cqNear(t, "sender not nearest", nec.HP, 1000)
						} else {
							cqNear(t, "return to nearest sender", 1000-nec.HP, want)
						}
						cqNear(t, "actual Censer credit", h.stats.Skills[p.CenserSweep].Damage, want)
						t.Logf("actual necromancer SickleCast id=%d caught tick=%d count=%d HP %.1f caster credit %.1f other=%v", born, w.Tick, post.VolleyCount, h.Resources.HP, h.stats.Skills[p.CenserSweep].Damage, tc.other)
					} else {
						cqNear(t, "unblocked real blade damage", firstHP-h.Resources.HP, nec.Damage)
						t.Logf("no censer control actual sickle id=%d hit tick=%d HP %.1f→%.1f", born, w.Tick, firstHP, h.Resources.HP)
					}
					return
				}
			}
			t.Fatal("actual sickle never reached field", nec.State, born)
		})
	}
}

// A spirit orb is intentionally not in Censer's permitted set. No test shot:
// let an ordinary Spirit choose cast_orb and emit its guided projectile.
func TestCenserActualSpiritOrbExcluded(t *testing.T) {
	s := cqScene(t, cqv(0, 0), cqv(6.6, 0), cqv(-2, 1.3), cqv(-2, -1.3))
	w, h := s.w, s.cleric
	cqBind(h, p.CenserSweep, "Legendary")
	s.place(h, cqv(0, 0))
	s.place(s.guard, cqv(-2, 1.3))
	s.place(s.ranger, cqv(-2, -1.3))
	s.begin()
	spirit := s.monster(p.Spirit, cqv(6.6, 0))
	spirit.RootUntil = 1000
	var orbID p.EntityID
	cast, inCircle := false, false
	firstHP := h.Resources.HP
	for i := 0; i < 100; i++ {
		for _, q := range w.Snapshot().Projectiles {
			if q.Kind == p.SpiritOrb && q.OwnerID == spirit.ID && q.Hostile {
				orbID = q.ID
				dist := q.Position.Distance(h.Position)
				if !cast && dist < 3.2 && dist > 2.4 {
					cqCast(t, w, h, p.CenserSweep, h.Position)
					cast = true
				}
				if cast && dist <= 2.4 && w.Dungeon.LineClear(h.Position, q.Position) {
					inCircle = true
				}
			}
		}
		prev, active := cqArea(w, h.ID, p.CenserSweep)
		w.Step(c.FixedDelta)
		post, alive := cqArea(w, h.ID, p.CenserSweep)
		if active && alive && post.VolleyCount != prev.VolleyCount {
			t.Fatal("Censer caught an excluded spirit orb", orbID, post.VolleyCount)
		}
		if h.Resources.HP < firstHP {
			if !cast || !inCircle || orbID == 0 || !active {
				t.Fatal("fixture did not observe actual excluded orb inside active field", cast, inCircle, orbID, active)
			}
			cqNear(t, "real orb HP contact", firstHP-h.Resources.HP, spirit.Damage)
			cqNear(t, "no Censer credit from excluded orb", h.stats.Skills[p.CenserSweep].Damage, 0)
			t.Logf("actual SpiritOrb id=%d passed through active Censer on tick=%d count=%d HP %.1f→%.1f", orbID, w.Tick, post.VolleyCount, firstHP, h.Resources.HP)
			return
		}
	}
	t.Fatal("actual spirit orb did not reach target", cast, inCircle, orbID, spirit.State)
}

// Real boss fixture: the arena, Lich intro and selected volley are existing
// engine fixtures. The bolts themselves are emitted by the real Lich action,
// with full-step movement and damage. Never spawn the excluded kind manually.
func TestCenserActualLichBoltExcluded(t *testing.T) {
	w := lichFixture(t, 1, p.Cleric)
	h, l := w.Players[1], w.lich
	cqBind(h, p.CenserSweep, "Legendary")
	if h.Position.Distance(l.boss.Position) <= 2.4 {
		t.Fatal("fixture initial pulse would hit lich")
	}
	requireLichCast(t, w, p.LichVolley)
	cqCast(t, w, h, p.CenserSweep, h.Position)
	initialHP := h.Resources.HP
	born := false
	inCircle := false
	for i := 0; i < 42; i++ {
		prev, active := cqArea(w, h.ID, p.CenserSweep)
		for _, q := range w.Snapshot().Projectiles {
			if q.OwnerID == l.ID && q.Kind == p.LichBolt && q.Hostile {
				born = true
				if q.Position.Distance(h.Position) <= 2.4 && w.Dungeon.LineClear(h.Position, q.Position) {
					inCircle = true
				}
			}
		}
		w.Step(c.FixedDelta)
		post, alive := cqArea(w, h.ID, p.CenserSweep)
		if active && alive && post.VolleyCount != prev.VolleyCount {
			t.Fatal("Censer caught excluded LichBolt", post.VolleyCount)
		}
		if h.Resources.HP < initialHP {
			if !born || !inCircle || !active {
				t.Fatal("LichBolt contact not observed inside actual Censer", born, inCircle, active, w.Tick)
			}
			cqNear(t, "actual Lich volley damage", initialHP-h.Resources.HP, c.LichVolleyDamage)
			cqNear(t, "no Censer credit from excluded volley", h.stats.Skills[p.CenserSweep].Damage, 0)
			t.Logf("actual LichBolt volley in active Censer tick=%d count=%d HP %.1f→%.1f", w.Tick, post.VolleyCount, initialHP, h.Resources.HP)
			return
		}
	}
	t.Fatal("actual Lich bolt did not hit during Censer", born, inCircle, l.Action, w.Tick)
}

// The party has one real Ranger and one real Cleric. Both wards are placed by
// normal casts, with the original area insertion order varied. The optional
// old projectile(s) are explicit pre-tick control fixtures; the newborn shot
// is ALWAYS produced by the real archer on tick38.
func TestCenserFletchingNewbornOverlapPriority(t *testing.T) {
	for _, tc := range []struct {
		name             string
		censerFirst      bool
		old              int
		censerSpent      int
		windCapacity     int
		wantC, wantW     int
		cDamage, wDamage float32
	}{
		{"censer_first", true, 0, 0, 3, 1, 3, 13, 0},
		{"wind_first", false, 0, 0, 3, 0, 2, 0, 16},
		{"censer_old_and_new", true, 1, 0, 3, 2, 3, 26, 0},
		{"wind_old_and_new", false, 1, 0, 3, 0, 1, 0, 32},
		{"two_old_deplete_censer_new_wind", true, 2, 0, 3, 2, 2, 26, 16},
		{"old_depletes_wind_new_censer", false, 1, 0, 1, 1, 0, 13, 16},
		{"old_nearest_priority_before_wind", true, 2, 1, 3, 2, 1, 13, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := cqScene(t, cqv(0, 0), cqv(3.05, 0), cqv(0, 1.3), cqv(-2, -1.3), cqv(2, 3.8), cqv(2, -1.35))
			w, h, r := s.w, s.cleric, s.ranger
			cqBind(h, p.CenserSweep, "Legendary")
			cqBind(r, p.FletchingWind, "Legendary")
			s.place(h, cqv(0, 0))
			s.place(r, cqv(0, 1.3))
			s.place(s.guard, cqv(-2, -1.3))
			s.begin()
			e := s.monster(p.SkeletonArcher, cqv(3.05, 0))
			e.RootUntil = 1000
			castC := func() { cqCast(t, w, h, p.CenserSweep, h.Position) }
			castW := func() { cqCast(t, w, r, p.FletchingWind, r.Position.Add(cqv(6, 0))) }
			if tc.censerFirst {
				castC()
				castW()
			} else {
				castW()
				castC()
			}
			for i := range w.Areas {
				z := &w.Areas[i]
				switch z.Skill {
				case p.CenserSweep:
					z.cleric46.caught = tc.censerSpent
					z.VolleyCount = tc.censerSpent
				case p.FletchingWind:
					z.VolleyCount = tc.windCapacity
				}
			}
			cqRun(w, 30)
			for w.Tick < 37 {
				footInput(t, w, h, cqv(1, 0), cqv(1, 0))
				w.Step(c.FixedDelta)
			}
			footInput(t, w, h, p.Vec2{}, cqv(1, 0))
			if len(w.Projectiles) != 0 || e.State != "shoot" || h.Resources.HP != 125 || e.HP != 1000 {
				t.Fatal("wrong setup before actual release", w.Tick, len(w.Projectiles), e.State, h.Resources.HP, e.HP)
			}
			var oldShots []*Projectile
			for i := 0; i < tc.old; i++ {
				// Farther old projectile deliberately has lower ID. Censer's
				// existing sort is distance first; Fletching's is ID first.
				rel := cqv(2.42, .65)
				if i == 1 {
					rel = cqv(2.27, -.1)
				}
				oldShots = append(oldShots, w.spawnProjectile(p.Arrow, e.ID, true, s.o.Add(rel), cqv(-1, 0), 15, 15, .18, 3))
			}
			cutoff := w.nextID
			w.Step(c.FixedDelta)
			cen, okC := cqArea(w, h.ID, p.CenserSweep)
			wind, okW := cqArea(w, r.ID, p.FletchingWind)
			if !okC || !okW || cen.VolleyCount != tc.wantC || wind.VolleyCount != tc.wantW {
				t.Errorf("area claims: Censer=%d want %d, Wind=%d want %d", cen.VolleyCount, tc.wantC, wind.VolleyCount, tc.wantW)
			}
			if tc.censerSpent == 1 && tc.old == 2 {
				if len(cen.Path) != 1 || cen.Path[0].Distance(oldShots[1].Position) > .01 {
					t.Errorf("old nearest-first rule changed: path=%v old near=%v", cen.Path, oldShots[1].Position)
				}
			}
			for _, q := range oldShots {
				if w.Projectiles[q.ID] != nil {
					t.Errorf("old id%d escaped", q.ID)
				}
			}
			for _, q := range w.Snapshot().Projectiles {
				if q.ID > cutoff && q.Kind == p.Arrow && q.OwnerID == e.ID {
					t.Error("newborn shot escaped overlapping live wards", q.ID)
				}
			}
			cqNear(t, "one Censer retaliation/credit per caught shot", h.stats.Skills[p.CenserSweep].Damage, tc.cDamage)
			cqNear(t, "one Wind retaliation/credit per caught shot", r.stats.Skills[p.FletchingWind].Damage, tc.wDamage)
			cqNear(t, "total actual sender damage", 1000-e.HP, tc.cDamage+tc.wDamage)
			cqNear(t, "hero protected in actual release tick", h.Resources.HP, 125)
			t.Logf("Censer-first=%v old=%d already spent=%d Wind start=%d, tick=%d final C=%d W=%d, credited %.0f/%.0f HP%.0f", tc.censerFirst, tc.old, tc.censerSpent, tc.windCapacity, w.Tick, cen.VolleyCount, wind.VolleyCount, h.stats.Skills[p.CenserSweep].Damage, r.stats.Skills[p.FletchingWind].Damage, h.Resources.HP)
		})
	}
}

// A pre-existing projectile may exhaust Censer in its old pass, or its area
// may expire on the release tick. The second pass cannot restore capacity.
func TestCenserNewbornInactiveFieldControls(t *testing.T) {
	for _, expire := range []bool{false, true} {
		t.Run(fmt.Sprint(expire), func(t *testing.T) {
			s := cqScene(t, cqv(0, 0), cqv(3.05, 0), cqv(-2, 1.3), cqv(-2, -1.3), cqv(1.3, 0))
			w, h := s.w, s.cleric
			cqBind(h, p.CenserSweep, "Legendary")
			s.place(h, cqv(0, 0))
			s.place(s.guard, cqv(-2, 1.3))
			s.place(s.ranger, cqv(-2, -1.3))
			s.begin()
			e := s.monster(p.SkeletonArcher, cqv(3.05, 0))
			e.RootUntil = 1000
			cqCast(t, w, h, p.CenserSweep, h.Position)
			cqRun(w, 30)
			for w.Tick < 37 {
				footInput(t, w, h, cqv(1, 0), cqv(1, 0))
				w.Step(c.FixedDelta)
			}
			footInput(t, w, h, p.Vec2{}, cqv(1, 0))
			var old *Projectile
			if expire {
				w.Areas[0].Until = w.Time + c.FixedDelta
			} else {
				w.Areas[0].cleric46.caught = 1
				w.Areas[0].VolleyCount = 1
				old = w.spawnProjectile(p.Arrow, e.ID, true, s.o.Add(cqv(2.42, .65)), cqv(-1, 0), 15, 15, .18, 3)
			}
			w.Step(c.FixedDelta)
			cqNear(t, "newborn contact when field inactive", h.Resources.HP, 110)
			cen, ok := cqArea(w, h.ID, p.CenserSweep)
			if expire {
				if ok {
					t.Fatal("expired field survived")
				}
				cqNear(t, "expired credit", h.stats.Skills[p.CenserSweep].Damage, 0)
			} else {
				if !ok || cen.VolleyCount != 2 || w.Projectiles[old.ID] != nil {
					t.Fatal("existing arrow did not spend final old-pass charge")
				}
				cqNear(t, "single old return", h.stats.Skills[p.CenserSweep].Damage, 13)
			}
			t.Logf("expire=%v tick=%d active=%v count=%d hero HP%.1f credit%.1f", expire, w.Tick, ok, cen.VolleyCount, h.Resources.HP, h.stats.Skills[p.CenserSweep].Damage)
		})
	}
}

type censerScene struct {
	w                     *World
	guard, cleric, ranger *Player
	o                     p.Vec2
}

func cqv(x, y float32) p.Vec2 { return p.Vec2{X: x, Y: y} }
func cqScene(t *testing.T, points ...p.Vec2) censerScene {
	t.Helper()
	w, h := newTestWorld(t, p.Cleric)
	if err := w.AddPlayer(2, "Guardian", p.Guardian); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(3, "Ranger", p.Ranger); err != nil {
		t.Fatal(err)
	}
	room := w.Dungeon.Room("warrior")
	origin := room.Bounds.Center().Add(cqv(-2, 0))
	for _, pt := range points {
		if !w.Dungeon.LineClear(origin, origin.Add(pt)) {
			t.Fatal("blocked test position", pt)
		}
	}
	return censerScene{w, w.Players[2], h, w.Players[3], origin}
}
func (s censerScene) place(h *Player, offset p.Vec2) {
	h.Position = s.o.Add(offset)
	h.RoomID = "warrior"
}
func (s censerScene) begin() {
	room := s.w.Dungeon.Room("warrior")
	room.Visited = true
	room.Spawns = nil
	s.w.startRoom(room)
}
func (s censerScene) monster(kind p.EnemyKind, offset p.Vec2) *Enemy {
	e := s.w.spawnEnemy(s.w.Dungeon.Room("warrior"), dungeon.Spawn{Kind: kind, Position: s.o.Add(offset)})
	e.HP, e.MaxHP = 1000, 1000
	return e
}
func cqBind(h *Player, id p.SkillID, rs ...string) { h.Skills[p.SlotQ] = id; grantSkill(h, id, rs...) }
func cqCast(t *testing.T, w *World, h *Player, id p.SkillID, target p.Vec2) {
	t.Helper()
	if h.Skills[p.SlotQ] != id {
		t.Fatal("unbound", id)
	}
	if err := w.cast(h, p.Action{Slot: p.SlotQ, HasAim: true, AimPoint: target}); err != nil {
		t.Fatal(id, err)
	}
}
func cqRun(w *World, n int) {
	for i := 0; i < n; i++ {
		w.Step(c.FixedDelta)
	}
}
func cqArea(w *World, id p.EntityID, skill p.SkillID) (p.Area, bool) {
	for _, z := range w.Areas {
		if z.Owner == id && z.Skill == skill {
			return z.Area, true
		}
	}
	return p.Area{}, false
}
func cqNear(t *testing.T, label string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > .001 {
		t.Errorf("%s: got %g want %g", label, got, want)
	}
}
