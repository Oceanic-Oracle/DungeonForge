package render

import (
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

const (
	hordeFarGain  = .12
	hordePeakGain = .25
)

// Follow the passage into the connected room, never through a parallel wall.
func approach(g dungeon.Door, c, neighbor dungeon.Rect, p protocol.Vec2) float32 {
	span := abs32(c.Max.Sub(c.Min).Dot(g.Inward))
	if span == 0 {
		return 0
	}
	// Both openings are symmetric about the midpoint even for a skew passage.
	mouth := c.Center().Mul(2).Sub(g.Position)
	length := mouth.Distance(g.Position)
	delta := p.Sub(g.Position)
	depth := delta.Dot(g.Inward)
	var distance float32
	switch {
	case c.Contains(p):
		distance = -depth * length / span
	case neighbor.Contains(p):
		// Walking past the opening off-centre should also reveal the horde.
		offset := p.Sub(mouth)
		side := max(0, abs32(offset.Dot(g.Inward.Perp()))-g.Width/2)
		distance = length + (protocol.Vec2{X: offset.Dot(g.Inward), Y: side}).Length()
	case depth >= 0 && depth < dungeon.EntryClearance && abs32(delta.Dot(g.Inward.Perp())) <= g.Width/2:
		distance = 0
	default:
		return 0
	}
	// Preserve a quiet warning at range, fading to silence over the last 3 m.
	reach := max(float32(12), length+6)
	level := hordeFarGain + (hordePeakGain-hordeFarGain)*animStep(1-distance/9)
	return level * animStep((reach-distance)/3)
}

// Keep even a sudden appearance next to the door quiet on the first frame.
// The existing fast release still applies when stepping away.
func hordeAttack(dt float32) float32 {
	return float32(-math.Expm1(-float64(min(dt, .05)) / .28))
}

func (r *Renderer) drawThresholds(s protocol.Snapshot, listener protocol.Vec2) {
	var gain float32
	var source, spread protocol.Vec2
	for _, h := range s.Thresholds {
		room := r.dungeon.Room(h.Room)
		if !h.Horde || room == nil || room.Visited {
			continue
		}
		for _, e := range r.dungeon.Neighbors(h.Room) {
			neighbor := r.dungeon.Room(e.To)
			if !neighbor.Visited {
				continue
			}
			g := r.dungeon.Opening(e)
			if v := approach(g, r.dungeon.Corridors[e.Corridor], neighbor.Bounds, listener); v > gain {
				gain = v
				source = g.Position.Add(g.Inward.Mul(1.4)).Sub(listener)
				spread = g.Inward.Perp().Mul(g.Width * .32)
			}
		}
	}
	offset := rl.Vector3Subtract(r.camera.Position, r.camera.Target)
	right := protocol.Vec2{X: offset.Z, Y: -offset.X}.Normalize()
	var roar float32
	pan := float32(.5)
	for _, e := range s.Enemies {
		if !e.Dead && e.Kind == protocol.ExplodingSkull && e.ImpactTick != 0 {
			dir := e.Position.Sub(listener)
			v := (.35 + windup(e, swarmTime(s))) * (1 - dir.Length()/18)
			if v > roar {
				roar = v
				pan = ratPan(right, dir)
			}
		}
	}
	r.rats[3].update(roar, pan)
	if gain > 0 {
		r.hordeLastTick = s.Tick
	}
	for i := range r.rats[:3] {
		voice := &r.rats[i]
		// Once the room activates the threshold disappears in one tick.
		// Release the sound in place instead of snapping it to the centre.
		// Cap the tail at five simulation ticks even if snapshots skip ahead.
		if gain == 0 && voice.playing && s.Tick-r.hordeLastTick < 5 {
			voice.mix(0, voice.pan, min(1, rl.GetFrameTime()*32))
			if voice.gain < .005 {
				voice.stop()
			}
			continue
		}
		dir := source.Add(spread.Mul(float32(i - 1)))
		level := gain
		if i != 1 {
			level *= .7 + .3*gain/hordePeakGain
		}
		pan := ratPan(right, dir)
		if level > voice.gain && voice.samples != nil {
			voice.start(pan)
			voice.mix(level, pan, hordeAttack(rl.GetFrameTime()))
		} else {
			voice.update(level, pan)
		}
	}
}

// Raylib uses 0 for hard right and 1 for hard left.
func ratPan(right, dir protocol.Vec2) float32 {
	return .5 - .42*right.Dot(dir.Normalize())
}
