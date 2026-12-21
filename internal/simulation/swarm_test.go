package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	"testing"
)

func swarmFight(t *testing.T, kind protocol.EnemyKind) (*World, *Player, *Enemy) {
	w, p := newTestWorld(t, protocol.Guardian)
	r := w.Dungeon.Room("warrior")
	r.Visited = true
	r.Spawns = []dungeon.Spawn{{Kind: kind, Position: r.Bounds.Center()}}
	p.Position = r.Bounds.Center().Add(protocol.Vec2{X: 1})
	p.RoomID = r.ID
	w.startRoom(r)
	for _, e := range w.Enemies {
		return w, p, e
	}
	t.Fatal("no enemy")
	return nil, nil, nil
}
func swarmSteps(w *World, n int) {
	for i := 0; i < n; i++ {
		w.Step(config.FixedDelta)
	}
}

func TestRatBite(t *testing.T) {
	for _, x := range []float32{1.1, 1.101, -1} {
		w, p, e := swarmFight(t, protocol.BoneRat)
		swarmSteps(w, 1)
		if e.State != "bite" || e.ImpactTick != 1+config.RatBiteTicks || e.AttackPending || e.Brain != nil || e.AttackStuns {
			t.Fatal(e)
		}
		facing := e.Aim
		p.Position.X = x
		swarmSteps(w, config.RatBiteTicks-1)
		if p.Resources.HP != p.Resources.MaxHP || e.Aim != facing {
			t.Fatal("turned or hit early")
		}
		swarmSteps(w, 1)
		want := p.Resources.MaxHP
		if x > 0 && x <= config.RatReach {
			want -= 4
		}
		if p.Resources.HP != want || p.StunnedUntil != 0 {
			t.Fatal(x, p.Resources.HP)
		}

		if e.ImpactTick != 0 || p.Resources.HP != want {
			t.Fatal("miss or duplicate")
		}
		p.Position.X = e.Position.X + 1
		swarmSteps(w, 29)
		if e.ImpactTick != 0 {
			t.Fatal("short recovery")
		}
		swarmSteps(w, 1)
		if e.ImpactTick != w.Tick+config.RatBiteTicks {
			t.Fatal("no second bite")
		}
	}
}

func TestSkullBlast(t *testing.T) {
	for _, tc := range []struct{ x, shield, dash, damage float32 }{
		{2.6, 0, 0, 15}, {2.601, 0, 0, 0}, {1, 5, 0, 12}, {1.3, 0, 0, 30}, {1.95, 0, 0, 22.5}, {1, 0, 5, 0},
	} {
		w, p, e := swarmFight(t, protocol.ExplodingSkull)
		p.Position.X = 2
		swarmSteps(w, 1)
		if e.State != "track" || e.ImpactTick != 1+config.SkullWindupTicks || e.AttackPending || e.Brain != nil || e.HealCharges != 0 {
			t.Fatal(e)
		}
		center := e.Position
		p.Position.X = tc.x
		p.ShieldUntil, p.InvulnerableUntil = tc.shield, tc.dash
		e.SlowUntil, e.RootUntil = 5, 5
		for _, decoy := range []bool{true, false} {
			g := &Player{ID: w.newID(), Owner: p.ID, Expires: 10, Decoy: decoy, RootedUntil: 5, StunnedUntil: 5, Position: center, Resources: protocol.Resources{HP: 45, MaxHP: 45}}
			w.Ghosts[g.ID] = g
		}
		ally := &Enemy{ID: w.newID(), Kind: protocol.BoneRat, HP: 15, RoomID: e.RoomID, Position: center, Radius: .28, State: "stunned", StateLeft: 10}
		w.Enemies[ally.ID] = ally
		swarmSteps(w, config.SkullWindupTicks-1)
		if e.Dead || e.Position != center || p.Resources.HP != p.Resources.MaxHP {
			t.Fatal("early or shifted blast")
		}
		swarmSteps(w, 1)
		if !e.Dead || e.HP != 0 || e.State != "exploded" {
			t.Fatal(e)
		}
		swarmSteps(w, 5)
		if p.Resources.HP != p.Resources.MaxHP-tc.damage || ally.HP != 15 || len(w.Ghosts) != 2 {
			t.Fatal(tc, p.Resources.HP, ally.HP)
		}
		for _, g := range w.Ghosts {
			if g.Resources.HP != 15 {
				t.Fatal("copy damage", g.Resources.HP)
			}
		}
	}
}

func TestSwarmBlocked(t *testing.T) {
	for _, kind := range []protocol.EnemyKind{protocol.ExplodingSkull, protocol.BoneRat} {
		for _, wall := range []bool{false, true} {
			w, p, e := swarmFight(t, kind)
			e.Position = protocol.Vec2{Y: 14.5}
			p.Position = protocol.Vec2{Y: 13.5}
			if wall {
				e.Position.X = 2.3
				p.Position.X = 1.95
			}
			e.RootUntil = 10
			w.updateEnemies(config.FixedDelta)
			if e.ImpactTick != 0 || w.Dungeon.LineClear(e.Position, p.Position) {
				t.Fatal("started through barrier", kind, wall)
			}
			e.ImpactTick = 1
			e.TargetID = p.ID
			e.StrikeDirection = p.Position.Sub(e.Position).Normalize()
			w.Tick = 1
			w.resolveSwarmAttacks()
			if p.Resources.HP != p.Resources.MaxHP {
				t.Fatal("damage through barrier", kind, wall)
			}
		}
	}
}

func TestSkullInterrupt(t *testing.T) {
	for _, stun := range []bool{false, true} {
		w, p, e := swarmFight(t, protocol.ExplodingSkull)
		swarmSteps(w, config.SkullWindupTicks-3)
		if stun {
			w.applySkill(p, protocol.Shout, p.Aim, p.Position)
		} else {
			e.interrupt(w.Tick)
		}
		if e.ImpactTick != 0 {
			t.Fatal("not interrupted")
		}
		swarmSteps(w, 29)
		if e.Dead || e.ImpactTick != 0 || p.Resources.HP != p.Resources.MaxHP {
			t.Fatal("stale fuse")
		}
		for i := 0; i < 120 && e.ImpactTick == 0; i++ {
			swarmSteps(w, 1)
		}
		if e.ImpactTick != w.Tick+config.SkullWindupTicks || (!stun && w.Tick != config.SkullWindupTicks+27) {
			t.Fatal(w.Tick, e)
		}
	}
}

func TestSkullLastTick(t *testing.T) {
	for _, result := range []string{"shot", "clear", "victory", "defeat"} {
		w, p, e := swarmFight(t, protocol.ExplodingSkull)
		r := w.Dungeon.Room(e.RoomID)
		if result == "victory" || result == "defeat" {
			r.Role = dungeon.RoleFinal
		}
		if result == "defeat" {
			p.Resources.HP = 15
		}
		p.AvatarUntil = 10
		p.Upgrades[protocol.Upgrade{Ability: protocol.Avatar, Rarity: "Legendary"}] = true
		swarmSteps(w, config.SkullWindupTicks)
		if result == "shot" {
			w.spawnProjectile(protocol.Arrow, p.ID, false, p.Position, protocol.Vec2{X: -1}, 30, 25, .18, 2)
		}
		swarmSteps(w, 1)
		if !e.Dead || w.Defeat != (result == "defeat") || w.Victory != (result == "victory") || (r.State == dungeon.RoomCleared) == w.Defeat || p.AvatarExtensions != 0 {
			t.Fatal(result, w.Defeat, w.Victory, r.State)
		}
		if result == "shot" && (p.Resources.HP != p.Resources.MaxHP || e.ImpactTick != 0) {
			t.Fatal("shot did not cancel fuse")
		}
	}
}

func TestDashThroughSkullBlast(t *testing.T) {
	w, p, e := swarmFight(t, protocol.ExplodingSkull)
	p.Position.X = 2
	e.RootUntil = 5
	swarmSteps(w, config.SkullWindupTicks)
	p.Aim = protocol.Vec2{X: -1}
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	swarmSteps(w, 1)
	if !e.Dead || p.Position.Distance(e.Position) > config.BlastRadius || p.Resources.HP != p.Resources.MaxHP {
		t.Fatal("dash failed to protect hero inside blast")
	}
}

func TestSwarmTargetPriority(t *testing.T) {
	for _, kind := range []protocol.EnemyKind{protocol.BoneRat, protocol.ExplodingSkull} {
		w, p, e := swarmFight(t, kind)
		decoy := &Player{ID: w.newID(), Owner: p.ID, Expires: 10, Decoy: true, Position: e.Position.Add(protocol.Vec2{X: -1}), Resources: protocol.Resources{HP: 30, MaxHP: 30}}
		w.Ghosts[decoy.ID] = decoy
		e.Threat[p.ID] = 10000
		swarmSteps(w, 1)
		if e.TargetID != decoy.ID {
			t.Fatal("ignored lure")
		}
		if kind == protocol.BoneRat {
			swarmSteps(w, 11)
			if decoy.Resources.HP != 26 || p.Resources.HP != p.Resources.MaxHP {
				t.Fatal("wrong bite target")
			}
		}
		e.interrupt(w.Tick)
		e.TauntUntil, e.Taunter = 10, p.ID
		swarmSteps(w, 1)
		if e.TargetID != p.ID {
			t.Fatal("ignored taunt")
		}
	}
}

func TestSkullCloseShot(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Cleric} {
		for _, distance := range []float32{.5, .6, 1, 1.5} {
			t.Run(fmt.Sprintf("%s/%.1fm", class, distance), func(t *testing.T) {
				w, p, e := swarmFight(t, protocol.ExplodingSkull)
				p.Class = class
				p.Position.X = e.Position.X + distance
				p.Aim = protocol.Vec2{X: -1}
				swarmSteps(w, config.SkullWindupTicks)
				if e.ImpactTick != 1+config.SkullWindupTicks || !w.Dungeon.LineClear(p.Position, e.Position) {
					t.Fatal("expected a visible skull about to explode")
				}
				hp := p.Resources.HP
				w.releaseShot(p, 25)
				if p.Position.Distance(e.Position) >= 1 {
					muzzle, _ := weaponMuzzle(p.Position, p.Aim, p.Class)
					for _, shot := range w.Projectiles {
						if shot.SpawnPosition != muzzle {
							t.Fatalf("muzzle moved from %v to %v", muzzle, shot.SpawnPosition)
						}
					}
				}
				swarmSteps(w, 1)
				if !e.Dead || e.HP != 0 || e.ImpactTick != 0 || e.State == "exploded" || p.Resources.HP != hp || p.LastTarget != e.ID {
					t.Fatalf("state=%s impact=%d hp=%v hero damage=%v", e.State, e.ImpactTick, e.HP, hp-p.Resources.HP)
				}
			})
		}
	}
}

func TestSkullNonlethalCloseShot(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Cleric} {
		w, p, e := swarmFight(t, protocol.ExplodingSkull)
		p.Class = class
		p.Position.X = e.Position.X + .6
		p.Aim = protocol.Vec2{X: -1}
		swarmSteps(w, config.SkullWindupTicks-1)
		w.releaseShot(p, 10)
		swarmSteps(w, 1)
		if e.HP != 15 || !e.fusing() || e.ImpactTick != 1+config.SkullWindupTicks {
			t.Fatalf("%s hp=%v impact=%d", class, e.HP, e.ImpactTick)
		}
		swarmSteps(w, 1)
		if e.State != "exploded" || p.Resources.HP != p.Resources.MaxHP-30 {
			t.Fatal("fuse did not finish", class)
		}
	}
}

func TestRatCloseShot(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Cleric} {
		w, p, e := swarmFight(t, protocol.BoneRat)
		p.Class = class
		p.Position.X = .6
		p.Aim = protocol.Vec2{X: -1}
		w.releaseShot(p, 20)
		swarmSteps(w, 1)
		if !e.Dead || len(w.HitEffects) == 0 || !w.HitEffects[0].Low {
			t.Fatal("missed rat", class)
		}
	}
}

func TestRatSpread(t *testing.T) {
	w, p, e := swarmFight(t, protocol.BoneRat)
	for i := 0; i < 3; i++ {
		rat := *e
		rat.ID = w.newID()
		w.Enemies[rat.ID] = &rat
	}
	swarmSteps(w, 40)
	for _, a := range w.Enemies {
		if a.Position.Distance(p.Position) > 1.11 || a.LungeReadyAt != 0 || a.AttackStuns || a.Brain != nil || len(w.Traps)+len(w.Projectiles) != 0 {
			t.Fatal(a)
		}
		for _, b := range w.Enemies {
			if a != b && a.Position.Distance(b.Position) < .55 {
				t.Fatal("stacked")
			}
		}
	}
}

func TestRatContactAndCancellation(t *testing.T) {
	for _, mode := range []string{"edge", "outside", "kill", "stun", "dead target", "immune", "slow", "pillar"} {
		w, p, e := swarmFight(t, protocol.BoneRat)
		p.Position.X = 2.85
		p.Input.Move.X = 1
		swarmSteps(w, 2+config.RatWindupTicks)
		p.Input.Move.X = 0
		p.Position.X = e.Position.X + 5.5
		swarmSteps(w, 1)
		if e.State != "spring" {
			t.Fatal(e)
		}
		origin := e.Position.X
		switch mode {
		case "edge", "outside":
			p.Position.X = origin + config.RatFlightDistance + config.PlayerRadius + e.Radius - .0001
			if mode == "outside" {
				p.Position.X += .0002
			}
		case "kill":
			p.Position.X = origin + 1
			w.spawnProjectile(protocol.Arrow, p.ID, false, p.Position, protocol.Vec2{X: -1}, 30, 25, .18, 2)
		case "stun":
			w.applySkill(p, protocol.Shout, p.Aim, p.Position)
		case "dead target":
			p.Dead = true
		case "immune":
			p.InvulnerableUntil = 5
		case "slow":
			e.SlowUntil = 5
			p.Position.X = origin + 3.3
		case "pillar":
			p.Position.X = 2
			w.Dungeon.Props = []dungeon.Prop{{Position: e.Position.Add(protocol.Vec2{X: 1}), Radius: .35}}
		}
		swarmSteps(w, config.RatFlightTicks)
		damage := p.Resources.MaxHP - p.Resources.HP
		if mode == "edge" && damage != 4 || mode != "edge" && damage != 0 || mode == "kill" && !e.Dead || mode == "pillar" && e.Position.X > origin+.38 {
			t.Fatal(mode, e, damage)
		}
	}
}
func TestRatPackTiming(t *testing.T) {
	w, _, e := swarmFight(t, protocol.BoneRat)
	for i := 0; i < 5; i++ {
		a := *e
		a.ID = w.newID()
		w.Enemies[a.ID] = &a
	}
	launches := 0
	for range 30 {
		swarmSteps(w, 1)
		n := 0
		for _, a := range w.Enemies {
			if (a.State == "bite" || a.State == "spring") && a.PhaseTick == w.Tick {
				n++
			}
		}
		if n > 1 {
			t.Fatal("synchronized attacks", w.Tick)
		}
		launches += n
	}
	if launches < 3 {
		t.Fatal("queue", launches)
	}
}

func TestSwarmReturnPhases(t *testing.T) {
	for _, tc := range []struct {
		kind     protocol.EnemyKind
		distance float32
		tick     int
		state    string
	}{
		{protocol.BoneRat, 1, 2, "bite"}, {protocol.BoneRat, 1, 7, "recover"},
		{protocol.BoneRat, 2.1, 3, "spring"}, {protocol.BoneRat, 2.1, 11, "pounce"},
		{protocol.ExplodingSkull, 1, 5, "track"}, {protocol.ExplodingSkull, 1, 15, "fuse"}, {protocol.ExplodingSkull, 1, 19, "dive"},
	} {
		w, p, e := swarmFight(t, tc.kind)
		p.Position.X = tc.distance
		if tc.distance > 1 {
			p.Input.Move.X = 1
		}
		swarmSteps(w, tc.tick)
		before := w.Snapshot().Enemies[0]
		if before.State != tc.state {
			t.Fatal(tc, before)
		}
		w.RemovePlayer(p.ID)
		if err := w.AddPlayer(88, p.Name, p.Class); err != nil {
			t.Fatal(err)
		}
		before.TargetID = 88
		if after := w.Snapshot().Enemies[0]; after != before {
			t.Fatal(tc, after)
		}
		swarmSteps(w, 1)
		if e.State == "move" && before.ImpactTick != 0 {
			t.Fatal("lost commitment")
		}
	}
}

func TestSkullQueue(t *testing.T) {
	w, _, e := swarmFight(t, protocol.ExplodingSkull)
	for _, pos := range []protocol.Vec2{{X: 1, Y: 1}, {X: 2}} {
		w.spawnEnemy(w.Dungeon.Room(e.RoomID), dungeon.Spawn{Kind: e.Kind, Position: e.Position.Add(pos)})
	}
	last, n := uint64(0), 0
	for range 55 {
		swarmSteps(w, 1)
		for _, a := range w.Enemies {
			if a.State == "exploded" && a.ImpactTick == w.Tick {
				if w.Tick-last < 9 {
					t.Fatal("overlapping blasts")
				}
				last = w.Tick
				n++
			}
		}
	}
	if n != 3 {
		t.Fatal(n)
	}
}
