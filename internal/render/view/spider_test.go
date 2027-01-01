package view

import (
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestSpiderSampling50B(t *testing.T) {
	old := p.EnemyState{ID: 5, Kind: p.CaveSpider, State: p.SpiderClimb, PhaseTick: 90, Spider: &p.SpiderPose{Grip: .45, Lift: .52, Gait: 2}}
	cur := old
	cur.State = p.SpiderTraverse
	cur.PhaseTick = 104
	cur.Position.X = .3
	cur.Spider = &p.SpiderPose{Grip: 1, Lift: .84, Gait: 2.3}
	mid := interpolateEnemies([]p.EnemyState{old}, []p.EnemyState{cur}, .5, 100, 106)[0]
	if mid.State != p.SpiderClimb || mid.Spider == cur.Spider || mid.Spider.Grip < .72 || mid.Spider.Grip > .73 || mid.Position.X != .15 {
		t.Fatal(mid, mid.Spider)
	}
	wad := p.ProjectileState{ID: 7, Kind: p.SilkWad, Life: 3. / 30, Position: p.Vec2{X: 1}, Height: .25}
	web := p.ProjectileState{ID: 7, Kind: p.FloorWeb, Life: 3.9, Position: p.Vec2{X: 2}, Height: .06, Radius: 1.48}
	s := p.Snapshot{Tick: 106}
	pre := interpolateProjectilesAt([]p.ProjectileState{wad}, []p.ProjectileState{web}, .33, nil, nil, &s, 102)[0]
	post := interpolateProjectilesAt([]p.ProjectileState{wad}, []p.ProjectileState{web}, .67, nil, nil, &s, 104)[0]
	if pre.Kind != p.SilkWad || pre.Height <= .06 || pre.Position.X >= 2 || post.Kind != p.FloorWeb || post.Position != web.Position || math.Abs(float64(post.Life-(4-1./30))) > .001 {
		t.Fatal(pre, post)
	}
}
