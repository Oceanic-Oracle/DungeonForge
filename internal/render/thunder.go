package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"math/rand/v2"
)

func drawThunder(e protocol.EnemyState, a protocol.TraitArea, s protocol.Snapshot, voxel bool) {
	tick := swarmTime(s)
	if tick < float64(a.Start) {
		return
	}
	age := float32(tick - float64(a.Until))
	locked := a.Locked && tick >= float64(a.Start+config.MarkAim)
	center := worldPosition(a.Position, .14)
	ice := rgb(0x75eeff)
	rng := rand.New(rand.NewPCG(uint64(a.Source), a.Start))
	// Draw the charged shaft and the snap of the luminous string in the
	// weapon's local frame, including the first two ticks after release.
	draw := float32(tick-float64(a.Start)) / config.MarkAim
	if draw < 1.12 {
		yaw := float32(math.Atan2(float64(e.Aim.X-e.Position.X), float64(e.Aim.Y-e.Position.Y)))
		base := worldPosition(e.Position, 0)
		side, height, reach := float32(-.355), float32(.89), float32(.94)
		if voxel {
			side, height, reach = .48, 1.05, .42
		}
		tension := min(1, draw*1.6) * min(1, (1.12-draw)/.12)
		nock := modelPoint(base, yaw, side, height, reach-.38-.47*tension)
		for _, sign := range []float32{-1, 1} {
			limb := modelPoint(base, yaw, side+sign*.46, height, reach-.38)
			if voxel {
				limb = modelPoint(base, yaw, side, height+sign*.55, 0)
			}
			arc := rl.Vector3Lerp(limb, modelPoint(base, yaw, side, height, reach), float32(math.Mod(tick*.17, 1)))
			sparks(arc, tick, .27)
			rl.DrawCylinderEx(limb, nock, .012, .014, 4, ice)
		}
		tip := modelPoint(base, yaw, side, height, reach+max(0, draw-1)*7)
		rl.DrawCylinderEx(nock, tip, .019, .03, 5, rl.White)
		sparks(tip, tick, .68)
	}
	if age < config.StormDuration {
		ring(a.Position, .115, config.StormRadius, rl.Fade(rgb(0x86b9ff), .72))
		for j := range 48 {
			dir := radial(float64(j) * math.Pi / 24)
			rim := rl.Vector3Add(center, rl.Vector3Scale(dir, config.StormRadius))
			rl.DrawCylinderEx(rim, rl.Vector3Subtract(rim, rl.Vector3Scale(dir, .19)), .023, .008, 4, rl.Fade(ice, .57))
		}
	}
	for _, b := range a.Strikes {
		if tick < float64(b.Warn) {
			continue
		}
		t := float32(tick - float64(b.Hit))
		if t < 0 {
			left := -t / config.StormWarning
			const radius = config.StormSmallRadius
			at := worldPosition(b.Position, .14)
			rl.DrawCylinder(worldPosition(b.Position, .102), radius, radius, .012, 32, rl.Fade(rgb(0x496bff), .16+.15*(1-left)))
			ring(b.Position, .16, radius*left, rl.White)
			for j := range 36 {
				angle := float64(j) * math.Pi / 18
				start := rl.Vector3Add(at, rl.Vector3Scale(radial(angle), radius))
				end := rl.Vector3Add(at, rl.Vector3Scale(radial(angle+math.Pi/18), radius))
				rl.DrawCylinderEx(start, end, .029, .023, 4, ice)
				if j%9 == 0 {
					rl.DrawCylinderEx(start, rl.Vector3Lerp(start, at, .28), .046, .006, 4, rl.White)
				}
			}
			rl.DrawSphereEx(at, .075, 4, 6, rl.White)
		} else if t < config.StormTrace {
			contact := worldPosition(b.Position, .14)
			trail := rand.New(rand.NewPCG(uint64(a.CastID), b.Hit))
			for range 9 {
				dir := radial(trail.Float64() * math.Pi * 2)
				end := rl.Vector3Add(contact, rl.Vector3Scale(dir, .2+.56*trail.Float32()))
				rl.DrawCylinderEx(contact, end, .084, .013, 4, rl.Fade(rgb(0x221737), .88*(1-t/config.StormTrace)))
				rl.DrawCylinderEx(contact, rl.Vector3Lerp(contact, end, .73), .023, .004, 4, rl.Fade(rgb(0xff9859), .91*(1-t/config.StormTrace)))
				if t < 9 {
					k := t / 9
					chip := rl.Vector3Lerp(contact, end, k*1.6)
					chip.Y += k * (1 - k) * (1 + 3*trail.Float32())
					rl.DrawCylinderEx(chip, rl.Vector3Add(chip, rl.Vector3Scale(dir, .14)), .023, .004, 4, rl.Fade(ice, 1-k))
				}
			}
		}
	}
	if age < 0 {
		// Swirling banks gather above the preview, leaving a gap over the target.
		for j := range 16 {
			k := min(1, draw)
			at := rl.Vector3Add(center, rl.Vector3Scale(radial(float64(j)*2.4+tick*.037), 2.3-.85*k+.4*rng.Float32()))
			at.Y += 3.8 + .44*rng.Float32()
			rl.DrawSphereEx(at, .42+.46*rng.Float32(), 5, 8, rl.Fade(rgb(0x575886), .16*k))
		}
		tint := rgb(0xbc91ff)
		if locked {
			tint = ice
		}
		left := min(float32(1), -age/(config.MarkTicks-config.MarkAim))
		// Broken arcs close on release. The inner circle counts down to contact.
		for i := range 72 {
			if !locked && i%18 >= 14 {
				continue
			}
			angle := (float64(i) + float64(left)*4) * math.Pi / 36
			at := func(t float64) rl.Vector3 {
				return rl.Vector3Add(center, rl.Vector3Scale(radial(t), config.ThunderRadius))
			}
			rl.DrawCylinderEx(at(angle), at(angle+.089), .026, .018, 4, tint)
		}
		if locked {
			ring(a.Position, .16, config.ThunderRadius*left, rl.White)
			for i := range 3 {
				last := center
				for j := 1; j <= 10; j++ {
					t := float32(j) / 10
					point := rl.Vector3Add(center, rl.Vector3Scale(radial(float64(i)*2.094+tick*.17+float64(t)), t*left*1.35+.09*rng.Float32()))
					point.Y += t * (1.9 + 2*(1-left))
					rl.DrawCylinderEx(last, point, .024, .012, 4, rl.Fade(ice, .93-.68*t))
					last = point
				}
			}
		} else {
			for _, h := range s.Players {
				if h.ID == a.Target {
					sparks(worldPosition(h.Position, .8), tick, .77)
				}
			}
		}
		for i := range 13 {
			dir := radial(rng.Float64() * math.Pi * 2)
			d := .55 + rng.Float32()*1.28
			last := center
			for j := 1; j <= 6; j++ {
				next := rl.Vector3Add(center, rl.Vector3Scale(dir, d*float32(j)/6))
				next.X += .22 * (rng.Float32() - .5)
				glow := 1 - float32(math.Mod(tick*.09+float64(j)/6+float64(i)*.27, 1))
				rl.DrawCylinderEx(last, next, .018, .009, 4, rl.Fade(tint, .28+.72*glow))
				if glow > .87 {
					rl.DrawSphereEx(next, .038, 4, 5, rl.White)
				}
				last = next
			}
		}
	} else if age < 28 {
		for range 21 {
			dir := radial(rng.Float64() * 2 * math.Pi)
			end := rl.Vector3Add(center, rl.Vector3Scale(dir, .3+.8*rng.Float32()))
			rl.DrawCylinderEx(center, end, .115, .008, 5, rl.Fade(rgb(0x171420), .86*(1-age/28)))
			t := age / 14
			if t < 1 {
				chip := rl.Vector3Add(center, rl.Vector3Scale(dir, t*(.7+1.3*rng.Float32())))
				chip.Y += t * (1 - t) * (1 + 3*rng.Float32())
				rl.DrawCube(chip, .045, .045+rng.Float32()*.07, .055, rl.Fade(rgb(0xb7afac), 1-t))
			}
		}
		if f := thunderFlash(age); f > 0 {
			for i := 1; i <= 5; i++ {
				rl.DrawSphereEx(center, .116*float32(i), 7, 9, rl.Fade(ice, f/float32(i)))
			}
		}
	}
}

func sparks(point rl.Vector3, tick float64, radius float32) {
	for i := range 12 {
		t := float32(1 - math.Mod(tick*.084+float64(i)*.371, 1))
		dir := radial(float64(i) * 2.4)
		dir.Y = float32(math.Cos(float64(i) * 1.33))
		tip := rl.Vector3Add(point, rl.Vector3Scale(dir, t*radius))
		rl.DrawCylinderEx(tip, rl.Vector3Add(tip, rl.Vector3Scale(dir, .119)), .023, .003, 4, rl.Fade(rl.SkyBlue, 1-t))
	}
	rl.DrawSphereEx(point, .07, 6, 8, rl.White)
}

func stormFlashes(s protocol.Snapshot, draw func(protocol.Vec2, float32, float32, uint64)) {
	tick := swarmTime(s)
	for _, a := range s.TraitAreas {
		if a.Kind != protocol.ThunderMark {
			continue
		}
		if f := thunderFlash(float32(tick - float64(a.Until))); f > 0 {
			draw(a.Position, f, 1, uint64(a.CastID))
		}
		for _, b := range a.Strikes {
			age := float32(tick - float64(b.Hit))
			if age >= 0 && age < 6 {
				draw(b.Position, 1-age/6, .48, b.Hit+uint64(a.CastID))
			}
		}
	}
}

func thunderFlash(age float32) float32 {
	if age < 0 || age >= 8 {
		return 0
	}
	return max(0, 1-age/3, .61-thunderAbs(age-4)*.21)
}

// Project the core after world-space HP bars, before the fixed HUD.
func (r *Renderer) drawLightning(s protocol.Snapshot) {
	stormFlashes(s, func(pos protocol.Vec2, fade, size float32, seed uint64) {
		rng := rand.New(rand.NewPCG(seed, 26))
		base := worldPosition(pos, .14)
		project := func(v rl.Vector3) rl.Vector2 { return rl.GetWorldToScreen(v, r.camera) }
		scale := rl.Vector2Distance(project(base), project(rl.Vector3Add(base, rl.Vector3{X: 1})))
		stroke := func(p, q rl.Vector3, w float32) {
			from, to := project(p), project(q)
			for i, m := range []float32{6, 3, 1.8, 1} {
				tint := [...]uint32{0x267dff, 0x33bfff, 0x86eeff, 0xffffff}[i]
				rl.DrawLineEx(from, to, max(1, w*scale*m*size), rl.Fade(rgb(tint), fade*[...]float32{.12, .32, .71, 1}[i]))
			}
		}
		last := base
		for i := 1; i <= 27; i++ {
			t := float32(i) / 27
			point := rl.Vector3Add(base, rl.Vector3{X: .8*t + .44*(rng.Float32()-.5), Y: t * 7, Z: .4 * (rng.Float32() - .5)})
			stroke(last, point, .048+.092*t)
			if i%4 == 2 && i > 4 {
				tip := point
				angle := rng.Float64() * math.Pi * 2
				for j := range 6 {
					next := rl.Vector3Add(tip, rl.Vector3Scale(radial(angle), .13+.2*rng.Float32()))
					next.Y = max(.16, tip.Y-.23*rng.Float32())
					stroke(tip, next, .044-.006*float32(j))
					angle += rng.Float64()*1.9 - .95
					tip = next
				}
			}
			last = point
		}
	})
}
func thunderAbs(x float32) float32 { return max(x, -x) }

func thunderSamples(stage int) []float32 {
	rng := rand.New(rand.NewPCG(26, uint64(stage)))
	samples := make([]float32, 16*blockSize)
	low := 0.
	for i := range samples {
		t := float64(i) / sampleRate
		n := 2*rng.Float64() - 1
		low = .93*low + .07*n
		switch stage {
		case 0:
			samples[i] = float32((.06+.09*t)*math.Sin(2*math.Pi*t*(310+320*t)) + .09*low)
		case 1:
			samples[i] = float32((.41*math.Sin(2*math.Pi*t*(87-34*t))+1.3*low)*math.Exp(-5*t) + .25*n*math.Exp(-60*t))
		case 3:
			samples[i] = float32((.4*math.Sin(2*math.Pi*t*(710-510*t)) + .24*n) * math.Exp(-23*t))
		case 2:
			samples[i] = float32((.32*n+.27*low)*math.Exp(-13*t) + .15*n*math.Exp(-45*math.Abs(t-.065)))
		}
	}
	return samples
}

func (r *Renderer) thunderSound(s protocol.Snapshot, listener protocol.Vec2) {
	var gain [4]float32
	var pan [4]float32
	offset := rl.Vector3Subtract(r.camera.Position, r.camera.Target)
	right := protocol.Vec2{X: offset.Z, Y: -offset.X}.Normalize()
	for _, a := range s.TraitAreas {
		if a.Kind != protocol.ThunderMark {
			continue
		}
		age := float32(swarmTime(s) - float64(a.Until))
		for _, b := range a.Strikes {
			t := swarmTime(s) - float64(b.Hit)
			if t >= 0 && t < 8 {
				dir := b.Position.Sub(listener)
				if v := .72 * (1 - dir.Length()/19); v > gain[2] {
					gain[2], pan[2] = v, ratPan(right, dir)
				}
			}
		}
		dir := a.Position.Sub(listener)
		volume := max(0, 1-dir.Length()/19)
		for i, active := range []bool{age < -config.MarkAim && age >= -config.MarkTicks, age >= 0 && age < 24, false, age >= -config.MarkAim && age < -config.MarkAim+8} {
			if active && volume > gain[i] {
				gain[i] = volume
				pan[i] = ratPan(right, dir)
			}
		}
	}
	for i, v := range gain {
		voice := &r.rats[7+i]
		if v == 0 {
			voice.cursor = 0
		}
		voice.update(v, pan[i])
	}
}
