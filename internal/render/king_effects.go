package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func drawKingSpecial(s p.Snapshot, o p.Vec2, line func(p.Vec2, p.Vec2, float32, float32, color.RGBA)) {
	k, t := s.King, kingProgress(s)
	f := k.Direction
	fire, ice := rgb(0xff603a), rgb(0x66eeff)
	if k.LastAction == p.Roar {
		for i := 0; i < 3; i++ {
			r := t*10 - float32(i)*.83
			if r > 0 {
				ring(o, .29, r, rl.Fade(ice, 1-t))
			}
		}
	}
	switch k.Action {
	case p.Roar:
		// Every hero has their own countdown, even when the caster is off screen.
		for _, h := range s.Players {
			if h.Dead {
				continue
			}
			for i := 0; i < 40; i++ {
				at := func(j int) p.Vec2 {
					a := float32(j) * math.Pi / 20
					return h.Position.Add(p.Vec2{X: kingCos(a), Y: kingSin(a)}.Mul(.76))
				}
				c := rgb(0x542131)
				if float32(i) < 40*t {
					c = fire
				}
				line(at(i), at(i+1), .16, .06, c)
			}
		}
		for i := 0; i < 16; i++ {
			a := float32(i) * math.Pi / 8
			d := p.Vec2{X: kingCos(a), Y: kingSin(a)}
			radius := 1.4 + (1-t)*2.1
			q := o.Add(d.Mul(radius))
			line(q, q.Add(d.Mul(.47)), .13, .061, fire)
			rl.DrawCylinderEx(worldPosition(q, .16), worldPosition(q, .22+t*t*.85), .084, .008, 5, ice)
		}
	case p.Brace, p.Shoulder, p.Hook:
		half := float32(config.KingRushHalf)
		c := fire
		if k.Action == p.Hook {
			half = config.KingHookHalf
			c = ice
		}
		for _, x := range []float32{-1, 1} {
			side := f.Perp().Mul(x * half)
			start := o.Add(side)
			line(start, start.Add(f.Mul(k.Length)), .14, .056, c)
			for d := float32(.9); d <= k.Length; d += 1.2 {
				tip := o.Add(f.Mul(d))
				tail := tip.Add(side.Mul(.6)).Sub(f.Mul(.44))
				line(tail, tip, .16, .049, rl.Fade(c, .33+.63*t))
			}
		}
	}
	if k.Action != p.Hook && k.Action != p.Pull {
		return
	}
	for _, h := range s.Players {
		if h.ID != k.Hooked {
			continue
		}
		ring(h.Position, .16, .65, ice)
		hand := kingPose(s).chainHand()
		a := worldPosition(o.Add(f.Mul(hand.Z)).Sub(f.Perp().Mul(hand.X)), hand.Y)
		b := worldPosition(h.Position, 1.04)
		if k.Action == p.Hook {
			b = worldPosition(o.Add(f.Mul(min(k.Length, o.Distance(h.Position)))), 1.04)
			b = rl.Vector3Lerp(a, b, easeKing((t-.64)/.36))
		}
		n := int(rl.Vector3Distance(a, b) / .245)
		if n == 0 {
			return
		}
		// Alternating elliptical links rotate around the taut chain.
		axis := rl.Vector3Normalize(rl.Vector3Subtract(b, a))
		across := rl.Vector3Normalize(v3(axis.Z, 0, -axis.X))
		for i := 0; i < n; i++ {
			center := rl.Vector3Lerp(a, b, (float32(i)+.5)/float32(n))
			side := across
			if i%2 == 0 {
				side = rl.Vector3CrossProduct(axis, across)
			}
			prev := rl.Vector3Add(center, rl.Vector3Scale(axis, .17))
			for j := 1; j <= 8; j++ {
				angle := float32(j) * math.Pi / 4
				next := rl.Vector3Add(center, rl.Vector3Scale(axis, .17*kingCos(angle)))
				next = rl.Vector3Add(next, rl.Vector3Scale(side, .086*kingSin(angle)))
				rl.DrawCylinderEx(prev, next, .033, .033, 4, ice)
				prev = next
			}
		}
	}
}
