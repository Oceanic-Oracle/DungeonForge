package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func kingBar(s protocol.Snapshot) {
	k := s.King
	for _, e := range s.Enemies {
		if e.ID != k.ID {
			continue
		}
		width := min(int32(480), int32(rl.GetScreenWidth())-344)
		x := int32(rl.GetScreenWidth()) - width - 20
		panel(x-6, 9, width+12, 51, uiBronze)
		centerText(fmt.Sprintf("%s   %s   %.0f / %.0f", Text("Morgrave, Death Knight"), []string{"", "I", "II", "III"}[k.Phase], e.HP, e.MaxHP), x+width/2, 15, 16, gold)
		tint := rgb(0xd23b44)
		var warning string
		switch k.Action {
		case protocol.Exposed:
			tint = rl.Orange
			centerText(Text("Exposed +30%"), x+width/2, 63, 18, gold)
		case protocol.Roar:
			warning = "Roar · Dash at the end"
		case protocol.Hook:
			warning = "Hook · Step aside"
		case protocol.Pull:
			warning = "Chain · Dash to break free"
		case protocol.Brace:
			warning = "Shoulder charge · Step aside"
		case protocol.Shockwave:
			warning = "Rifts · Leave the lanes"
		}
		if warning != "" {
			w := width - 116
			panel(x, 62, w, 32, uiBronze)
			rewardLine(Text(warning), x+w/2, 66, w-12, 16, gold)
			rl.DrawRectangle(x+4, 87, int32(float32(w-8)*kingProgress(s)), 4, rgb(0xff7946))
		}
		bar(x, 37, width, 16, e.HP, e.MaxHP, tint)
		for _, f := range []float32{config.KingSecond, config.KingThird} {
			rl.DrawRectangle(x+2+int32(float32(width-4)*f), 35, 3, 20, white)
		}
	}
}

func kingProgress(s protocol.Snapshot) float32 {
	k := s.King
	return min(1, (float32(s.Tick-k.Start)+s.FrameOffset*protocol.TickRate)/float32(max(1, k.End-k.Start)))
}

// The server stops the centre of the wave at the wall. Trim the ends
// of its perpendicular front to the floor without turning the line.
func clipKingLine(a, b protocol.Vec2, bounds dungeon.Rect) (protocol.Vec2, protocol.Vec2, bool) {
	d := b.Sub(a)
	lo, hi := float32(0), float32(1)
	for _, axis := range [][4]float32{{a.X, d.X, bounds.Min.X, bounds.Max.X}, {a.Y, d.Y, bounds.Min.Y, bounds.Max.Y}} {
		x, delta, left, right := axis[0], axis[1], axis[2], axis[3]
		if delta == 0 {
			if x < left || x > right {
				return a, b, false
			}
			continue
		}
		u, v := (left-x)/delta, (right-x)/delta
		lo = max(lo, min(u, v))
		hi = min(hi, max(u, v))
	}
	return a.Add(d.Mul(lo)), a.Add(d.Mul(hi)), lo < hi
}
func (r *Renderer) drawKingZones(s protocol.Snapshot) {
	k := s.King
	if k == nil {
		return
	}
	var origin protocol.Vec2
	var moving bool
	for _, e := range s.Enemies {
		if e.ID == k.ID {
			origin = e.Position
			moving = e.Velocity.Length() > .1
		}
	}
	room := r.dungeon.Room(r.dungeon.FindRoom(origin))
	line := func(a, b protocol.Vec2, y, r float32, c color.RGBA) {
		if room != nil {
			var ok bool
			a, b, ok = clipKingLine(a, b, room.Bounds)
			if !ok {
				return
			}
		}
		rl.DrawCylinderEx(worldPosition(a, y), worldPosition(b, y), r, r, 6, c)
	}
	danger := rgb(0xff5135)
	t := kingProgress(s)
	front := func(v *protocol.KingWave) {
		p := v.Origin.Add(v.Direction.Mul(v.Distance))
		d := v.Direction.Perp().Mul(config.KingWaveHalf)
		line(p.Sub(d), p.Add(d), .155, .082, danger)
		for i := -8; i <= 8; i++ {
			a := float32(i)
			lift := kingSin(frameTime(s)*21+a*9)*.5 + .5
			q := p.Add(d.Mul(a * .117)).Sub(v.Direction.Mul(min(v.Distance, .34*lift)))
			if room != nil && !room.Bounds.Contains(q) {
				continue
			}
			rl.DrawSphere(worldPosition(q, .16+.39*lift), .052, rgb(0xb59c89))
			rl.DrawSphere(worldPosition(q, .17+.15*lift), .098, rl.Fade(rgb(0xdbc0a0), .43))
		}
	}
	if k.Wave != nil {
		front(k.Wave)
	}
	if k.Action != protocol.Shockwave {
		for i := range k.Flanks {
			front(&k.Flanks[i])
		}
	}
	f := k.Direction
	project := func(q point3) point3 { return worldPosition(origin.Add(f.Mul(q.Z)).Sub(f.Perp().Mul(q.X)), q.Y) }
	if k.Action == protocol.Approach && moving {
		tip := project(kingPose(s).along(kingBlade))
		contact := protocol.Vec2{X: tip.X, Y: tip.Z}
		line(contact, contact.Sub(f.Mul(.94)), .105, .032, rgb(0x271720))
		line(contact, contact.Sub(f.Mul(.34)), .124, .016, rgb(0xff9a47))
		for i := 0; i < 8; i++ {
			u := frameTime(s)*3.6 + float32(i)*.27
			u -= float32(math.Floor(float64(u)))
			spark := contact.Sub(f.Mul(u * 1.19)).Add(f.Perp().Mul(u * .37 * kingCos(float32(i)*4)))
			line(spark, spark.Sub(f.Mul(.11*(1-u))), .135+u*(1-u)*(.64+.17*float32(i%4)), .024*(1-u), rl.Fade(gold, 1-u))
		}
	}
	if k.Action == protocol.Approach && k.End-k.Start == config.KingIntro {
		ring(origin, .12, 1.66, rl.Fade(gold, t*.7))
		for i := -1; i <= 1; i++ {
			p := origin.Add(f.Perp().Mul(float32(i) * .65))
			line(p.Sub(f.Mul(.58)), p.Add(f.Mul(.92)), .13, .043, rl.Fade(gold, t))
		}
	}
	if k.Action == protocol.Sweep || (k.LastAction == protocol.Sweep && s.Tick <= k.Contact+6) {
		var prev, inner point3
		for i := 0; i <= 4; i++ {
			sample := s
			if s.Tick < uint64(i)+k.Start && k.Action == protocol.Sweep {
				break
			}
			sample.Tick -= uint64(i)
			if k.LastAction == protocol.Sweep && sample.Tick < k.Contact {
				copy := *k
				copy.Action = protocol.Sweep
				copy.Start = k.Contact - config.KingWindup(k.Phase, config.KingSweepTicks)
				copy.End = k.Contact
				sample.King = &copy
			}
			pose := kingPose(sample)
			tip := project(pose.along(kingBlade))
			base := project(pose.along(1.24))
			if i == 0 && k.Action == protocol.Sweep {
				a, b := project(pose.grip), tip
				a.Y = .14
				b.Y = .14
				rl.DrawCylinderEx(a, b, .055, .16, 6, rl.Fade(rl.Black, .25+.69*t))
			}
			if i > 0 && rl.Vector3Distance(prev, tip) > .07 {
				alpha := 1 - float32(i)*.19
				rl.DrawCylinderEx(prev, tip, .05, .031, 6, rl.Fade(gold, alpha))
				for _, tri := range [][3]point3{{prev, inner, base}, {prev, base, tip}} {
					trail := rl.Fade(rgb(0xff773f), alpha*.32)
					rl.DrawTriangle3D(tri[0], tri[1], tri[2], trail)
					rl.DrawTriangle3D(tri[2], tri[1], tri[0], trail)
				}
			}
			prev, inner = tip, base
		}
	}
	rift := func(f protocol.Vec2, length float32) {
		off := f.Perp().Mul(config.KingWaveHalf)
		end := origin.Add(f.Mul(length))
		for _, d := range []protocol.Vec2{off, off.Mul(-1)} {
			line(origin.Add(d), end.Add(d), .14, .054, danger)
		}
		line(end.Sub(off), end.Add(off), .14, .054, danger)
		last := origin
		for a := float32(.38); a < length+.38; a += .38 {
			q := origin.Add(f.Mul(min(a, length))).Add(off.Mul(.21 * kingSin(a*13)))
			line(last, q, .124, .066, rgb(0x231821))
			if a <= length*t+.38 {
				line(last, q, .169, .018+.03*t, rl.Orange)
			}
			branch := q.Sub(f.Mul(.31)).Add(off.Mul(.57 * kingCos(7*a)))
			line(q, branch, .13, .025, rl.Fade(danger, .31+.64*t))
			last = q
		}
	}
	drawKingSpecial(s, origin, line)
	switch k.Action {
	case protocol.Shockwave:
		rift(f, k.Length)
		for _, v := range k.Flanks {
			rift(v.Direction, v.Length)
		}
	case protocol.Sweep:
		half := math.Acos(config.KingSweepCos)
		last := origin
		for i := 0; i <= 36; i++ {
			a := half * (float64(i)/18 - 1)
			d := f.Mul(float32(math.Cos(a))).Add(f.Perp().Mul(float32(math.Sin(a)))).Mul(config.KingSweepRadius)
			p := origin.Add(d)
			line(last, p, .14, .056, danger)
			if i > 0 {
				rl.DrawTriangle3D(worldPosition(origin, .105), worldPosition(last, .105), worldPosition(p, .105), rl.Fade(danger, .085+.088*t))
			}
			last = p
		}
		line(last, origin, .14, .056, danger)
	case protocol.Ritual:
		if len(k.Spawns) == 0 {
			return
		}
		for _, p := range k.Spawns[1:] {
			ring(p, .12, .65, rl.Violet)
		}
		p := k.Spawns[0]
		pose := kingPose(s)
		start := worldPosition(origin.Add(f.Mul(pose.grip.Z)).Sub(f.Perp().Mul(pose.grip.X)), .4)
		end := worldPosition(p, 1.21)
		rl.DrawCylinderEx(start, end, .043, .076, 7, rl.Violet)
		for i := 0; i < 5; i++ {
			u := frameTime(s)*1.23 + float32(i)*.2
			rl.DrawSphere(rl.Vector3Lerp(start, end, u-float32(int(u))), .082, rgb(0xffcaff))
		}
		last := p.Add(protocol.Vec2{X: 1})
		for i := 1; i <= int((1-t)*64); i++ {
			a := float64(i) * math.Pi / 32
			next := p.Add(protocol.Vec2{X: float32(math.Cos(a)), Y: float32(math.Sin(a))})
			line(last, next, .17, .085, rl.Magenta)
			last = next
		}
	case protocol.Exposed:
		ring(origin, .15, 1.48-.48*t, gold)
	}
}
