package simulation

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestSpringThresholds(t *testing.T) {
	for i := 0; i < 4; i++ {
		w := graphParty(t, 2)
		d := w.Dungeon
		spring := d.Room("f")
		gates := d.RoomDoors(spring)
		if len(gates) != 4 {
			t.Fatal("missing gates")
		}
		g := gates[i]
		hero, ally := w.Players[1], w.Players[2]
		ally.Dead = true
		hero.Position = g.Position.Sub(g.Inward.Mul(2))
		walkGraphHero(t, w, hero, g.Position.Add(g.Inward.Mul(.25)))
		if spring.Visited || !ally.Dead || hero.RoomID != spring.ID || w.inCombat() {
			t.Fatal("revealed at threshold", i)
		}
		inside := spring.Bounds.Center().Sub(g.Inward.Mul(2))
		walkGraphHero(t, w, hero, inside)
		if !spring.Visited || ally.Dead || w.ActivateFountain(1) != nil {
			t.Fatal("first visit", i)
		}
		ally.Dead = true
		walkGraphHero(t, w, hero, g.Position.Sub(g.Inward.Mul(2)))
		walkGraphHero(t, w, hero, inside)
		if !spring.Visited || !ally.Dead || g.Blocked() {
			t.Fatal("return", i)
		}
		chooseFirstReward(t, w, hero)
		if w.ActivateFountain(1) == nil {
			t.Fatal("duplicate reward")
		}
	}
}

func TestAdjacentSprings(t *testing.T) {
	for seed := int64(1); seed <= 10; seed++ {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		w := layoutWorld(t, seed, g.Layout)
		d := w.Dungeon
		for _, e := range d.Transitions {
			a, b := d.Room(e.From), d.Room(e.To)
			if a.Role != dungeon.RoleRest || b.Role != dungeon.RoleRest {
				continue
			}
			if err := w.AddPlayer(1, "Visitor", protocol.Ranger); err != nil {
				t.Fatal(err)
			}
			hero := w.Players[1]
			dir := d.Doors[e.Entry].Inward
			from, to := a.Bounds.Center().Add(dir.Mul(2)), b.Bounds.Center().Sub(dir.Mul(2))
			hero.Position = from
			w.Step(0)
			if w.ActivateFountain(1) != nil || d.Doors[e.Entry].Blocked() || d.Doors[e.Exit].Blocked() {
				t.Fatal("spring locked")
			}
			walkGraphHero(t, w, hero, d.Doors[e.Exit].Position)
			walkGraphHero(t, w, hero, d.Doors[e.Entry].Position)
			walkGraphHero(t, w, hero, to)
			if !b.Visited || w.inCombat() {
				t.Fatal("blocked neighbor")
			}
			chooseFirstReward(t, w, hero)
			if err := w.ActivateFountain(1); err != nil {
				t.Fatal(err)
			}
			chooseFirstReward(t, w, hero)
			walkGraphHero(t, w, hero, d.Doors[e.Entry].Position)
			walkGraphHero(t, w, hero, d.Doors[e.Exit].Position)
			walkGraphHero(t, w, hero, from)
			if hero.Level != 3 || w.ActivateFountain(1) == nil {
				t.Fatal("return reward")
			}
			return
		}
	}
	t.Fatal("no adjacent springs")
}
