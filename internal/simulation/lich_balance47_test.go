package simulation

import (
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Actual campaign-mode startup, including the draft and final door's
// production entrance trigger. Older isolated lichFixture callers do not
// opt into campaign progression and keep the original boss contract.
func lichCampaign47(t *testing.T, size int, depart, keyed bool, hpFraction float32) (*World, *dungeon.Room) {
	t.Helper()
	w := newDraft47(t, 42, size)
	for _, h := range w.Players {
		acceptDraft47(t, w, h, 1)
	}
	w.LockExpeditionParty()
	if depart && size > 1 {
		w.RemovePlayer(2)
	}
	for _, room := range w.Dungeon.Rooms {
		if room.Role != dungeon.RoleFinal {
			continue
		}
		for _, edge := range w.Dungeon.Neighbors(room.ID) {
			approach := w.Dungeon.Room(edge.To)
			approach.Visited, approach.State = true, dungeon.RoomCleared
		}
		if keyed {
			grantCryptKeyFixture(w) // same isolated prerequisite as lichEnteringArena
		}
		w.Dungeon.SetCampaignBossLocks()
		h := w.Players[1]
		h.Resources.HP = hpFraction * h.Resources.MaxHP
		h.Position, h.RoomID = room.Bounds.Center().Add(p.Vec2{Y: 6}), room.ID
		w.Step(config.FixedDelta)
		if keyed != (w.lich != nil) {
			t.Fatal("final entry did not respect prerequisites")
		}
		return w, room
	}
	t.Fatal("missing final arena")
	return nil, nil
}

func TestLich47SoloCryptPreparationGatedAndFinite(t *testing.T) {
	for _, tc := range []struct {
		name          string
		size          int
		depart, keyed bool
		before, after float32
	}{
		{"solo wounded", 1, false, true, .40, .55},
		{"solo capped", 1, false, true, .8, .85},
		{"solo healthy", 1, false, true, .95, .95},
		{"missing key", 1, false, false, .40, .40},
		{"paired", 2, false, true, .40, .40},
		{"departed teammate", 2, true, true, .40, .40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, r := lichCampaign47(t, tc.size, tc.depart, tc.keyed, tc.before)
			hero := w.Players[1]
			checkValue(t, hero.Resources.HP, hero.Resources.MaxHP*tc.after)
			if tc.keyed {
				if want := tc.size == 1; w.lich.soloCampaign != want || w.cryptPrepared != want {
					t.Fatal("solo campaign mark disagrees with expedition", tc)
				}
				if tc.size == 1 {
					hero.Resources.HP *= .5
					hp := hero.Resources.HP
					w.startLich(r, w.lich.boss)
					checkValue(t, hero.Resources.HP, hp)
				}
			}
		})
	}
}

func TestLich47SoloWardsRemainFiniteWithOriginalCastAndOpening(t *testing.T) {
	for _, size := range []int{1, 2} {
		w, room := lichCampaign47(t, size, false, true, 1)
		l, h := w.lich, w.Players[1]
		for _, hero := range w.Players {
			hero.InvulnerableUntil = w.Time + 60
		}
		kingSteps(w, int(l.IntroEnd-w.Tick))
		l.boss.Position = room.Bounds.Center()
		h.Position = l.boss.Position.Add(p.Vec2{X: 3})
		// The phase transition still has two exact crystals and healers
		// and takes its original number of active/cinematic ticks.
		w.damageEnemy(l.boss, l.boss.HP-l.boss.MaxHP*config.LichSecond, h.ID)
		if l.Action != p.LichCrystals || l.End-l.Start != config.LichCrystalTicks {
			t.Fatal("altered crystal windup")
		}
		lichUntilEnd(w)
		if l.Action != p.LichRecover || l.End-l.Start != config.LichCrystalRecover || len(l.crystals) != 2 || len(l.wardClerics) != 2 || !l.Immune {
			t.Fatal("ward phase changed geometry, timing or cardinality", size, l.Action, len(l.crystals), len(l.wardClerics))
		}
		wantHP, wantCharges := float32(config.LichWardClericHP), config.LichWardHealCount
		if size == 1 {
			wantHP, wantCharges = config.LichSoloWardClericHP, config.LichSoloWardHealCount
		}
		for e := range l.wardClerics {
			if e.HP != wantHP || e.MaxHP != wantHP || e.HealCharges != wantCharges || e.Damage != config.LichWardClericDamage {
				t.Fatal("wrong finite ward budget", size, e.HP, e.HealCharges)
			}
		}
		lichUntilEnd(w)
		if size == 1 {
			if l.Action != p.LichIdle || l.End-l.Start != config.LichSoloCrystalPause {
				t.Fatal("solo crystal opening missing")
			}
			lichUntilEnd(w)
			if l.Action == p.LichIdle {
				t.Fatal("extra pause loops indefinitely")
			}
		} else if l.Action == p.LichIdle {
			t.Fatal("copied solo pause into coop")
		}
		// Force one controlled neutral window to isolate successful
		// ward channels (the prior 46b test also checks interrupts).
		l.set(p.LichIdle, w.Tick, 600, l.boss.Position, nil)
		before := l.boss.HP
		hpWant := float32(0)
		for e := range l.wardClerics {
			hpWant += float32(e.HealCharges * config.LichWardHealAmount)
		}
		for range 500 {
			kingSteps(w, 1)
		}
		checkValue(t, l.boss.HP-before, hpWant)
		for e := range l.wardClerics {
			if e.HealCharges != 0 {
				t.Fatal("ward charges regenerated")
			}
		}
	}
}

func TestLich47SoloTeleportHasExtraNeutralOpening(t *testing.T) {
	w, _ := lichCampaign47(t, 1, false, true, 1)
	l := w.lich
	kingSteps(w, int(l.IntroEnd-w.Tick))
	if !w.lichBegin(p.LichTeleport) {
		t.Fatal("no legal teleport")
	}
	if l.End-l.Start != config.LichTeleportTicks {
		t.Fatal("teleport cue shortened or stretched")
	}
	lichUntilEnd(w)
	dest := l.boss.Position
	if l.Action != p.LichRecover || l.End-l.Start != config.LichTeleportRecover || l.Contact == 0 {
		t.Fatal("teleport release altered")
	}
	lichUntilEnd(w)
	if l.Action != p.LichIdle || l.End-l.Start != config.LichSoloPause {
		t.Fatal("missing extra opening")
	}
	for i := 1; i < config.LichSoloPause; i++ {
		kingSteps(w, 1)
		if l.boss.Position != dest || l.Action != p.LichIdle {
			t.Fatal("boss attacked or glided before the promised pause ended")
		}
	}
}

func TestLich47CryptPreparationNeverRaisesDeadHero(t *testing.T) {
	w, r := lichCampaign47(t, 1, false, true, 1)
	h := w.Players[1]
	w.cryptPrepared = false
	h.Dead, h.Resources.HP = true, 0
	w.DrainEvents()
	// A boss directly installed by a scenario cannot turn an already
	// fallen hero into a living player or consume this one-time benefit.
	w.startLich(r, w.lich.boss)
	if h.Resources.HP != 0 || !h.Dead || w.cryptPrepared || len(w.DrainEvents()) != 0 {
		t.Fatal("dead hero received preparation")
	}
}
