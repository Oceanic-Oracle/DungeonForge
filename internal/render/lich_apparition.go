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

// At the rupture, souls break out of the crypt floor and spiral upward.
func (g *lichSpellMesh) arrivalSoulPillars(room arrivalRoom, time float32) {
	b := (room.phase - lichArrivalBurst) / (1 - lichArrivalBurst)
	if b <= 0 || b >= 1 {
		return
	}
	for i := range 12 {
		seed := arrivalHash(uint32(i)*233 + arrivalRoomSeed(room.room.ID))
		u := easeKing((b - .11*seed) / .53)
		alpha := easeKing(b/.12) * (1 - easeKing((b-.41-.15*seed)/.44))
		if alpha <= .004 {
			continue
		}
		var path [16]point3
		for j := range path {
			f := float32(j) / float32(len(path)-1)
			v := u * f
			angle := float32(i)*2.39996 + .94*v + .13*kingSin(6*v+seed*3+time*4)
			dist := (.7+1.9*seed)*(.45+.55*u) + .36*kingSin(4*v)
			path[j] = lichOffset(room.origin, angle, dist, .08+(2.6+1.9*seed)*v+.92*b*b)
		}
		tint := arrivalTint(0x71ffe4, 0xc17bff, seed)
		g.stroke(path[:], .21, alpha*.50, tint, true)
		g.stroke(path[:], .045, alpha*.94, lichFXWhite, true)
		tip := path[len(path)-1]
		g.glow(tip, .26, .42, .71*alpha, tint)
		g.shard(tip, v3(0, 1, 0), .08, .33, alpha, tint)
	}
}
