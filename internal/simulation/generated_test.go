package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestGeneratedProgression(t *testing.T) {
	for _, tc := range []struct {
		seed int64
		mode string
	}{
		{0, "auto"}, {42, "auto"}, {-7, "auto"}, {42, "off"}, {42, "trail"}, {42, "thunder"}, {42, "commander"},
	} {
		seed := tc.seed
		g, err := dungeon.Generate(seed)
		if err != nil || g.Fallback {
			t.Fatal(err)
		}
		g.OverrideTrait(tc.mode)
		w := layoutWorld(t, seed, g.Layout)
		w.EnableCurse(true)
		if err = w.AddPlayer(1, "Scout", protocol.Ranger); err != nil {
			t.Fatal(err)
		}
		p := w.Players[1]
		walk := func(to protocol.Vec2) {
			for j := 0; j < 600 && p.Position.Distance(to) > .02; j++ {
				v := to.Sub(p.Position)
				p.Position = w.moveHero(p.Position, v.Normalize().Mul(min(.11, v.Length())))
				w.Step(config.FixedDelta)
			}
			if p.Position.Distance(to) > .02 {
				t.Fatalf("seed %d blocked %v -> %v", seed, p.Position, to)
			}
		}
		walk(w.Dungeon.Start)
		fight := 0
		for _, room := range w.Dungeon.Route()[1:] {
			walk(protocol.Vec2{Y: room.Bounds.Min.Y + 2})
			if room.Combat() {
				fight++
				if fight == 6 {
					count := 0
					for _, e := range w.Enemies {
						if e.RoomID != room.ID {
							continue
						}
						def := config.Monsters[e.Kind]
						if e.Elite || e.MaxHP != def.MaxHP || e.Damage != def.Damage {
							t.Fatal("changed stats", tc)
						}
						if e.trait != "" {
							count++
							if tc.mode != "auto" && string(e.trait) != tc.mode {
								t.Fatal(tc, e.trait)
							}
						}
					}
					if tc.mode == "off" && count != 0 || tc.mode != "off" && count != 1 {
						t.Fatal(tc, count)
					}
				}
				if room.State != dungeon.RoomActive {
					t.Fatal(room.ID)
				}
				for _, door := range w.Dungeon.RoomDoors(room) {
					if !door.Blocked() {
						t.Fatal("open combat")
					}
				}
				for tick := 0; tick < 400 && room.State == dungeon.RoomActive; tick++ {
					for _, enemy := range w.Enemies {
						w.damageEnemy(enemy, 10000, p.ID)
					}
					w.Step(config.FixedDelta)
				}
				if room.State != dungeon.RoomCleared {
					t.Fatal("uncleared")
				}
				if fight == 2 && seed == 42 {
					walk(w.curse.Position)
					if err := w.ApplyAction(p.ID, protocol.Action{Kind: protocol.ActionDeal, Sequence: p.LastActionSequence + 1, Choice: 1, OfferToken: w.dealFor(p).Token}); err != nil {
						t.Fatal(err)
					}
				}
				if fight >= 3 && w.curse.Open {
					t.Fatal("expired fountain still active")
				}
			} else {
				center := room.Bounds.Center()
				walk(center.Add(protocol.Vec2{Y: -2}))
				if err := w.ActivateFountain(1); err != nil {
					t.Fatal(err)
				}
				chooseFirstReward(t, w, p)
				for _, offset := range []protocol.Vec2{{X: 2.5, Y: -2}, {X: 2.5, Y: 2}, {Y: 2}} {
					walk(center.Add(offset))
				}
			}
		}
		if (seed == 42) != p.deal.Accepted || len(p.RewardHistory) != 6 || !w.Victory || len(p.Used) != 6 || len(w.Dungeon.Fountains) != 6 {
			t.Fatal(seed)
		}
	}
}
func TestGeneratedGateDash(t *testing.T) {
	g, err := dungeon.Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	for _, teleport := range []bool{false, true} {
		w := layoutWorld(t, 42, g.Layout)
		if e := w.AddPlayer(1, "Cleric", protocol.Cleric); e != nil {
			t.Fatal(e)
		}
		p := w.Players[1]
		if teleport {
			grantDash(p, "Legendary")
		}
		for _, gate := range w.Dungeon.Doors {
			gate.Closed = true
			p.Position = gate.Position.Add(protocol.Vec2{Y: -2})
			p.DashCooldown = 0
			p.Resources.Mana = p.Resources.MaxMana
			p.Input.Move = protocol.Vec2{Y: 1}
			if err := w.dash(p); err != nil || p.Position.Y+config.PlayerRadius >= gate.Position.Y {
				t.Fatal(gate.ID, err)
			}
		}
	}
}
