package render

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"time"
)

const gatePart = 8 + d.PoolLayouts

func carveGate(kit []carving) {
	b, disk, crystal := &kit[gatePart], &kit[gatePart+1], &kit[gatePart+2]
	pt := func(a float64, r, y float32) point3 { u := radial(a); return v3(u.X*r, y, u.Z*r) }
	const step = math.Pi / 12
	for j := range 24 {
		a := float64(j) * step
		for i := range 4 {
			a0 := a + float64(i)*step/4
			disk.face(0x4477ff, v3(0, .134, 0), pt(a0, 1.228, .134), pt(a0+step/4, 1.228, .134))
		}
		k, l := a+.009, a+step-.009
		b.sheet(0x302a49, pt(k, 1.67, .02), pt(l, 1.67, .02), pt(l, 1.61, .17), pt(k, 1.61, .17))
		b.sheet([]uint32{0x534969, 0x443f5b, 0x5c526e}[j%3], pt(k, 1.61, .17), pt(l, 1.61, .17), pt(l, 1.22, .17), pt(k, 1.22, .17))
		for _, radius := range []float32{1.23, 1.57} {
			b.spine(0xc39659, .032, pt(k, radius, .179), pt(l, radius, .179))
		}
		mid := a + step/2
		b.spine(0x70dae3, .021, pt(mid-.053, 1.46, .18), pt(mid, 1.32, .18), pt(mid+.056, 1.48, .18))
		if j%6 == 0 {
			at := pt(mid, 1.51, .18)
			b.form(0x39314e, at, section{0, .23, .23, 0}, section{.23, .14, .14, 0}, section{.38, .21, .21, 0})
			b.rod(0xcf9d64, pt(mid, 1.51, .49), pt(mid, 1.51, .56), .21, .22, 7)
		}
	}
	// The gate's local XZ plane stands upright, with +Y facing the room.
	for _, side := range []float32{-1, 1} {
		x := side * 1.12
		b.box(0x37334d, v3(x, .098, 1.42), .46, .36, .63)
		b.box(0x766073, v3(x, .13, 1.61), .65, .53, .18)
		b.box(0xb78a52, v3(x, .13, 1.52), .58, .44, .049)
		b.box(0x76ceee, v3(x, .288, 1.34), .074, .042, .24)
	}
	crystal.form(0x73c7ff, point3{}, section{-.26, .01, .01, 0}, section{-.04, .148, .148, 0}, section{.03, .15, .15, 0}, section{.31, .014, .014, 0})
}

func portalCharge(s p.Snapshot, id p.RoomID) (float32, uint64) {
	for _, room := range s.Rooms {
		if room.ID == id && room.PortalReadyTick > s.Tick {
			remaining := room.PortalReadyTick - s.Tick
			return 1 - min(1, float32(remaining)/config.PortalWarmupTicks), remaining
		}
	}
	return 1, 0
}

func (r *Renderer) drawPortal(room *d.Room, s p.Snapshot, rig carvedRig) {
	t := float32(swarmTime(s)) / p.TickRate
	wall := r.dungeon.PortalWall(room)
	pos := r.dungeon.PortalPosition(room)
	base := rl.MatrixMultiply(rl.MatrixScale(1, 1, 1.22), jointAt(worldPosition(wall, 2.08), 0, math.Pi/2))
	active := s.ActivePortals&(1<<room.Portal) != 0
	charge, remaining := portalCharge(s, room.ID)
	if !active {
		if remaining == 0 {
			charge = 0
		} else {
			charge = animStep(charge + float32(swarmTime(s)-float64(s.Tick))/config.PortalWarmupTicks)
		}
	}
	level := 1 + charge
	rig.draw(gatePart, base, .12+.14*charge)
	r.geometry.tide(rig.parts[gatePart+1], base, t, level, 0)
	g := newLichSpellMesh(&r.kingWake, r.camera, r.dungeon, room.ID, pos, true)
	g.scene, g.mode = r.stylized, r.mode
	rim := func(a, rad, depth float32) point3 {
		return jointPoint(base, rad*animSin(a), depth, rad*animSin(a+math.Pi/2))
	}
	for j := range 4 {
		a := float32(j)*math.Pi/2 + math.Pi/24
		at := rim(a, 1.51, .79+.061*animSin(2*t+a))
		rig.draw(gatePart+2, jointAt(at, t+a, 0), level*.49)
		g.glow(at, .42, .71, .48*charge, 0x62ddff)
	}
	for i := range 26 {
		f := float32(math.Mod(float64(t)*.43+float64(i)*.618, 1))
		a := float32(i)*2.399 - t*.76 + f*.9
		at := rim(a, 1.11-.58*f, .19+f*f*level*.74)
		g.glow(at, .076, .155, charge*.96*animSin(f*math.Pi), 0xb3eeff)
	}
	if !active {
		flare := 4 * charge * (1 - charge)
		g.glow(rim(0, 0, .24), .42+charge*1.6, .56+charge*2, flare, 0x8dfaff)
	} else {
		for j := range 3 {
			var arc [16]point3
			for i := range arc {
				a := t*1.15 + float32(j)*2*math.Pi/3 + float32(i)*.107
				arc[i] = rim(a, 1.18, .225)
			}
			g.stroke(arc[:], .083, .98, 0x87f6ff, true)
		}
		g.glow(worldPosition(wall.Add(p.Vec2{Y: .72}), .16), 2.33, .68, .38, 0x6bbaff)
	}
	for _, h := range s.Players {
		if h.PortalTick == 0 || s.Tick < h.PortalTick || h.RoomID != room.ID {
			continue
		}
		u := float32(swarmTime(s)-float64(h.PortalTick)) / 19
		if u >= 0 && u < 1 {
			g.glow(worldPosition(pos, 1.05), 1.69, 3.8, .85*(1-u), 0x92eaff)
			for i := range 4 {
				g.helix(pos, .36+u*1.25, 3.1-1.6*u, t*6+float32(i)*math.Pi/2, .9*(1-u), 0xadf3ff, i)
			}
		}
	}
	g.flush()
}

type portalTransit struct {
	start, arrival    time.Time
	destination, from int
	previous          uint64
	sent              bool
}

func (v *portalTransit) request(h p.PlayerState, enabled bool, now time.Time) int {
	if !v.arrival.IsZero() {
		if now.Sub(v.arrival) > 450*time.Millisecond {
			*v = portalTransit{}
		}
		return 0
	}
	age := now.Sub(v.start)
	if v.sent && h.PortalTick != v.previous {
		v.arrival = now
	} else if age > 1500*time.Millisecond || h.Dead || !v.sent && (!enabled || h.Portal != v.from) {
		*v = portalTransit{}
	} else if !v.sent && age >= 180*time.Millisecond {
		v.sent = true
		return v.destination
	}
	return 0
}

// Close the view over the old room, then reopen over the confirmed arrival.
// No camera flight through intervening walls, even with a delayed snapshot.
func (r *Renderer) drawTransit(s p.Snapshot, h p.PlayerState) {
	if !r.InTransit() || h.Dead || s.Victory || s.Defeat {
		return
	}
	v := r.transit
	u := animStep(float32(time.Since(v.start).Seconds()) / .18)
	if !v.arrival.IsZero() {
		u = 1 - animStep(float32(time.Since(v.arrival).Seconds())/.45)
	}
	w, height := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	cx, cy := w/2, height/2
	rl.DrawRectangle(0, 0, w, height, rl.Fade(rgb(0x0b102b), u))
	t := float32(time.Since(v.start).Seconds())
	for j := range 58 {
		f := float32(math.Mod(float64(j)*.618+float64(t)*1.3, 1))
		a := float32(j)*2.399 + t*.8
		d := rl.Vector2{X: animSin(a), Y: animSin(a + math.Pi/2)}
		rad := float32(height) * (.057 + f*f*.9) * (1 - .68*u)
		start := rl.Vector2Add(rl.Vector2{X: float32(cx), Y: float32(cy)}, rl.Vector2Scale(d, rad))
		rl.DrawLineEx(start, rl.Vector2Add(start, rl.Vector2Scale(d, rad*.17)), 1.6, rl.Fade(rgb(0x8beaff), u*animSin(f*math.Pi)))
	}
	rl.DrawCircleGradient(cx, cy, float32(height)*.34, rl.Fade(rgb(0x7151ce), u*.82), rl.Fade(rgb(0x251a61), 0))
	rl.DrawCircleGradient(cx, cy, float32(height)*.11, rl.Fade(rgb(0xa6fdff), u), rl.Fade(rgb(0x5e88ff), 0))
}
