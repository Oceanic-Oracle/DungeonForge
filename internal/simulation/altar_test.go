package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestAltarPassage(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []p.RoomID{"altar1", "altar2", "altar3"} {
		t.Run(string(id), func(t *testing.T) {
			w := layoutWorld(t, 15, g.Layout)
			for i, c := range []p.ClassID{p.Cleric, p.Ranger} {
				if err := w.AddPlayer(p.EntityID(i+1), string(c), c); err != nil {
					t.Fatal(err)
				}
			}
			h, ally := w.Players[1], w.Players[2]
			a := w.Dungeon.Room(id)
			e := w.Dungeon.Neighbors(id)[0]
			guard := w.Dungeon.Room(e.To)
			gate := w.Dungeon.Doors[e.Entry]
			if guard.Role == d.RoleMiniboss {
				clearedBossApproachFixture(t, w, guard)
			}
			h.Position, h.RoomID = guard.Bounds.Center(), guard.ID
			w.Step(config.FixedDelta)
			if !w.inCombat() || !gate.Blocked() || w.Dungeon.CanOccupy(gate.Position, config.PlayerRadius) {
				t.Fatal("unguarded passage")
			}
			w.damagePlayer(ally, 10000)
			expected := 1
			if guard.Role == d.RoleMiniboss {
				expected = 0 // no special reward lurks behind the mini-boss
				if w.king == nil {
					t.Fatal("missing Morgrave guard")
				}
				w.damageEnemy(w.king.boss, 99999, h.ID)
				w.Step(config.FixedDelta)
				if w.Victory {
					t.Fatal("mini-boss cleared the dungeon")
				}
			} else {
				for w.inCombat() && w.wave.Number < w.wave.Total {
					clear(w.Enemies)
					w.Tick = w.wave.NextTick
					w.checkCombatEnd()
				}
				clear(w.Enemies)
				w.checkCombatEnd()
			}
			if gate.Blocked() || len(w.chests) != expected || expected > 0 && w.chests[0].Room != guard.ID || len(h.pending) != expected || len(ally.pending) != expected {
				t.Fatal("wrong ordinary guard chest policy")
			}
			checkpoint := w.Checkpoint
			for visit := 0; visit < 2; visit++ {
				h.Resources.HP, h.Resources.Mana = 10, 0
				h.Resources.Ordinary, h.Resources.Heavy = 0, 0
				tick := w.Tick
				mazeCross(t, w, h, a)
				if w.Tick <= tick || !ally.Dead || h.Resources.HP != 10 || h.Resources.Ordinary != 0 || h.Resources.Heavy != 0 || w.Checkpoint != checkpoint || h.Offer.Token != 0 || w.inCombat() {
					t.Fatal("altar effects", h.Resources)
				}
				checkValue(t, h.Resources.Mana, float32(w.Tick-tick)*config.FixedDelta*config.Classes[h.Class].ManaRegen)
				if visit == 0 && len(h.pending) != expected {
					t.Fatal("lost deferred drop")
				}
				mazeCross(t, w, h, guard)
				if visit == 0 && expected > 0 {
					collectNow(t, w, h)
				}
				if w.combatClears != expected || len(h.pending) != 0 || len(ally.pending) != expected || len(w.chests) != expected || !ally.Dead {
					t.Fatal("duplicate or lost reward")
				}
			}
		})
	}
}
