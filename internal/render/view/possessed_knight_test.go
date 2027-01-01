package view

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestKnightBufferedLocks50C(t *testing.T) {
	old := p.EnemyState{ID: 91, Kind: p.PossessedKnight, State: c.KnightGuard, PhaseTick: 50, Position: p.Vec2{X: 1}, Aim: p.Vec2{X: 1, Y: 1}}
	hit := old
	hit.State = c.KnightRiposte
	hit.PhaseTick = 70
	hit.Aim = p.Vec2{X: 1.55, Y: .83}
	for _, alpha := range []float32{0, .25, .49, .5, .75, 1} {
		e := interpolateEnemies([]p.EnemyState{old}, []p.EnemyState{hit}, alpha, 69, 71)[0]
		if alpha < .5 && (e.State != old.State || e.Aim != old.Aim) || alpha >= .5 && (e.State != hit.State || e.Aim != hit.Aim) {
			t.Fatal(alpha, e)
		}
	}
	dir := hit.Aim.Sub(hit.Position).Normalize()
	end := hit
	end.Position = end.Position.Add(dir.Mul(.36))
	end.Aim = end.Position.Add(dir)
	for _, alpha := range []float32{0, .25, .5, .75, 1} {
		e := interpolateEnemies([]p.EnemyState{hit}, []p.EnemyState{end}, alpha, 87, 91)[0]
		if e.Position.Distance(hit.Position.Add(dir.Mul(.18*max(0, 4*alpha-2)))) > .00001 {
			t.Fatal("moved before lunge", alpha, e.Position)
		}
	}
	dead := end
	dead.Dead = true
	dead.State = "dead"
	dead.PhaseTick = 92
	if v := interpolateEnemies([]p.EnemyState{end}, []p.EnemyState{dead}, .25, 91, 93)[0]; v.Dead || v.State != end.State {
		t.Fatal("early death", v)
	}
}
