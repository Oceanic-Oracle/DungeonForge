package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
)

func Test46ASeraphFall(t *testing.T) {
	lastSpeed := float32(0)
	for tick := float32(2 * seraphBeat); tick < seraphImpact; tick++ {
		speed := seraphSpearHeight(tick) - seraphSpearHeight(tick+1)
		if speed <= lastSpeed {
			t.Fatal("lance did not accelerate", tick, speed)
		}
		lastSpeed = speed
	}
	h := seraphSpearHeight(seraphImpact)
	if h >= 0 || seraphSpearHeight(seraphImpact+5) != h {
		t.Fatal("point did not stay embedded")
	}
	b := g46Basis(p.Vec2{}, p.Vec2{Y: 1})
	for _, sign := range []float32{-1, 1} {
		strike := float32(seraphBeat)
		if sign > 0 {
			strike *= 2
		}
		for tick := float32(0); tick <= 43; tick += .25 {
			w := seraphBones(b, sign, 4.8, tick)
			if !(w.tip.Y > 0 && w.tip.X*sign < w.wrist.X*sign && w.wrist.X*sign < w.elbow.X*sign) {
				t.Fatal("wing folded through itself or floor", sign, tick, w)
			}
		}
		if seraphBones(b, sign, 3.6, strike).tip.Y >= seraphBones(b, -sign, 3.6, strike).tip.Y {
			t.Fatal("wrong wing at impact", strike)
		}
	}
}

func Test46AGuardianLunge(t *testing.T) {
	reduced := motion.reduced
	defer func() { motion.reduced = reduced }()
	motion.reduced = false
	d := p.Vec2{X: 1}
	h := p.PlayerState{ID: 1, Class: p.Guardian}
	s := p.Snapshot{Tick: 120, SwarmTick: 118, Areas: []p.Area{{Owner: 1, Skill: p.ShieldBash, CastTick: 120, Direction: d}}}
	start := playerCast46(s, h)
	s.Tick += 3
	hit := playerCast46(s, h)
	s.Tick += 5
	recovery := playerCast46(s, h)
	if start.weight < .5 || hit.k.free.Z < start.k.free.Z+.4 || recovery.k.free.Z > hit.k.free.Z-.2 {
		t.Fatal("shield lost drive or recoil", start, hit, recovery)
	}
	end := d.Mul(3.3)
	h.Position = end
	s.Areas[0].Skill = p.IronStep
	s.Areas[0].Path = []p.Vec2{end}
	last := float32(-1)
	for i := 0; i <= ironTravelTicks*2; i++ {
		s.Tick = 120 + uint64(i/2)
		s.FrameOffset = float32(i%2) * .5 / p.TickRate
		c := playerCast46(s, h)
		base, _ := c.root(worldPosition(h.Position, 0), 0)
		if c.weight < .5 || base.X <= last || base.X > end.X || i == 0 && base.X != 0 {
			t.Fatal("rush discontinuity", i, base)
		}
		last = base.X
	}
	if last != end.X {
		t.Fatal("did not land at endpoint", last)
	}
	s.Tick = 124
	s.FrameOffset = .99 / p.TickRate
	h.Position = end.Add(p.Vec2{X: -.45, Y: .15})
	if offset := playerCast46(s, h).offset; offset.Length() > .001 {
		t.Fatal("snapped on landing while moving backwards", offset)
	}
	motion.reduced = true
	s.Tick = 121
	if playerCast46(s, h).offset != (p.Vec2{}) {
		t.Fatal("rush displacement in reduced motion")
	}
}

func Test46ASecondaryCastHistory(t *testing.T) {
	for _, id := range []p.SkillID{p.PilgrimOil, p.LastBastion} {
		var f skillFrame
		h := p.PlayerState{ID: 1, Class: cast46Tracks[id].class}
		s := p.Snapshot{Tick: 103, Areas: []p.Area{{Owner: 1, Skill: id, CastTick: 100}}}
		f.update(s)
		f.recordCast46(f.actorCast46(h), point3{}, point3{})
		if _, ok := f.sockets46(s.Areas[0]); !ok {
			t.Fatal("missing hand", id)
		}
		s.Tick = 106
		s.Areas = []p.Area{{Owner: 1, Skill: id, CastTick: 105, VolleyCount: 1, Path: []p.Vec2{{X: 1}}}}
		f.update(s)
		if c := f.actorCast46(h); c.tick != 100 || c.weight < .9 || len(f.castSockets) != 0 {
			t.Fatal("secondary effect replaced cast", id, c)
		}
		s.Tick = 130
		s.Areas[0].CastTick = 129
		f.update(s)
		if c := f.actorCast46(h); c.weight > 0 {
			t.Fatal("secondary effect replayed cast", id)
		}
	}
}
