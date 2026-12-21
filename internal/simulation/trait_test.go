package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"testing"
)

func TestTrailDamage(t *testing.T) {
	w, p, e := swarmFight(t, protocol.SkeletonWarrior)
	e.trait = protocol.BurningTrail
	center := e.Position
	e.leaveTrail(center, w.Tick)
	if len(e.areas) != 0 {
		t.Fatal("stationary trail")
	}
	e.leaveTrail(center.Add(protocol.Vec2{X: -10.5}), w.Tick)
	if len(e.areas) != 6 || e.areas[5].Position != center || e.areas[0].Position.X != -7.5 {
		t.Fatal(e.areas)
	}
	e.areas = []protocol.TraitArea{e.areas[5], e.areas[5]}
	hp := p.Resources.HP
	p.Position = center
	w.Tick = 0
	w.resolveTraits()
	if p.Resources.HP != hp-4 {
		t.Fatal("no immediate burn")
	}
	w.Tick = 30
	p.Position.X = .701
	w.resolveTraits()
	if p.Resources.HP != hp-4 {
		t.Fatal("outside")
	}
	p.Position.X = .7
	w.resolveTraits()
	w.Tick = 47
	w.resolveTraits()
	if p.Resources.HP != hp-8 {
		t.Fatal("overlap", p.Resources.HP)
	}
	w.Tick = 60
	p.ShieldUntil = 1
	w.resolveTraits()
	if p.Resources.HP != hp-8-1.6 {
		t.Fatal("shield")
	}
	w.Tick = 89
	p.InvulnerableUntil = 1
	w.resolveTraits()
	if p.Resources.HP != hp-8-1.6 {
		t.Fatal("dash")
	}
	w.Tick = 90
	w.resolveTraits()
	if len(w.Snapshot().TraitAreas) != 0 {
		t.Fatal("expired")
	}
}
func TestThunder(t *testing.T) {
	for _, mode := range []string{"edge", "exit", "stun", "death", "defeat", "hidden", "dash"} {
		t.Run(mode, func(t *testing.T) {
			w, p, e := swarmFight(t, protocol.SkeletonArcher)
			e.trait = protocol.ThunderMark
			e.nextMark = 120
			p.Position = e.Position
			hp := p.Resources.HP
			w.Tick = 119
			w.resolveTraits()
			if len(w.Snapshot().TraitAreas) != 0 {
				t.Fatal("future mark")
			}
			w.Tick++
			if mode == "hidden" {
				p.Position.X = 100
				w.resolveTraits()
				if len(e.areas) != 0 {
					t.Fatal("hidden")
				}
				return
			}
			w.resolveTraits()
			if len(e.areas) != 1 || e.areas[0].Until != 156 || e.nextMark != 546 {
				t.Fatal(e.areas)
			}
			w.Tick += config.MarkAim
			w.resolveTraits()
			p.Position.X = config.ThunderRadius
			switch mode {
			case "exit":
				p.Position.X = config.ThunderRadius + .001
			case "stun":
				e.State = "stunned"
			case "death":
				w.damageEnemy(e, 999, p.ID)
			case "defeat":
				w.Defeat = true
			case "dash":
				p.InvulnerableUntil = 1
			}
			w.Tick = 156
			w.resolveTraits()
			if mode == "edge" {
				hp -= 24
			}
			if hp != p.Resources.HP {
				t.Fatal(p.Resources.HP)
			}
			if (mode == "death" || mode == "stun" || mode == "defeat") && len(w.Snapshot().TraitAreas) != 0 {
				t.Fatal("retained mark")
			}
		})
	}
}
func TestCommander(t *testing.T) {
	w, p, c := swarmFight(t, protocol.SkeletonCleric)
	c.trait = protocol.Commander
	w.spawnEnemy(w.Dungeon.Room(c.RoomID), dungeon.Spawn{Kind: protocol.SkeletonWarrior, Position: c.Position.Add(protocol.Vec2{X: 4})})
	for _, e := range w.Enemies {
		if e == c {
			continue
		}
		base := e.Damage
		for range 10 {
			if w.attackDamage(c) != c.Damage || w.attackDamage(e) != base*1.2 || e.Damage != base {
				t.Fatal("stacking")
			}
		}
		e.Position.X = 4.001
		if w.attackDamage(e) != base {
			t.Fatal("range")
		}
		e.Position.X = 2
		w.Dungeon.Doors["test"] = &dungeon.Door{Position: e.Position, Width: 1, Closed: true}
		if w.attackDamage(e) != base {
			t.Fatal("visibility")
		}
		delete(w.Dungeon.Doors, "test")
		if w.commander(e) != c.ID {
			t.Fatal("link")
		}
		w.damageEnemy(c, 999, p.ID)
		if w.attackDamage(e) != base {
			t.Fatal("dead commander")
		}
	}
}

func TestTrailFirstStepAndMidpoint(t *testing.T) {
	w, h, e := swarmFight(t, protocol.SkeletonWarrior)
	e.trait = protocol.BurningTrail
	start := e.Position
	e.Position.X += .02
	e.leaveTrail(start, w.Tick)
	if len(e.areas) != 2 || !e.areas[0].Active || e.areas[1].Position != e.Position {
		t.Fatal(e.areas)
	}
	prev := e.Position
	e.Position = start.Add(protocol.Vec2{X: 1.5})
	e.leaveTrail(prev, w.Tick)
	h.Position = start.Add(protocol.Vec2{X: .75, Y: .65})
	hp := h.Resources.HP
	w.resolveFire(e)
	if h.Resources.HP != hp-4 {
		t.Fatal("gap at midpoint")
	}
}
func TestWarriorIgnition(t *testing.T) {
	w, h, e := swarmFight(t, protocol.SkeletonWarrior)
	hit := func() {
		e.AttackHitDone = false
		e.StrikeDirection = protocol.Vec2{X: 1}
		e.AttackDuration, e.StateLeft = 1, .41
		w.warriorStrike(e, h, .02)
	}
	hit()
	if h.nextIgnition != 0 {
		t.Fatal("ordinary strike ignited")
	}
	e.trait = protocol.BurningTrail
	h.InvulnerableUntil = w.Time + 1
	hit()
	if h.nextIgnition != 0 {
		t.Fatal("ignited while immune")
	}
	h.InvulnerableUntil = 0
	hit()
	if h.nextIgnition != 30 || h.ignitedUntil != 90 {
		t.Fatal("no ignition")
	}
	w.Tick = 15
	hit()
	if h.nextIgnition != 30 || h.ignitedUntil != 105 {
		t.Fatal("refresh reset pulse")
	}
	hp := h.Resources.HP
	for w.Tick = 16; w.Tick <= 120; w.Tick++ {
		w.tickIgnition(h)
	}
	if h.Resources.HP != hp-12 || h.nextIgnition != 0 || h.ignitedUntil != 0 {
		t.Fatal("incorrect burn damage", hp, h.Resources.HP)
	}
}
