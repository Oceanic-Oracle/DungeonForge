package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"math"
	"testing"
)

func kingArena(t *testing.T, classes ...protocol.ClassID) *World {
	t.Helper()
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	for i, c := range classes {
		if i == 3 {
			// Future four-hero stress case. Live lobbies require three distinct classes.
			extra := *w.Players[2]
			extra.ID = 4
			extra.Name = "Fourth"
			w.Players[4] = &extra
		} else if err = w.AddPlayer(protocol.EntityID(i+1), string(c), c); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleFinal {
			w.Players[1].Position = r.Bounds.Center().Add(protocol.Vec2{Y: 6})
			w.Step(config.FixedDelta)
			if w.king == nil {
				t.Fatal("missing king")
			}
			return w
		}
	}
	t.Fatal("no final")
	return nil
}
func kingSteps(w *World, n int) {
	for range n {
		w.Step(config.FixedDelta)
	}
}

func playKing(t *testing.T, w *World) {
	t.Helper()
	start := w.Tick
	heroes := w.sortedPlayers()
	for _, p := range heroes {
		t.Log(p.Class, p.Resources.MaxHP, p.RewardHistory)
	}
	hp := w.king.boss.MaxHP
	taken := make([]float32, len(heroes))
	for w.king != nil && w.Tick-start < 3600 {
		k := w.king
		for _, p := range heroes {
			if p.Dead {
				continue
			}
			target := k.boss
			if k.Altar != 0 {
				target = w.Enemies[k.Altar]
			}
			d := target.Position.Sub(p.Position)
			dir := d.Normalize()
			p.Input.Move = protocol.Vec2{}
			if d.Length() > 2.2 {
				p.Input.Move = dir
			}
			if k.Action == protocol.Sweep && k.End-w.Tick <= 17 && kingSector(d.Mul(-1), k.Direction) {
				p.Input.Move = dir.Mul(-1)
			}
			if k.Action == protocol.Brace || k.Action == protocol.Hook || k.Action == protocol.Shoulder {
				p.Input.Move = k.Direction.Perp()
				if d.Dot(p.Input.Move) > 0 {
					p.Input.Move = p.Input.Move.Mul(-1)
				}
			}
			if k.Action == protocol.Shockwave && k.End-w.Tick <= 16 || k.Wave != nil && k.Wave.Distance < 4 {
				side := k.Direction.Perp()
				if d.Dot(side) > 0 {
					side = side.Mul(-1)
				}
				if float32(math.Abs(float64(d.Dot(side)))) < 1.6 {
					p.Input.Move = side
				}
			}
			p.InputAge = 0
			p.Input.Aim = dir
			p.Aim = dir
			if p.AttackCooldown <= 0 && d.Length() < config.Classes[p.Class].AttackRange+target.Radius {
				_ = w.ApplyAction(p.ID, protocol.Action{Kind: protocol.ActionAttack, Sequence: p.LastActionSequence + 1})
			}
		}
		w.Step(config.FixedDelta)
		for _, hit := range w.HitEffects {
			if hit.Tick == w.Tick {
				for i, p := range heroes {
					if hit.TargetID == p.ID {
						taken[i] += hit.Damage
					}
				}
			}
		}
	}
	t.Logf("HP %.0f, %.2fs damage %v victory %v", hp, float64(w.Tick-start)/30, taken, w.Victory)
	if !w.Victory || w.Defeat {
		t.Fatal("playthrough failed")
	}
}

func TestKingParty(t *testing.T) {
	for n := 2; n <= 4; n++ {
		w := kingArena(t, []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric, protocol.Ranger}[:n]...)
		if w.king.boss.HP != float32(900+585*(n-1)) {
			t.Fatal("hp")
		}
		playKing(t, w)
	}
}

func TestKingGeometry(t *testing.T) {
	f := protocol.Vec2{X: 1}
	if !kingSector(protocol.Vec2{X: 3.5}, f) || kingSector(protocol.Vec2{X: 3.51}, f) || !kingSector(protocol.Vec2{X: 1, Y: 1.7320508}, f) || kingSector(protocol.Vec2{X: 1, Y: 1.733}, f) {
		t.Fatal("sector")
	}
	v := &protocol.KingWave{Direction: f, Distance: 1.8, Length: 2}
	edge := protocol.Vec2{X: 2, Y: -1}
	outside := protocol.Vec2{X: 2, Y: 1.001}
	pastWall := protocol.Vec2{X: 2.01}
	if !crossesKingWave(v, edge, edge) || crossesKingWave(v, outside, outside) || crossesKingWave(v, pastWall, pastWall) {
		t.Fatal("strip")
	}
	for _, mode := range []string{"walk", "dash", "hit", "shield"} {
		w := kingArena(t, protocol.Guardian)
		p, k := w.Players[1], w.king
		p.Position = k.boss.Position.Add(f.Mul(2))
		kingSteps(w, 45)
		if k.Action != protocol.Sweep || k.End != w.Tick+27 {
			t.Fatal(k)
		}
		p.InvulnerableUntil = 0
		switch mode {
		case "walk":
			p.Input.Move = f
			p.InputAge = 0
		case "dash":
			p.Input.Move = f
			if w.dash(p) != nil {
				t.Fatal("dash")
			}
		case "shield":
			p.ShieldUntil = w.Time + 2
		}
		kingSteps(w, 30)
		if math.Abs(float64(p.Resources.HP-map[string]float32{"hit": 158, "walk": 180, "dash": 180, "shield": 171.2}[mode])) > .01 {
			t.Fatal(mode, p.Resources.HP)
		}
	}
}
func TestKingWave(t *testing.T) {
	w := kingArena(t, protocol.Guardian, protocol.Ranger)
	p, k := w.Players[1], w.king
	f := protocol.Vec2{X: 1}
	p.Position = k.boss.Position.Add(f.Mul(4))
	w.Players[2].Position = p.Position
	k.Direction = f
	k.Length = 5
	k.boss.TargetID = 2
	k.set(protocol.Shockwave, w.Tick, 2)
	w.RemovePlayer(2)
	kingSteps(w, 2)
	if k.Wave == nil || k.Wave.Direction != f {
		t.Fatal("lost lock")
	}
	p.InvulnerableUntil = 0
	for range 20 {
		p.Position = k.Wave.Origin.Add(f.Mul(k.Wave.Distance + .1))
		kingSteps(w, 1)
		if k.Wave == nil {
			break
		}
	}
	if p.Resources.HP != 162 || k.Wave != nil || k.boss.MaxHP != 1485 {
		t.Fatal(p.Resources.HP)
	}
	kingSteps(w, 56)
	if k.boss.TargetID != p.ID {
		t.Fatal("retarget")
	}
}

func TestKingPhases(t *testing.T) {
	for _, skip := range []bool{false, true} {
		w := kingArena(t, protocol.Guardian)
		k := w.king
		k.set(protocol.Sweep, w.Tick, 1)
		if !skip {
			w.damageEnemy(k.boss, 270, 1)
			kingSteps(w, 1)
			if k.Phase != 2 || k.Altar == 0 || k.boss.HP != 630 {
				t.Fatal(k)
			}
		}
		w.damageEnemy(k.boss, k.boss.HP-310, 1)
		if k.Phase != 3 || k.Altar != 0 || k.boss.HP != 310 || len(w.Enemies) != 1 {
			t.Fatal(k)
		}
		for _, a := range []protocol.KingAction{protocol.Roar, protocol.Brace, protocol.Shoulder, protocol.Shockwave, protocol.Exposed} {
			for n := 0; n < 60 && k.Action != a; n++ {
				kingSteps(w, 1)
			}
			if k.Action != a {
				t.Fatal(k)
			}
			kingSteps(w, int(k.End-w.Tick))
			if a == protocol.Shockwave {
				w.damageEnemy(k.boss, 100, 1)
				if k.boss.HP != 180 || k.End-w.Tick != 75 {
					t.Fatal(k)
				}
			}
		}
		w.damageEnemy(k.boss, 100, 1)
		if k.boss.HP != 80 {
			t.Fatal("lingering bonus")
		}
	}
}

func TestKingControlAndClock(t *testing.T) {
	w := kingArena(t, protocol.Guardian, protocol.Ranger, protocol.Cleric)
	k := w.king
	b := k.boss
	p := w.Players[1]
	p.Position = b.Position.Add(protocol.Vec2{X: 2})
	w.Players[3].Position = p.Position
	kingSteps(w, 45)
	origin, dir, end := b.Position, k.Direction, k.End
	w.applySkill(p, protocol.Shout, dir, p.Position)
	w.applySkill(w.Players[3], protocol.Wave, dir, p.Position)
	w.spawnProjectile(protocol.PowerArrow, 2, false, p.Position, dir.Mul(-1), 19, 15, .2, 1)
	b.RootUntil = w.Time + 2
	kingSteps(w, 5)
	if b.Position != origin || k.Direction != dir || k.End != end || b.State == "stunned" || b.HP != 2070-40-15 {
		t.Fatal(b, k)
	}
	kingSteps(w, int(end-w.Tick))
	if p.Resources.HP != 158 {
		t.Fatal("control cancelled swing")
	}
	w.damageEnemy(b, 650, 1)
	kingSteps(w, 1)
	start := k.Start
	w.damageEnemy(w.Enemies[k.Altar], 20, 1)
	kingSteps(w, config.KingPeriod-1)
	if k.Altar != 0 {
		t.Fatal("early ritual")
	}
	kingSteps(w, 1)
	if k.Action != protocol.Ritual || k.Start != start+config.KingPeriod {
		t.Fatal("missed ritual")
	}
}

func TestKingWaveAtWall(t *testing.T) {
	w := kingArena(t, protocol.Ranger)
	k := w.king
	p := w.Players[1]
	room := w.Dungeon.Room(k.boss.RoomID)
	k.boss.Position = room.Bounds.Center()
	p.Position = k.boss.Position.Add(protocol.Vec2{X: 6})
	k.End = w.Tick + 1
	kingSteps(w, 1)
	if k.Action != protocol.Shockwave || math.Abs(float64(k.Length-(room.Bounds.Max.X-k.boss.Position.X))) > .02 {
		t.Fatal(k)
	}
	p.Input.Move = protocol.Vec2{Y: 1}
	p.InputAge = 0
	kingSteps(w, 10)
	p.Input.Move = protocol.Vec2{}
	kingSteps(w, 70)
	if k.Wave != nil || p.Resources.HP != 110 {
		t.Fatal("wave dodge", p.Resources.HP)
	}
}

func TestKingRitual(t *testing.T) {
	for _, c := range []protocol.ClassID{protocol.Ranger, protocol.Guardian, protocol.Cleric} {
		w := kingArena(t, c)
		w.damageEnemy(w.king.boss, 300, 1)
		kingSteps(w, 1)
		p := w.Players[1]
		altar := w.Enemies[w.king.Altar]
		p.Position = altar.Position.Add(protocol.Vec2{Y: 2})
		p.Aim = protocol.Vec2{Y: -1}
		if err := w.attack(p); err != nil {
			t.Fatal(err)
		}
		kingSteps(w, 30)
		if !altar.Dead || w.king.Altar != 0 || len(w.Enemies) != 1 || w.Victory {
			t.Fatal(c)
		}
	}
	for _, tie := range []bool{false, true} {
		w := kingArena(t, protocol.Guardian, protocol.Ranger, protocol.Cleric)
		k := w.king
		w.damageEnemy(k.boss, 750, 1)
		kingSteps(w, 1)
		blocked := k.Spawns[0]
		w.Players[1].Position = blocked
		kingSteps(w, 120)
		if len(w.Enemies) != 3 || w.beginRitual() {
			t.Fatal("summon limit")
		}
		for _, e := range w.Enemies {
			if e.Position == blocked {
				t.Fatal("overlap")
			}
		}
		w.damageEnemy(k.boss, 700, 1)
		if len(w.Enemies) != 3 || k.Phase != 3 {
			t.Fatal("adds despawned")
		}
		if tie {
			for _, p := range w.Players {
				p.Dead = true
			}
		}
		w.damageEnemy(k.boss, 9999, 1)
		kingSteps(w, 3)
		wins := 0
		for _, e := range w.DrainEvents() {
			if e.Kind == protocol.EventVictory {
				wins++
			} else if e.Kind == protocol.EventDefeat {
				t.Fatal("defeat")
			}
		}
		if !w.Victory || w.Defeat || wins != 1 || w.king != nil || len(w.Enemies) != 1 {
			t.Fatal("cleanup")
		}
	}
	w := kingArena(t, protocol.Guardian)
	w.damageEnemy(w.king.boss, 300, 1)
	kingSteps(w, 1)
	w.Players[1].Dead = true
	kingSteps(w, 1)
	if !w.Defeat || w.Victory || w.king != nil || len(w.Enemies) != 0 {
		t.Fatal("wipe")
	}
}

func TestKingWaveCrossing(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		x, y, dx, dy, length float32
		hit                  bool
	}{
		{"stationary", .1, 0, 0, 0, 6, true},
		{"leave before contact", .22, .92, 0, .16, 6, false},
		{"diagonal exit after contact", .05, .95, -.12, .12, 6, true},
		{"behind front", -.05, 0, .17, 0, 6, false},
		{"contact before wall", .12, 0, -.16, 0, .1, true},
		{"contact after wall", .18, 0, -.16, 0, .1, false},
		{"last step early exit", .05, .95, 0, .16, .1, true},
		{"outside width", .05, -1.001, -.15, 0, 6, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &protocol.KingWave{Direction: protocol.Vec2{X: 1}, Length: tc.length}
			start := protocol.Vec2{X: tc.x, Y: tc.y}
			end := start.Add(protocol.Vec2{X: tc.dx, Y: tc.dy})
			if crossesKingWave(v, start, end) != tc.hit {
				t.Fatal(tc)
			}
		})
	}
}

func TestKingWaveDiscontinuity(t *testing.T) {
	for _, mode := range []string{"dash", "teleport", "reconnect", "shield"} {
		t.Run(mode, func(t *testing.T) {
			w := kingArena(t, protocol.Guardian)
			p, k := w.Players[1], w.king
			f := protocol.Vec2{X: 1}
			k.Direction, k.Length = f, 8
			k.set(protocol.Shockwave, w.Tick, 1)
			kingSteps(w, 12)
			v := k.Wave
			p.Position = v.Origin.Add(f.Mul(v.Distance + kingWaveStep + .1))
			kingSteps(w, 1)
			p.InvulnerableUntil = 0
			want := p.Resources.HP
			switch mode {
			case "dash":
				p.Position = p.Position.Add(f.Mul(config.DashDistance))
				p.Input.Move = f.Mul(-1)
				if err := w.dash(p); err != nil {
					t.Fatal(err)
				}
				p.Input.Move = protocol.Vec2{}
			case "shield":
				p.ShieldUntil = w.Time + 1
				want -= config.KingWaveDamage * .4
			case "teleport", "reconnect":
				if mode == "reconnect" {
					w.RemovePlayer(p.ID)
					if err := w.AddPlayer(3, p.Name, p.Class); err != nil {
						t.Fatal(err)
					}
					p = w.Players[3]
				}
				p.Position = v.Origin.Add(f.Mul(v.Distance - .1))
			}
			kingSteps(w, 1)
			if p.Resources.HP != want || k.struck[p] != (mode == "dash" || mode == "shield") {
				t.Fatal(p.Resources.HP, k.struck[p])
			}
		})
	}
}

func TestKingWalkingThroughWave(t *testing.T) {
	w := kingArena(t, protocol.Guardian)
	k, p := w.king, w.Players[1]
	f := protocol.Vec2{X: 1}
	k.Direction, k.Length = f, 6
	k.set(protocol.Shockwave, w.Tick, 1)
	kingSteps(w, 1)
	kingSteps(w, 12)
	v := k.Wave
	p.Position = v.Origin.Add(f.Mul(v.Distance + .05))
	p.InvulnerableUntil = 0
	p.Input.Move = f.Mul(-1)
	p.InputAge = 0
	before := p.Resources.HP
	t.Log("before", p.Position.Sub(v.Origin), v.Distance)
	kingSteps(w, 1)
	t.Log("after", p.Position.Sub(v.Origin), v.Distance, p.Resources.HP)
	if p.Resources.HP != before-config.KingWaveDamage {
		t.Fatal("missed crossing", p.Resources.HP)
	}
	kingSteps(w, 10)
	if p.Resources.HP != before-config.KingWaveDamage {
		t.Fatal(before, p.Resources.HP)
	}
}
