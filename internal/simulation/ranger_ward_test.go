package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestFletchingSickleActualSegment(t *testing.T) {
	// Wind is at x=2. A full tick would carry the blade within its
	// collision radius even when the real outward leg stops short.
	for _, tc := range []struct {
		name                       string
		start, end                 float32
		returning, missing, caught bool
	}{
		{"turn short", 1.1, 1.23, false, false, false},
		{"outbound", 1.1, 2, false, false, true},
		{"return toward caster", 2.8, 0, true, false, true},
		{"return ends short", 2.8, 2.75, true, false, false},
		{"missing caster", 1.1, 2, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := cqScene(t, cqv(3, 0))
			w, h := s.w, s.ranger
			s.place(h, p.Vec2{})
			cqBind(h, p.FletchingWind)
			cqCast(t, w, h, p.FletchingWind, s.o.Add(cqv(4, 0)))
			z := &w.Areas[0]
			count := z.VolleyCount
			e := s.monster(p.Necromancer, cqv(tc.end, 0))
			q := w.spawnProjectile(p.SoulSickle, e.ID, true, s.o, cqv(1, 0), config.SickleSpeed, 10, config.SickleRadius, config.SickleLife)
			q.Position = s.o.Add(cqv(tc.start, 0))
			q.sickle = &sickleFlight{reach: tc.end, returning: tc.returning}
			if tc.missing {
				delete(w.Enemies, e.ID)
			}
			rangerIntercept46(w, z, config.FixedDelta, 0)
			if (w.Projectiles[q.ID] == nil) != tc.caught || (z.VolleyCount == count-1) != tc.caught {
				t.Fatalf("caught=%v charges=%d, want caught=%v", w.Projectiles[q.ID] == nil, z.VolleyCount, tc.caught)
			}
		})
	}
}

func TestFalconDoesNotRefreshHasteOnReconnect(t *testing.T) {
	s := cqScene(t, cqv(4, 0))
	w, h, ally := s.w, s.ranger, s.guard
	s.place(h, p.Vec2{})
	s.place(ally, cqv(2, 0))
	cqBind(h, p.RoyalFalcon, "Epic")
	cqCast(t, w, h, p.RoyalFalcon, s.o.Add(cqv(4, 0)))
	z := &w.Areas[0]
	for i := 0; i < 100; i++ {
		w.Tick++
		w.Time = float32(w.Tick) * config.FixedDelta
		if !rangerTick46(w, z, config.FixedDelta) {
			break
		}
		if ally.HasteUntil == 0 {
			continue
		}
		until := ally.HasteUntil
		w.RemovePlayer(ally.ID)
		if err := w.AddPlayer(9, ally.Name, ally.Class); err != nil {
			t.Fatal(err)
		}
		ally = w.Players[9]
		w.Tick++
		w.Time += config.FixedDelta
		rangerTick46(w, z, config.FixedDelta)
		if ally.HasteUntil != until {
			t.Fatal("haste changed after reconnect", until, ally.HasteUntil)
		}
		return
	}
	t.Fatal("falcon missed ally")
}
