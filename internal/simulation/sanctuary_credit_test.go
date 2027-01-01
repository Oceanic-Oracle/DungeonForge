package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func sanctuaryStatsFixture(t *testing.T, legendary bool) (*World, *Player, *Player, *Player) {
	t.Helper()
	w, err := NewWorldWithLayout(15, dungeon.StandardLayout())
	if err != nil {
		t.Fatal(err)
	}
	for i, cl := range []p.ClassID{p.Cleric, p.Guardian, p.Ranger} {
		if err = w.AddPlayer(p.EntityID(i+1), []string{"Support", "Guard", "Outside"}[i], cl); err != nil {
			t.Fatal(err)
		}
	}
	caster, ally, out := w.Players[1], w.Players[2], w.Players[3]
	room := w.Dungeon.Room("start")
	center := room.Bounds.Center()
	caster.Position, ally.Position, out.Position = center, center.Add(p.Vec2{X: 1}), center.Add(p.Vec2{X: 6})
	caster.RoomID, ally.RoomID, out.RoomID = room.ID, room.ID, room.ID
	caster.Skills[p.SlotQ] = p.Sanctuary // controlled loadout; real cast below
	if legendary {
		caster.Upgrades[p.Upgrade{Ability: p.Sanctuary, Rarity: "Legendary"}] = true
	}
	if err = w.ApplyAction(caster.ID, p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, Sequence: 1, HasAim: true, AimPoint: center}); err != nil {
		t.Fatal(err)
	}
	if !w.sanctified(ally) || w.sanctified(out) {
		t.Fatal("wrong field fixture")
	}
	return w, caster, ally, out
}

func equalFieldStat(t *testing.T, name string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > .0001 {
		t.Errorf("%s got %.6f want %.6f", name, got, want)
	}
}

func TestSanctuaryFieldProtectionAttributedToCaster(t *testing.T) {
	for _, legendary := range []bool{false, true} {
		w, caster, ally, out := sanctuaryStatsFixture(t, legendary)
		raw := float32(15)
		expectedTaken := raw * .65
		expectedShield := float32(0)
		if legendary {
			expectedShield = raw * .6
			expectedTaken = raw * .4 * .65
		}
		before := ally.Resources.HP
		w.damagePlayer(ally, raw)
		equalFieldStat(t, "actual ally HP lost", before-ally.Resources.HP, expectedTaken)
		equalFieldStat(t, "ally taken", ally.stats.Taken, expectedTaken)
		// Existing legendary upfront Aegis and the ordinary field reduction
		// are sequential, not stacked as two independent percentages of raw.
		expectedField := (raw - expectedShield) * .35
		equalFieldStat(t, "caster Sanctuary blocked", caster.stats.Skills[p.Sanctuary].Blocked, expectedShield+expectedField)
		equalFieldStat(t, "caster total blocked", caster.stats.Blocked, expectedShield+expectedField)
		equalFieldStat(t, "recipient does not get caster credit", ally.stats.Blocked, 0)
		prior := caster.stats.Blocked
		before = out.Resources.HP
		w.damagePlayer(out, raw)
		equalFieldStat(t, "outside actual loss", before-out.Resources.HP, raw)
		equalFieldStat(t, "outside not credited", caster.stats.Blocked, prior)
	}
}

func TestSanctuaryFieldCreditRemainsSingleAcrossCasterReconnect(t *testing.T) {
	w, caster, ally, _ := sanctuaryStatsFixture(t, false)
	// Controlled overlap of the same field: the real damage logic has always
	// used only the first matching field, irrespective of how many overlap.
	w.Areas = append(w.Areas, w.Areas[0])
	before := ally.Resources.HP
	w.damagePlayer(ally, 10)
	equalFieldStat(t, "overlap single mitigation", before-ally.Resources.HP, 6.5)
	equalFieldStat(t, "overlap single credit", caster.stats.Blocked, 3.5)
	w.RemovePlayer(caster.ID)
	if !w.sanctified(ally) {
		t.Fatal("authoritative field unexpectedly removed on caster disconnect")
	}
	before = ally.Resources.HP
	w.damagePlayer(ally, 10)
	equalFieldStat(t, "disconnected caster field damage", before-ally.Resources.HP, 6.5)
	equalFieldStat(t, "saved caster credit", caster.stats.Blocked, 7)
	if err := w.AddPlayer(44, "Support", p.Cleric); err != nil {
		t.Fatal(err)
	}
	if w.Players[44] != caster {
		t.Fatal("not the same saved hero")
	}
	before = ally.Resources.HP
	w.damagePlayer(ally, 10)
	equalFieldStat(t, "reentered field damage", before-ally.Resources.HP, 6.5)
	equalFieldStat(t, "reentered caster credit", caster.stats.Blocked, 10.5)
}
