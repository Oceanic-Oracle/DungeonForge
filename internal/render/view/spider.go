package view

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"math"
)

func sampleSpider50B(old p.EnemyState, cur *p.EnemyState, a float32, from, to uint64) {
	t := float64(from) + float64(a)*float64(to-from)
	pose := *cur.Spider
	pose.Gait = old.Spider.Gait + (pose.Gait-old.Spider.Gait)*a
	pose.Lift = old.Spider.Lift + (pose.Lift-old.Spider.Lift)*a
	pose.Grip = old.Spider.Grip + (pose.Grip-old.Spider.Grip)*a
	cur.Position = lerp(old.Position, cur.Position, a)
	cur.Velocity = lerp(old.Velocity, cur.Velocity, a)
	cur.Aim = lerp(old.Aim, cur.Aim, a)
	if old.State != cur.State && t < float64(cur.PhaseTick) && !cur.Dead {
		cur.State, cur.PhaseTick, cur.SwarmPoint = old.State, old.PhaseTick, old.SwarmPoint
	}
	cur.Spider = &pose
}

// The projectile and its net share an ID. Retain the last fraction of airborne
// silk until its landing tick, never show a moving patch in mid-air.
func sampleSilkLanding50B(old p.ProjectileState, cur *p.ProjectileState, a float32, s *p.Snapshot, now float64) {
	if s == nil {
		if a < 1 {
			*cur = old
		}
		return
	}
	landed := float64(s.Tick) - math.Round(float64(config.SpiderWebSeconds-cur.Life)*p.TickRate)
	remain := float32((landed - now) / p.TickRate)
	if remain <= 0 {
		cur.Life = min(config.SpiderWebSeconds, cur.Life+float32((float64(s.Tick)-now)/p.TickRate))
		return
	}
	goal := cur.Position
	*cur = old
	u := max(0, min(1, 1-remain/max(.0001, old.Life)))
	cur.Position = lerp(old.Position, goal, u)
	cur.Height = old.Height + (.06-old.Height)*u
	cur.Life = remain
}
