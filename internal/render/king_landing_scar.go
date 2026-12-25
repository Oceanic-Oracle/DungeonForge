package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// The leap leaves a short-lived patch of frost trapped in the already
// fractured flagstones. Unlike the 20-tick strike and flying rubble, this
// residual mark stays fixed for three seconds while the boss resumes his
// chase. It is scenery only: no new hitbox, terrain collision or slow.
func landingScarWeight(age float32) float32 {
	if age < 0 || age >= config.KingLeapImpactTicks {
		return 0
	}
	const thaw = 30
	return swingEase((age+.35)/7) * (1 - swingEase((age-(config.KingLeapImpactTicks-thaw))/thaw))
}

// Use the original irregular fracture topology, never a disc or ring from
// the radius of the attack. Dark seams, sheer icy edges and transparent
// patches of glaze follow the actual broken stones. Translucent vertices
// preserve original floor texture and gradually thaw without altering it.
func (b *landingPlan) scarMesh(mesh *kingWakeFX, age float32, mode Mode, camera rl.Camera3D, origin p.Vec2) {
	mesh.count = 0
	weight := landingScarWeight(age)
	if weight <= .0001 {
		return
	}
	mesh.storage()
	floor := float32(.016)
	if mode == ModeVoxel {
		floor = -.019
	}
	// Each frost plate is distinct, angular and irregular, with several
	// muted blue facets instead of a uniform glowing patch over the room.
	for i, plate := range b.plates[:b.nPlates] {
		center := wakeVertex{worldPosition(plate.center, floor+.003), wakeColor(0x9ec9dc, weight*(.51+.055*float32(plate.shade)))}
		var corners [5]wakeVertex
		for j, q := range plate.corners {
			at := mixFloor(plate.center, q, .94+.045*kingSin(float32(i*5+j)*2.1))
			corners[j] = wakeVertex{worldPosition(at, floor), wakeColor(0x76a8c4, .135*weight)}
		}
		for j := range corners {
			n := (j + 1) % 5
			facet := center
			facet.color = wakeColor(0x9ec9dc+uint32((i+j)%3)*0x040505, weight*(.51+.055*float32(plate.shade)))
			// A broken plate has a fine, dark fracture into the centre
			// of its frost, visible right through the blue glaze.
			q := corners[j].pt
			t := corners[n].pt
			mid := rl.Vector3Lerp(q, t, .44)
			mid.Y += .0015
			edge := wakeVertex{mid, wakeColor(0x6292ad, .20*weight)}
			mesh.tri(facet, corners[j], edge)
			mesh.tri(facet, edge, corners[n])
			if (i+j)%4 == 0 {
				lineA := rl.Vector3Lerp(q, center.pt, .14)
				lineB := rl.Vector3Lerp(q, center.pt, .87)
				lineA.Y += .004
				lineB.Y += .004
				width := rl.Vector3Normalize(rl.Vector3CrossProduct(rl.Vector3Subtract(lineA, lineB), v3(0, 1, 0)))
				width = rl.Vector3Scale(width, .014*weight)
				color := wakeColor(0x284456, .51*weight)
				mesh.tri(wakeVertex{lineA, color}, wakeVertex{rl.Vector3Add(lineB, width), color}, wakeVertex{rl.Vector3Subtract(lineB, width), wakeColor(0x284456, .04*weight)})
			}
		}
	}
	// Feathered icy rims lie just along the deep irregular cracks, where
	// the impact split the stone. The dark core remains when flying chips
	// are gone; its width and frost alpha soften toward the end of thaw.
	for i, f := range b.faults[:b.nFaults] {
		width := .58 + .35*weight
		l, r := f.lipA.Mul(width), f.lipB.Mul(width)
		cols := [7]wakeVertex{}
		colors := [7]uint32{0x6aabc8, 0x98cbdc, 0x17242e, 0x111d29, 0x182b37, 0x80bcd9, 0x5c9ab7}
		alphas := [7]float32{0, .49, .85, .91, .85, .37, 0}
		ratios := [7]float32{-1, -.73, -.31, 0, .31, .70, 1}
		var right [7]wakeVertex
		for j := range cols {
			col := wakeColor(colors[j], alphas[j]*weight)
			h := floor + .006
			if j >= 2 && j <= 4 {
				h -= .002
			}
			cols[j] = wakeVertex{worldPosition(f.a.Add(l.Mul(ratios[j])), h), col}
			right[j] = wakeVertex{worldPosition(f.b.Add(r.Mul(ratios[j])), h), col}
		}
		for j := 0; j < len(cols)-1; j++ {
			mesh.quad(cols[j], cols[j+1], right[j+1], right[j])
		}
		// Sparse embedded little shards have tiny vertical facets. They
		// catch cold light at uneven spots, rather than forming an arc.
		if i%3 == 0 {
			anchor := mixFloor(f.a, f.b, .32+.24*kingSin(float32(i)*2.2))
			width := min(l.Length(), r.Length()) * .55
			along := f.b.Sub(f.a).Normalize()
			side := along.Perp().Mul(width)
			peak := wakeVertex{worldPosition(anchor, floor+.06*weight), wakeColor(0xc8efff, .74*weight)}
			base := [3]wakeVertex{{worldPosition(anchor.Add(side), floor+.008), wakeColor(0x7bb5db, .33*weight)}, {worldPosition(anchor.Sub(side), floor+.008), wakeColor(0x5f93bb, .33*weight)}, {worldPosition(anchor.Add(along.Mul(width*1.1)), floor+.008), wakeColor(0x76b7d7, .26*weight)}}
			for j := range base {
				mesh.tri(peak, base[j], base[(j+1)%3])
			}
		}
	}
	b.scarMist(mesh, age, weight, camera, origin, floor)
}

// Cold vapor curls very low above the scar after the impact dust settles.
// Each wisp remains inside a cached wall/prop-clipped puff trajectory;
// no emitter queue, movement with the boss, or animation history.
func (b *landingPlan) scarMist(mesh *kingWakeFX, age, weight float32, camera rl.Camera3D, origin p.Vec2, floor float32) {
	mistWeight := weight * swingEase((age-7)/10)
	if mistWeight <= .0001 {
		return
	}
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, worldPosition(origin, .15)))
	right := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
	if rl.Vector3LengthSqr(right) < .1 {
		right = v3(1, 0, 0)
	}
	up := rl.Vector3Normalize(rl.Vector3CrossProduct(eye, right))
	for i, puff := range b.puffs[:b.nPuffs] {
		phase := age*.037 + float32(i)*.328 + puff.delay*.23
		u := phase - float32(math.Floor(float64(phase)))
		at := mixFloor(puff.start, puff.end, .12+.75*u)
		center := worldPosition(at, floor+.095+.095*kingSin(math.Pi*u))
		size := .16 + .15*u
		alpha := .27 * mistWeight * kingSin(math.Pi*u)
		core := wakeVertex{center, wakeColor(0xb7dbe8, alpha)}
		rim := [6]wakeVertex{}
		for j := range rim {
			theta := float32(j)*math.Pi/3 + float32(i)*.43 + u*.36
			dx := kingCos(theta) * size * (1 + .09*kingSin(float32(j+i)*1.17))
			dy := kingSin(theta) * size * .38
			v := rl.Vector3Add(center, rl.Vector3Add(rl.Vector3Scale(right, dx), rl.Vector3Scale(up, dy)))
			v.Y = max(floor+.018, v.Y)
			rim[j] = wakeVertex{v, wakeColor(0x769db4, 0)}
		}
		for j := range rim {
			mesh.tri(core, rim[j], rim[(j+1)%6])
		}
	}
}
