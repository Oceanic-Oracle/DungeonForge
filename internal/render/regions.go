package render

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func regionTint(area d.Region) color.RGBA {
	switch area {
	case d.Fortress:
		return rgb(0xffdfbb)
	case d.Catacombs:
		return rgb(0xcedfb2)
	case d.Cistern:
		return rgb(0x80e4ff)
	case d.Chapel:
		return rgb(0xd8aeff)
	}
	return rl.White
}
func regionLight(area d.Region, normal point3) point3 {
	switch area {
	case d.Catacombs:
		return v3(1.38, 1.67, .66)
	case d.Cistern:
		return v3(.32, 1.72, 2.38)
	case d.Chapel:
		return v3(1.84, .77, 2.62)
	}
	return normal
}
func (r *Renderer) regionLabel(id p.RoomID) string {
	if r.dungeon == nil {
		return ""
	}
	room := r.dungeon.Room(id)
	if room == nil || !room.Visited {
		return ""
	}
	switch room.Region {
	case d.Fortress:
		return altarText("Abandoned keep", "Заброшенная крепость")
	case d.Catacombs:
		return altarText("Catacombs", "Катакомбы")
	case d.Cistern:
		return altarText("Flooded vaults", "Затопленные своды")
	case d.Chapel:
		return altarText("Profaned cathedral", "Осквернённый собор")
	}
	return ""
}

// Wall reliefs sit in the outer masonry, outside the playable footprint.
func carveRegions(voxel bool) []carving {
	kit := make([]carving, gatePart+3)
	for i := range kit {
		kit[i].voxel = voxel
	}
	const brass = 0xb88b4a
	b := &kit[0]
	b.box(0x671f22, v3(0, 1.74, 0), 1.48, 2.55, .09)
	for _, k := range []float32{-1, 1} {
		b.box(brass, v3(k*.68, 1.74, .06), .05, 2.51, .045)
		b.rod(0xcfd4d9, v3(k*.48, 1.12, .1), v3(-k*.48, 2.46, .1), .072, .016, 5)
		b.rod(brass, v3(k*.53, 1.48, .13), v3(k*.22, 1.26, .13), .04, .04, 5)
	}
	b.rod(brass, v3(0, 1.85, .13), v3(0, 1.85, .25), .29, .19, 8)
	b = &kit[1]
	b.box(0x302b26, v3(0, 1.2, 0), 1.82, 2.4, .15)
	for i := range 4 {
		y := float32(i)*.53 + .25
		b.box(0x817362, v3(0, y, .09), 1.9, .09, .38)
		for j := range 4 {
			x := (float32(j) - 1.5) * .436
			b.form(0xd7c5a0, v3(x, y, .16), section{.1, .10, .10, .02}, section{.26, .18, .16, 0}, section{.38, .14, .12, 0}, section{.43, .07, .07, 0})
			for _, k := range []float32{-1, 1} {
				b.box(0x251d19, v3(x+.073*k, y+.23, .295), .088, .094, .044)
			}
		}
	}
	b = &kit[2]
	b.box(0x122937, v3(0, 1.03, 0), 1.76, 2.1, .16)
	for i := -4; i <= 4; i++ {
		x := float32(i) * .19
		b.rod(0x527675, v3(x, 0, .12), v3(x, 2-.67*x*x, .12), .04, .06, 6)
	}
	for i := range 12 {
		a := float32(i) * math.Pi / 12
		b.rod(0x798985, v3(.91*animSin(a+math.Pi/2), 1.4+.84*animSin(a), .13), v3(.91*animSin(a+math.Pi/2+math.Pi/12), 1.4+.84*animSin(a+math.Pi/12), .13), .155, .155, 6)
	}
	b = &kit[3]
	for i := -2; i <= 2; i++ {
		x := float32(i) * .32
		y := float32(3) - x*x*2.7
		b.box([]uint32{0x924898, 0x296aae, 0xe39c4d, 0x296aae, 0x924898}[i+2], v3(x, y/2, .01), .31, y, .08)
		b.box(brass, v3(x+.16, y/2, .07), .026, y, .05)
		for j := range 3 {
			a := float32(j)*.5 + .7
			b.spine(0xefcb87, .02, v3(x-.15, a, .09), v3(x, a+.23, .09), v3(x+.15, a, .09))
		}
	}
	b.box(0xffdc92, v3(0, 1.9, .14), .09, 1.7, .1)
	b.box(0xffdc92, v3(0, 2.15, .14), .77, .09, .1)
	// Flat inlays lie below combat indicators. They carry each area into
	// the centre of the view when the camera is too close to see the walls.
	b = &kit[4]
	b.box(0x581d24, v3(0, .012, 0), 2.82, .006, 12)
	for _, k := range []float32{-1, 1} {
		b.box(0xad8346, v3(1.34*k, .017, 0), .052, .005, 12)
		b.box(0x8c6338, v3(1.17*k, .017, 0), .022, .005, 12)
		for i := -5; i <= 5; i++ {
			z := float32(i)
			b.spine(0xa77840, .017, v3(k*1.15, .019, z-.27), v3(k*.95, .019, z), v3(k*1.15, .019, z+.27))
		}
	}
	b = &kit[5]
	for _, k := range []float32{-1, 1} {
		for i := -1; i <= 1; i++ {
			x, z := 3.7*k, 3.8*float32(i)
			b.box(0x272c2a, v3(x, .012, z), 1.68, .012, 3.05)
			b.box(0x676758, v3(x, .022, z), 1.54, .01, 2.93)
			b.box(0x3b4141, v3(x, .03, z), 1.42, .005, 2.81)
			b.box(0x988768, v3(x, .036, z-.41), .13, .006, 1.35)
			b.box(0x988768, v3(x, .036, z-.69), .71, .006, .136)
			for j := range 5 {
				b.box(0x7d785e, v3(x, .036, z+.53+float32(j)*.107), .84-.04*float32(j%3), .006, .032)
			}
		}
	}
	b = &kit[6]
	for _, k := range []float32{-1, 1} {
		x := 3.65 * k
		b.box(0x163b45, v3(x, .012, 0), 1.03, .01, 13.4)
		for _, q := range []float32{-1, 1} {
			b.box(0x637b71, v3(x+q*.5, .019, 0), .075, .008, 13.45)
		}
		for i := -21; i <= 21; i++ {
			b.box(0x34494a, v3(x, .021, float32(i)*.303), .96, .008, .072)
		}
	}
	for layout := range d.PoolLayouts {
		for _, pool := range d.Pools(layout) {
			carvePool(&kit[8+layout], pool)
		}
	}
	b = &kit[7]
	// A rose window reflected in the nave.
	for i := range 12 {
		a := float64(i) * math.Pi / 6
		at := func(r float32, off float64) point3 { u := radial(a + off); return v3(u.X*r, .018, u.Z*r) }
		color := []uint32{0x62457b, 0x354e7a, 0x744463}[i%3]
		b.sheet(color, at(1.05, 0), at(2.85, .21), at(4, 0), at(2.85, -.21))
		b.spine(0xbc9258, .026, at(1.05, 0), at(2.85, .21), at(4, 0), at(2.85, -.21), at(1.05, 0))
		b.spine(0xb38b66, .029, at(4.16, 0), at(4.16, math.Pi/12), at(4.16, math.Pi/6))
	}
	carveGate(kit)
	return kit
}

func (r *Renderer) drawRegions(s p.Snapshot, hero p.PlayerState) {
	observer := spectator(s, hero)
	for _, room := range r.exploration.rooms(r.dungeon) {
		if room.Visited && room.Region != 0 && room.Bounds.Center().Distance(observer.Position) < 25 {
			r.drawRegionRoom(s, room)
		}
	}
}
func (r *Renderer) drawRegionRoom(s p.Snapshot, room *d.Room) {
	if s.King != nil || s.Lich != nil || d.BossArenaTheme(room) != "" {
		return
	}
	c := room.Bounds.Center()
	rig := rigFor(r.geometry, r.stylized, &r.geometry.regions, carveRegions, rl.MatrixIdentity())
	defer rig.finish()
	if room.Portal > 0 {
		r.drawPortal(room, s, rig)
	}
	if room.Role == d.RoleCombat && s.Curse.Room != room.ID {
		scale := room.InlayScale()
		base := modelTransform(worldPosition(c, 0), v3(1, 1, scale), 0)
		rig.draw(3+int(room.Region), base, .08)
		if room.Region == d.Cistern {
			r.geometry.tide(rig.parts[8+room.PoolLayout()], base, float32(swarmTime(s))/p.TickRate, 0, c.X*.073+c.Y*.037)
			poolRipples(room, s)
		}
	}
	for _, k := range []float32{-1, 1} {
		x := c.X + k*(c.X-room.Bounds.Min.X-2.25)
		for _, side := range []float32{-1, 1} {
			z := c.Y + side*(c.Y-room.Bounds.Min.Y-.3)
			if side < 0 && room.Portal > 0 && abs32(x-r.dungeon.PortalWall(room).X) < 2.78 {
				continue
			}
			angle := float32(0)
			if side > 0 {
				angle = math.Pi
			}
			rig.draw(int(room.Region)-1, jointAt(v3(x, 0, z), angle, 0), .16)
			if room.Region == d.Chapel {
				for i := range 5 {
					q := v3(x-.64+.32*float32(i), .05, z-side*1.68)
					rl.DrawCube(q, .28, .012, 2.1, rl.Fade(rgb([]uint32{0xaf56de, 0x5ca7ff, 0xffdb94, 0x5ca7ff, 0xaf56de}[i]), .25))
				}
			}
		}
	}
}
