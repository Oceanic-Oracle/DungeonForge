package render

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Each soul follows the same spiral from the edge of the room into the
// forming shell. Sample the trail in encounter time, including on reconnect.
func (g *lichSpellMesh) arrivalSpirits(room arrivalRoom, time float32) {
	u := room.phase
	if u <= 0 || u >= lichArrivalBurst {
		return
	}
	seed := arrivalRoomSeed(room.room.ID)
	for i := range 10 {
		h := arrivalHash(seed + uint32(i)*7919)
		finish := .46 + .24*h
		alpha := easeKing(u/.12) * (1 - easeKing((u-finish)/.06))
		if alpha < .01 {
			continue
		}
		var path [25]point3
		for j := range path {
			lag := 1 - float32(j)/float32(len(path)-1)
			t := u - lag*(.09+.04*h)
			pull := easeKing((t - .05*h) / finish)
			angle := float32(i)*2.399963 + (.5+h)*t + 5.8*pull
			dist := mixKing(5.5+6*h, .4, pull)
			height := mixKing(.45+.93*h, lichArrivalSphereY, pull) + (.28+.7*h)*kingSin(2*angle+float32(i))*kingSin(math.Pi*pull)
			path[j] = lichOffset(room.origin, angle, dist, height)
		}
		head := path[len(path)-1]
		alpha *= easeKing((rl.Vector3Distance(head, worldPosition(room.origin, lichArrivalSphereY)) - arrivalSphereRadius(u)) / .65)
		if alpha < .01 {
			continue
		}
		tint := uint32(0x80eaff)
		if i%3 == 0 {
			tint = 0xffd998
		}
		g.stroke(path[:], .21, .41*alpha, 0x7555ff, true)
		g.stroke(path[:], .039, .92*alpha, tint, true)
		g.glow(head, .47, .47, .66*alpha, 0x7261ff)
		g.glow(head, .19, .19, .94*alpha, tint)
		g.shard(head, rl.Vector3Subtract(head, path[len(path)-2]), .064, .28, alpha, lichFXWhite)
	}
}

// The twelve points of the seal break free, keeping their orientation
// at the instant of release before tumbling into the outgoing smoke.
func (g *lichSpellMesh) arrivalFragments(room arrivalRoom, time float32) {
	b := (room.phase - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b <= 0 || b >= .79 {
		return
	}
	center := worldPosition(room.origin, lichArrivalSphereY)
	eye, right, up := g.cameraAxes(center)
	seed := arrivalRoomSeed(room.room.ID)
	for i := range 24 {
		h := arrivalHash(seed + uint32(i)*73)
		a := float32(i/2)*math.Pi/6 - .57*time + b*(.75+h)
		radial := rl.Vector3Add(rl.Vector3Scale(right, kingCos(a)), rl.Vector3Scale(up, kingSin(a)))
		distance := 1.4 + (3.1+3.4*h)*b*(2-b)
		pos := rl.Vector3Add(center, rl.Vector3Scale(radial, distance))
		pos = rl.Vector3Add(pos, rl.Vector3Scale(eye, b*(h*4-1)))
		pos.Y -= 2.2 * b * b
		power := easeKing(b/.055) * (1 - easeKing((b-.16)/.63)) * easeKing(pos.Y/.55)
		if power <= .003 {
			continue
		}
		axis := rl.Vector3Add(radial, rl.Vector3Scale(up, kingSin(h*6+11*b)))
		tint := uint32(0xffc364)
		if i%2 == 1 {
			tint = 0x77caff
		}
		g.shard(pos, axis, .055+.047*h, .23+.24*h, power, tint)
		g.glow(pos, .26, .26, .42*power, tint)
	}
}

// Unfurl two fans of torn spectral feathers from just behind the shoulders.
// Project their spread across the view, but sweep the tips back in depth
// and let the lower plumes lag the leading edge as the figure rises.
func (g *lichSpellMesh) arrivalWings(room arrivalRoom, time float32) {
	b := (room.phase - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b <= 0 || b >= 1 {
		return
	}
	center := worldPosition(room.origin, 1.84)
	// Match the camera's horizontal axis, including at the edges of
	// the view, where facing the lens directly would tilt the entire fan.
	_, right, _ := g.cameraAxes(g.camera.Target)
	back := v3(right.Z, 0, -right.X)
	for _, side := range []float32{-1, 1} {
		for i := 0; i < 13; i++ {
			f := float32(i) / 12
			spread := easeKing((b - .13*f) / .30)
			fade := easeKing((b - .47 - .10*f) / (.53 - .10*f))
			alpha := spread * (1 - fade)
			if alpha < .008 {
				continue
			}
			// Curved leading edge, fluted trailing edge and separated tips.
			span := (3.5 - 1.6*f + .23*kingSin(float32(i)*4.7)) * spread
			rise := 1.86 - 3.8*f + .21*kingSin(float32(i)*2.8)
			edge := arrivalTint(0x86eeff, 0xd78aff, f)
			// The first downstroke sheds the trailing edges.
			beat := easeKing((b - .39 - .11*f) / .43)
			var last [5]wakeVertex
			for j := 0; j <= 16; j++ {
				v := float32(j) / 16
				arc := kingSin(v * math.Pi)
				wave := kingSin(9*v + f*7 - 10*time + side*.27)
				x := .26 + (span+.9*fade)*v + .32*arc
				z := .23 + .66*arc + v*(.29-.82*f) + .18*wave*v
				y := 1.68 + .72*spread + rise*v*v*spread + (.64-1.04*f)*arc + .18*v*wave - beat*(.47+v*(.95-f))
				at := rl.Vector3Add(v3(center.X, y, center.Z), rl.Vector3Add(rl.Vector3Scale(right, side*x), rl.Vector3Scale(back, z)))
				cross := rl.Vector3Add(v3(0, 1, 0), rl.Vector3Scale(right, side*(.35-rise*v*.56)))
				width := (.15 + .34*arc) * (.76 + .23*wave) * (1 - v*v*v)
				power := alpha * easeKing(v/.22) * (1 - easeKing((v-.81)/.19)) * (1 - .28*f)
				if i%2 != 0 {
					power *= .76
				}
				point := func(d float32, tint uint32, a float32) wakeVertex {
					return lichV(rl.Vector3Add(at, rl.Vector3Scale(cross, d*width)), tint, power*a)
				}
				if j == 14 && beat > 0 {
					shard := rl.Vector3Add(at, v3(side*fade, 1.9*fade, 0))
					g.shard(shard, cross, .057, .27, beat*alpha, edge)
					g.glow(shard, .18, .18, .52*beat*alpha, edge)
				}
				row := [5]wakeVertex{
					point(-1, 0x421596, 0), point(-.19, 0x170a39, .93),
					point(.14, 0x7647ff, .94), point(.30, edge, .96), point(1, 0x4131ba, 0),
				}
				if j > 0 {
					for k := range 4 {
						g.quad(last[k], last[k+1], row[k+1], row[k])
					}
				}
				last = row
			}
		}
	}
}
