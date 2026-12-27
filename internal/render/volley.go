package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func frameTime(s p.Snapshot) float32 { return float32(s.Tick)/p.TickRate + s.FrameOffset }

type skillFrame struct {
	castSockets map[p.EntityID]cast46Sockets
	castHistory map[p.EntityID]p.Area // short-lived owner gestures; independent of changes to spell geometry

	shields  shieldMarks
	fire     *flameBatch
	aura     armorFire
	embers   fireHistory
	swords   map[p.EntityID]*swordSwing
	swordTip point3
	snapshot p.Snapshot
	landed   []p.Area
}

// A rain zone leaves the simulation on the final damage tick. Keep only
// its cosmetic aftermath. Never copy it back into a gameplay snapshot.
func (f *skillFrame) update(s p.Snapshot) {
	clear(f.castSockets)
	f.swordTip = point3{}
	prev := f.snapshot
	f.observeCasts46(s, prev)
	if f.aura.update(prev, s) {
		f.embers = fireHistory{}
	}
	f.snapshot = s
	if prev.Training.Epoch != s.Training.Epoch || prev.RunID != s.RunID || s.Tick < prev.Tick {
		f.embers = fireHistory{}
		f.shields = nil
		f.shields.update(s)
		f.landed = nil
		return
	}
	f.shields.update(s)
	if prev.Tick == s.Tick {
		return
	}
	keep := f.landed[:0]
	for _, a := range f.landed {
		if frameTime(s) < a.Until+.68 {
			keep = append(keep, a)
		}
	}
	f.landed = keep
	for _, a := range prev.Areas {
		if a.Skill != p.Rain || float32(s.Tick)/p.TickRate < a.Until-.001 || frameTime(s) > a.Until+.68 {
			continue
		}
		f.landed = append(f.landed, a)
	}
}

func volleyTick(a p.Area, i int) uint64 {
	return a.CastTick + uint64(i*config.VolleyTicks)
}

func volleyTime(a p.Area, i int) float32 {
	return float32(volleyTick(a, i)) / p.TickRate
}
func arrowFlight(at point3, age, lean float32) (point3, point3) {
	t := max(0, -age)
	tip := rl.Vector3Add(at, v3(t*lean, 12*t+14*t*t, -t*3))
	return tip, rl.Vector3Normalize(v3(lean, 12+28*t, -3))
}

func drawVolley(a p.Area, now float32) {
	for v := 1; v <= a.VolleyCount; v++ {
		age := now - volleyTime(a, v)
		if age < -.42 || age >= .68 {
			continue
		}
		count := 17
		if a.StrongFinal && v == a.VolleyCount {
			count = 33
		}
		for i := 0; i < count; i++ {
			seed := i*71 + v*53 + int(a.CastTick%173)
			life := float32(.14)
			if i%3 == 0 {
				life = .68
			}
			if age >= life {
				continue
			}
			d := radial(float64(i)*2.39996 + float64(v)*1.13 + float64(a.CastTick%73))
			r := a.Radius * float32(math.Sqrt((float64(i)+.4)/float64(count)))
			pos := rl.Vector3Add(worldPosition(a.Center, .018), rl.Vector3Scale(d, r))
			tip, axis := arrowFlight(pos, age, -6+float32(seed%9)*.62)
			fade := swingEase((life - age) / .18)
			shaft := func(h float32) point3 { return rl.Vector3Add(tip, rl.Vector3Scale(axis, h*fade)) }
			rl.DrawCylinderEx(tip, shaft(.22), 0, .072*fade, 5, rgb(0xd0d5de))
			rl.DrawCylinderEx(shaft(.16), shaft(1.34), .042*fade, .034*fade, 5, rgb(0x291e1a))
			for k := 0; k < 3; k++ {
				wing := rl.Vector3Add(shaft(1.36), rl.Vector3Scale(radial(float64(seed)+float64(k)*2*math.Pi/3), .115*fade))
				rl.DrawCylinderEx(shaft(1.02), wing, .012*fade, .036*fade, 3, rgb(0xe4caa2))
			}
			rl.DrawCylinderEx(shaft(1.31), shaft(1.42), .038*fade, .022*fade, 4, rgb(0x865637))
			if age >= 0 && age < .14 {
				size := float32(count) * .003 * (1 - age/.14)
				for k := 0; k < 3; k++ {
					chip := rl.Vector3Add(pos, rl.Vector3Scale(radial(float64(seed+k*2)), age*3))
					chip.Y += age * (.14 - age) * 42
					rl.DrawCubeV(chip, v3(size, size*.7, size), rgb(0xd1ad89))
				}
			}
		}
	}
}
