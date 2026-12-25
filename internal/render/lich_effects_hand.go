package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Analytic articulated pose over the exact server-owned travel window.
// This giant claw rises curled, spreads the four fingers and thumb in
// anticipation, then reaches/grasps while its center follows the locked
// contact path. The eight-tick post-contact tail is purely dissolution.
// No per-frame particle cache, no fake telegraph strip or damage circle.
type lichHandFrame struct {
	center, forward                                         p.Vec2
	height, scale, pitch, roll, curl, spread, alpha, travel float32
	active                                                  bool
}

func lichHandPose(hand *p.LichHandState, now float64) (f lichHandFrame, ok bool) {
	if hand == nil || hand.Start >= hand.Release || hand.Release >= hand.Finish || hand.Finish > hand.End || now < float64(hand.Start) || now >= float64(hand.End) {
		return f, false
	}
	f.center = config.LichHandPosition(hand, now)
	f.forward = hand.Target.Sub(hand.Origin).Normalize()
	if f.forward.Dot(f.forward) < .9 {
		f.forward = p.Vec2{Y: 1}
	}
	f.scale = float32(config.LichGraspRadius)
	f.height = 1.42
	f.pitch = .18
	f.spread = 1
	f.alpha = .995
	// A modest handed wrist turn per actual lane gives parallel hands
	// distinct physical articulation without changing their trajectories.
	rollSign := float32(1)
	if kingSin(hand.Origin.X*2.7+hand.Origin.Y*1.9) < 0 {
		rollSign = -1
	}
	f.roll = .08 * rollSign
	f.active = now >= float64(hand.Release) && now <= float64(hand.Finish)
	if now < float64(hand.Release) {
		u := lichFraction(now, hand.Start, hand.Release)
		rise := swingEase(min(1, u*2.35))
		open := swingEase(u)
		f.scale *= .64 + .36*rise
		f.height = .52 + .90*rise
		f.pitch = .84*(1-open) + .18
		f.roll = (.16*(1-open) + .08) * rollSign
		f.curl = .96 - .85*open
		f.spread = .34 + .66*open
		f.alpha = .12 + .875*rise
	} else if f.active {
		u := lichFraction(now, hand.Release, hand.Finish)
		// Fully open on release, then a decisive, earlier clawing
		// motion as the wrist rolls through the striking trajectory.
		close := swingEase(min(1, u*1.35))
		f.height = 1.42 + .23*kingSin(math.Pi*u) - .23*close
		f.pitch = .18 + .22*kingSin(math.Pi*u) - .38*close
		f.roll = (.08 + .22*kingSin(math.Pi*u) - .12*close) * rollSign
		f.curl = .11 + .82*close
		f.spread = 1 - .49*close
		f.travel = f.center.Distance(hand.Origin)
	} else {
		u := lichFraction(now, hand.Finish, hand.End)
		v := swingEase(u)
		f.height = 1.19 - .63*v
		f.pitch = -.20 - .15*v
		f.roll = (-.04 - .08*v) * rollSign
		f.curl = .93 + .13*v
		f.spread = .51 - .21*v
		f.alpha = .995 * (1 - v)
		f.scale *= 1 - .10*v
		f.travel = f.center.Distance(hand.Origin)
	}
	return f, true
}

// Local +Z points along the actual lunge. The normalization keeps even
// spread fingertips within the 0.95 m physical contact radius. Their
// solid shaft thickness is an additional <=0.11 m, not an attack zone.
func (f lichHandFrame) point(local point3) point3 {
	sn, cs := kingSin(f.pitch), kingCos(f.pitch)
	y := local.Y*cs + local.Z*sn
	z := (local.Z*cs - local.Y*sn) * 1.04
	x := local.X * 1.13
	rsn, rcs := kingSin(f.roll), kingCos(f.roll)
	x, y = x*rcs-y*rsn, x*rsn+y*rcs
	if rad := float32(math.Sqrt(float64(x*x + z*z))); rad > .83 {
		x *= .83 / rad
		z *= .83 / rad
	}
	offset := f.forward.Mul(z * f.scale).Add(f.forward.Perp().Mul(x * f.scale))
	return worldPosition(f.center.Add(offset), max(.04, f.height+y*f.scale))
}

// Faceted bone cortices with bulged ends and narrow shafts, not glowing
// sausages: four-sided sections use a bright dorsal face, lavender sides
// and deep violet undersides. Each joint follows its neighbor exactly;
// the silhouette and gaps are readable from the actual overhead camera.
func (g *lichSpellMesh) graspBone(a, b point3, root, tip, alpha float32) {
	d := rl.Vector3Subtract(b, a)
	if rl.Vector3LengthSqr(d) < .0004 || root <= 0 || alpha <= .005 {
		return
	}
	axis := rl.Vector3Normalize(d)
	side := rl.Vector3Normalize(rl.Vector3CrossProduct(axis, v3(0, 1, 0)))
	if rl.Vector3LengthSqr(side) < .1 {
		side = v3(1, 0, 0)
	}
	up := rl.Vector3Normalize(rl.Vector3CrossProduct(side, axis))
	if up.Y < 0 {
		up = rl.Vector3Scale(up, -1)
	}
	at := func(c point3, w float32) [4]point3 {
		return [4]point3{rl.Vector3Add(c, rl.Vector3Scale(side, w)), rl.Vector3Add(c, rl.Vector3Scale(up, w*.83)), rl.Vector3Subtract(c, rl.Vector3Scale(side, w)), rl.Vector3Subtract(c, rl.Vector3Scale(up, w*.77))}
	}
	// Real cortical geometry: narrow dark sockets at each end, a
	// raised knuckle, pinched shaft and a smaller distal joint. Separate
	// colored rings make the phalanges visibly segmented at game zoom,
	// instead of one unshaded white glove silhouette.
	rows := [5][4]point3{
		at(a, root*.72),
		at(lichMix3(a, b, .19), root),
		at(lichMix3(a, b, .54), .62*max(root, tip)),
		at(lichMix3(a, b, .82), max(tip*.97, root*.50)),
		at(b, tip*.80),
	}
	// Two visible dorsal facets differ in value and hue, while the
	// lower cortical faces and recessed joints retain dark violet.
	// Cull back cortex analytically in the general translucent pass.
	joint := [4]uint32{0x765781, 0x68486f, 0x593a64, 0x44304e}
	knuckle := [4]uint32{0xe6d4b8, 0xc0adcc, 0x93749d, 0x624765}
	shaft := [4]uint32{0xcfc0a7, 0xa790b9, 0x785981, 0x533b60}
	distal := [4]uint32{0xd7c6ad, 0xb7a2c2, 0x84648e, 0x5e4465}
	colors := [5][4]uint32{joint, knuckle, shaft, distal, joint}
	if tip < .018 {
		colors[4] = [4]uint32{0xf0dfc9, 0xcdb6d2, 0x997aa1, 0x795b83}
	}
	view := rl.Vector3Subtract(g.camera.Position, lichMix3(a, b, .5))
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		out := rl.Vector3Add(rl.Vector3Subtract(rows[0][i], a), rl.Vector3Subtract(rows[0][j], a))
		if rl.Vector3DotProduct(view, out) > 0 {
			for k := 0; k < len(rows)-1; k++ {
				c, d := colors[k][i], colors[k+1][i]
				g.quad(lichV(rows[k][i], c, alpha), lichV(rows[k][j], c, alpha), lichV(rows[k+1][j], d, alpha), lichV(rows[k+1][i], d, alpha))
			}
		}
		if rl.Vector3DotProduct(view, axis) < 0 {
			g.tri(lichV(a, 0x684770, alpha), lichV(rows[0][j], joint[i], alpha), lichV(rows[0][i], joint[i], alpha))
		} else {
			end := colors[len(rows)-1][i]
			g.tri(lichV(b, end, alpha), lichV(rows[4][i], end, alpha), lichV(rows[4][j], end, alpha))
		}
	}
}

func (g *lichSpellMesh) graspHand(hand *p.LichHandState, now float64) {
	f, ok := lichHandPose(hand, now)
	if !ok || f.alpha < .008 {
		return
	}
	bone := func(a, b point3, w, x float32) {
		g.graspBone(f.point(a), f.point(b), w*f.scale*1.17, x*f.scale*1.17, f.alpha)
	}
	// Two wrist bones + a wedge of carpals. The metacarpals fan from
	// the wrist in four separate thick ridges, leaving visible gaps.
	bone(v3(-.18, 0, -.84), v3(-.24, .015, -.42), .095, .145)
	bone(v3(.18, 0, -.84), v3(.24, .015, -.42), .09, .135)
	bone(v3(-.28, .01, -.40), v3(.28, .016, -.38), .117, .106)
	// Wide cluster of interlocked carpals across the wrist/palm heel;
	// angular top planes make this read as a real bony hand at game zoom.
	plate := [6]point3{v3(-.28, .05, -.50), v3(.28, .05, -.48), v3(.39, .045, -.26), v3(.23, .055, -.13), v3(-.21, .055, -.12), v3(-.40, .045, -.25)}
	crest := f.point(v3(0, .19, -.32))
	for i, q := range plate {
		c := uint32(0xb8a5ba)
		if i%2 == 0 {
			c = 0x886b97
		}
		g.tri(lichV(f.point(q), c, f.alpha), lichV(f.point(plate[(i+1)%len(plate)]), c, f.alpha), lichV(crest, 0xe2cfb7, f.alpha))
	}
	roots := [4]struct{ x, z, length, splay float32 }{{-.43, .105, .60, -.15}, {-.145, .185, .70, -.035}, {.155, .145, .65, .055}, {.425, .02, .54, .18}}
	for i, root := range roots {
		knuckle := v3(root.x, .04, root.z)
		base := v3(root.x*.47, .005, -.395+.035*float32(i))
		bone(base, knuckle, .105, .115)
		q := knuckle
		for j, length := range [...]float32{.41, .34, .25} {
			flex := f.curl*[3]float32{.43, 1.13, 1.72}[j]*(.92+.045*float32(i)) - .105
			next := v3(q.X+f.spread*root.splay*length*1.6, q.Y-root.length*length*kingSin(flex), q.Z+root.length*length*kingCos(flex))
			width := [3]float32{.112, .083, .061}[j]
			end := [3]float32{.083, .062, .010}[j]
			bone(q, next, width, end)
			q = next
		}
	}
	// Real opposable thumb: its two curved segments swing in toward
	// the fingertips rather than making a fifth parallel finger.
	thumb0 := v3(-.27, -.015, -.34)
	thumb1 := v3(-.57-.14*f.spread, -.02-.11*f.curl, -.10)
	thumb2 := v3(-.62-.10*f.spread, -.075-.20*f.curl, .19+.12*f.spread)
	thumb3 := v3(-.45-.18*f.spread, -.12-.25*f.curl, .39+.06*f.spread)
	bone(thumb0, thumb1, .115, .096)
	bone(thumb1, thumb2, .100, .071)
	bone(thumb2, thumb3, .072, .009)
	// The broken wrist dissolves into two concise trailing specters.
	// During the lunge their centerlines NEVER precede the real path.
	// No extra bright projectiles, perimeter indicator or floor decal.
	trail := min(float32(.76), f.travel)
	for _, side := range [...]float32{-.14, .14} {
		wrist := f.point(v3(side, 0, -.81))
		var path [6]point3
		for i := range path {
			u := float32(i) / float32(len(path)-1)
			drift := f.forward.Mul(-trail * u)
			if now < float64(hand.Release) {
				// A dark rising curl during conjure, not a future path.
				drift = f.forward.Mul(-.06 * u)
			}
			path[i] = rl.Vector3Add(wrist, worldPosition(drift.Add(f.forward.Perp().Mul(.12*side*kingSin(u*7))), -.32*u-.13*kingSin(math.Pi*u)))
		}
		g.stroke(path[:], .112*f.scale, f.alpha*.51, 0x8958bb, true)
	}
}

// v47 carries the complete independent path list, including its legacy
// primary member. Never render Hand twice or invent an unadvertised flank.
func (g *lichSpellMesh) graspHands(k *p.LichState, now float64) {
	if k == nil {
		return
	}
	if len(k.Hands) > 0 {
		for i := range k.Hands {
			g.graspHand(&k.Hands[i], now)
		}
		return
	}
	g.graspHand(k.Hand, now)
}
