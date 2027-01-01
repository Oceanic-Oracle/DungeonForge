package render

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// A weathered roof grotesque. The moving actor and architectural effigies use
// exactly the same mesh kit; only the fine heart fissure and loose grit differ.
const (
	gargBody = iota
	gargHead
	gargLeft
	gargRight
	gargLimb
	gargPaw
	gargBase
	gargVein
	gargEye
	gargCampaignBase
	gargParts
)
const (
	gStone = 0x768387
	gSlate = 0x515e65
	gLight = 0xa4a99e
	gLime  = 0x8e9790
	gShade = 0x39464d
	gMoss  = 0x697765
)

func carveGargoyleActor(voxel bool) []carving {
	kit := make([]carving, gargParts)
	for i := range kit {
		kit[i].voxel = voxel
	}
	n := 7
	if voxel {
		n = 4
	}
	body := &kit[gargBody]
	body.form(gSlate, point3{}, section{.28, .24, .25, -.08}, section{.52, .47, .41, -.09}, section{.87, .40, .34, .01}, section{1.18, .54, .35, .08}, section{1.43, .44, .28, .14}, section{1.50, .27, .25, .16})
	for _, k := range []float32{-1, 1} {
		body.form(gStone, v3(.23*k, .78, .26), section{0, .08, .08, .01}, section{.18, .21, .15, .035}, section{.49, .29, .145, .05}, section{.6, .16, .08, .01})
		for j := 0; j < 3; j++ {
			u := float32(j)
			body.spine(gLime, .024, v3(k*(.43-.04*u), 1.25-u*.13, .36), v3(k*(.28-.03*u), 1.15-u*.13, .449), v3(k*.10, 1.10-u*.1, .423))
		}
		body.form(gMoss, v3(k*.35, .87, -.08), section{0, .075, .09, 0}, section{.09, .12, .1, 0}, section{.16, .06, .065, 0})
	}
	// Roof ridge crochets run down the arched back into a hooked drain-tail.
	for j := range 5 {
		u := float32(j) / 4
		body.rod(gLime, v3(0, 1.38-.81*u, -.15-.27*u), v3(0, 1.51-.84*u, -.36-.27*u), .10-.03*u, .008, n)
	}
	body.rod(gSlate, v3(0, .60, -.32), v3(.10, .34, -.67), .15, .095, n)
	body.rod(gStone, v3(.10, .34, -.67), v3(.26, .39, -.89), .097, .058, n)
	body.rod(gLight, v3(.26, .39, -.89), v3(.33, .56, -.92), .06, .006, n)
	head := &kit[gargHead]
	head.form(gStone, point3{}, section{-.18, .23, .25, .04}, section{.01, .35, .345, .09}, section{.25, .39, .33, .06}, section{.42, .28, .21, .015}, section{.46, .11, .15, 0})
	head.form(gLime, v3(0, 0, .32), section{-.11, .16, .14, .08}, section{-.04, .25, .20, .10}, section{.08, .25, .24, .1}, section{.146, .15, .175, .07})
	head.box(gShade, v3(0, -.055, .595), .345, .045, .045)
	for _, k := range []float32{-1, 1} {
		// Wind-carved brow over a deep-set socket, blunt snout, tusk and three-step horn.
		head.rod(gShade, v3(k*.166, .177, .333), v3(k*.245, .19, .365), .102, .1, n)
		head.rod(gLight, v3(k*.08, .215, .357), v3(k*.33, .30, .286), .072, .11, n)
		head.rod(gShade, v3(k*.10, .067, .602), v3(k*.17, .08, .603), .037, .029, n)
		head.rod(gLight, v3(k*.18, -.045, .515), v3(k*.165, -.17, .54), .043, .005, n)
		head.rod(gSlate, v3(k*.24, .34, -.018), v3(k*.43, .49, -.13), .136, .09, n)
		head.rod(gLime, v3(k*.43, .49, -.13), v3(k*.46, .65, -.19), .092, .05, n)
		head.rod(gLight, v3(k*.46, .65, -.19), v3(k*.40, .77, -.155), .054, .003, n)
		head.rod(gStone, v3(k*.26, .16, .005), v3(k*.56, .35, -.055), .127, .012, n)
		kit[gargEye].rod(0xce9b64, v3(k*.18, .174, .391), v3(k*.26, .195, .377), .041, .023, n)
	}
	// Broken cusped tracery: three ribbed, triangular stone membranes meet
	// at the carpal boss; scallops alternate recesses and hanging drip points.
	for i, k := range []float32{-1, 1} {
		b := &kit[gargLeft+i]
		a := v3(0, .0, 0)
		elbow := v3(k*.42, .29, -.13)
		boss := v3(k*.73, .79, -.08)
		fingers := []point3{v3(k*1.50, .51, -.14), v3(k*1.24, -.05, -.27), v3(k*.87, -.36, -.34), v3(k*.37, -.43, -.29), v3(0, -.12, -.09)}
		b.rod(gSlate, a, elbow, .143, .113, n)
		b.rod(gStone, elbow, boss, .118, .10, n)
		b.rod(gLight, boss, v3(k*.74, 1.01, -.02), .088, .004, n)
		for j := 0; j < len(fingers)-1; j++ {
			f, next := fingers[j], fingers[j+1]
			mid := rl.Vector3Scale(rl.Vector3Add(f, next), .5)
			mid.Y += .15
			mid.Z -= .10
			c := []uint32{0x758186, 0x657277, 0x7d8786, 0x647171}[j]
			for _, tri := range [][3]point3{{boss, f, mid}, {boss, mid, next}} {
				b.face(c, tri[0], tri[1], tri[2])
				b.face(gSlate, tri[2], tri[1], tri[0])
			}
			b.rod(gLime, boss, f, .063-.007*float32(j), .014, n)
			under := rl.Vector3Lerp(boss, mid, .46)
			b.spine(gShade, .015, rl.Vector3Lerp(boss, f, .52), under, rl.Vector3Lerp(boss, next, .52))
			b.rod(gLight, f, rl.Vector3Add(f, v3(k*.033, -.097, .015)), .034, .003, n)
		}
		b.rod(gStone, boss, fingers[4], .092, .035, n)
	}
	leg := &kit[gargLimb]
	leg.form(gStone, point3{}, section{0, .12, .14, 0}, section{.22, .16, .15, 0}, section{.74, .12, .095, 0}, section{1, .087, .10, 0})
	leg.rod(gLime, v3(.026, .11, .118), v3(.037, .82, .078), .034, .017, n)
	foot := &kit[gargPaw]
	foot.form(gSlate, point3{}, section{-.035, .13, .16, .05}, section{.05, .17, .18, .07}, section{.15, .12, .12, 0})
	for j := -1; j <= 1; j++ {
		x := float32(j) * .09
		foot.rod(gLime, v3(x, .065, .14), v3(1.37*x, .023, .32-x*x*5), .052, .008, n)
	}
	base := &kit[gargBase]
	sides := 8
	if voxel {
		sides = 4
	}
	for _, tier := range []struct {
		y, h, a, b float32
		c          uint32
	}{{.005, .047, .80, .85, gSlate}, {.048, .08, .85, .77, gLime}, {.081, .155, .76, .69, gShade}, {.157, .195, .71, .76, gStone}, {.196, .235, .77, .71, gLime}} {
		base.rod(tier.c, v3(0, tier.y, 0), v3(0, tier.h, 0), tier.a, tier.b, sides)
	}
	for i := range 8 {
		a := float64(i) * math.Pi / 4
		d := radial(a)
		p := v3(d.X*.705, .122, d.Z*.705)
		base.rod(gMoss, p, rl.Vector3Add(p, v3(.018, .02, .018)), .035, .035, 4)
	}
	// A broad, closed pedestal covers the former column's full obstacle
	// footprint. The ring is thick at normal arrow height (0.65m), so there
	// is no new hole under the folded legs. This is not a permanent object
	// under an actor: it retracts into the low floor relief on waking.
	plinth := &kit[gargCampaignBase]
	for _, j := range []struct {
		y, z, r, s float32
		c          uint32
	}{
		{.00, .065, .713, .72, gShade}, {.065, .125, .72, .72, gLime}, {.125, .19, .72, .66, gStone},
		{.19, .57, .66, .66, gSlate}, {.57, .625, .66, .72, gStone}, {.625, .705, .72, .72, gLime}, {.705, .755, .72, .68, gStone},
	} {
		plinth.rod(j.c, v3(0, j.y, 0), v3(0, j.z, 0), j.r, j.s, 16)
	}
	vein := &kit[gargVein]
	vein.spine(0xc08d60, .019, v3(.19, 1.27, .456), v3(.135, 1.19, .47), v3(.19, 1.14, .466), v3(.125, 1.04, .457))
	vein.spine(gShade, .011, v3(.141, 1.19, .472), v3(.09, 1.17, .446), v3(.065, 1.12, .442))
	return kit
}

type gargPose struct{ fold, rise, flap, pitch, flight, kick, walk float32 }

func gargoylePose(e p.EnemyState, tick float64) gargPose {
	u := lichFraction(tick, e.PhaseTick, e.ImpactTick)
	a := gargPose{fold: .30, rise: 1}
	switch e.State {
	case p.GargoyleStone:
		a.fold = 1
		a.rise = 0
	case p.GargoyleWake:
		a.rise = animStep(u)
		a.fold = 1 - .70*a.rise
		a.flap = .35 * animSin(float32(math.Pi)*u)
	case p.GargoyleWing:
		a.flap = .27*animSin(u*math.Pi) - 1.0*animStep((u-.65)/.35)
		a.fold = .24 - .20*animSin(u*math.Pi)
		a.pitch = .14 * animStep(u)
	case p.GargoyleLeap:
		f := min(float32(1), max(float32(0), float32(tick-float64(e.ImpactTick)+config.GargoyleFlightTicks)/config.GargoyleFlightTicks))
		a.flight = 4 * f * (1 - f)
		a.kick = (1 - a.flight) * animSin(u*math.Pi)
		a.flap = .57 * animSin(u*math.Pi*1.5)
		a.fold = .32 - .23*a.flight
	case p.GargoyleLand:
		a.kick = 1 - animStep(u)
		a.fold = .10 + .2*animStep(u)
		a.flap = -.65 * (1 - animStep(u))
	default:
		if e.Velocity.Length() > .1 {
			a.walk = animSin(float32(math.Mod(tick, 3600)) * .27)
		}
	}
	return a
}
func gargoyleHasPlate(e p.EnemyState) bool { return e.Kind != p.Gargoyle || e.State != p.GargoyleStone }
func gargLabel(state string) string {
	switch state {
	case p.GargoyleWake:
		return altarText("Stone stirring", "Камень оживает")
	case p.GargoyleWing:
		return altarText("Wing sweep", "Взмах крыла")
	case p.GargoyleLeap:
		return altarText("Stonefall", "Камнепад")
	}
	return altarText("Gargoyle", "Горгулья")
}
func drawGargoyle(g *PrimitiveGeometry, s *StylizedScene, e p.EnemyState, tick float64, effigy bool, perch float32) {
	drawGargoyleRoot(g, s, e, tick, effigy, perch, rl.MatrixIdentity(), 0)
}
func drawGargoyleRoot(g *PrimitiveGeometry, s *StylizedScene, e p.EnemyState, tick float64, effigy bool, perch float32, root rl.Matrix, sleepyYaw float32) {

	if e.Dead {
		return
	}
	a := gargoylePose(e, tick)
	dir := e.Aim.Sub(e.Position)
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	if e.State == p.GargoyleStone {
		yaw = sleepyYaw
	}
	if e.State == p.GargoyleWake {
		yaw = sleepyYaw + float32(math.Remainder(float64(yaw-sleepyYaw), 2*math.Pi))*a.rise
	}
	base := worldPosition(e.Position, .02+perch+1.50*a.flight)
	torso := jointAt(rl.Vector3Add(base, v3(0, .28*a.rise-.19*a.kick+.033*a.walk, 0)), yaw, .28*(1-a.rise)+a.pitch)
	rig := rigFor(g, s, &g.gargoyle, carveGargoyleActor, root)
	defer rig.finish()
	rig.draw(gargBody, torso, 0)
	head := jointAt(jointPoint(torso, 0, 1.43, .22), yaw, .14*(1-a.rise)-.1*a.kick)
	rig.draw(gargHead, head, 0)
	if !effigy {
		rig.draw(gargVein, torso, .035+.13*a.rise)
		if a.rise > .15 {
			rig.draw(gargEye, head, .16*a.rise)
		}
	}
	for i, k := range []float32{-1, 1} {
		wing := rl.MatrixMultiply(rl.MatrixRotateZ(k*(.22+a.flap-.54*a.fold)), rl.MatrixRotateY(k*(1.20*a.fold-.22*(1-a.fold))))
		wing = rl.MatrixMultiply(rl.MatrixScale(1-.48*a.fold, 1-.13*a.fold, 1), wing)
		wing = rl.MatrixMultiply(wing, jointAt(jointPoint(torso, .31*k, 1.25, -.14), yaw, 0))
		rig.draw(gargLeft+i, wing, 0)
		for _, front := range []bool{false, true} {
			x, y, z := float32(.37), float32(.60), float32(-.17)
			endZ := float32(-.23)
			bendZ := float32(.28)
			if front {
				x = .45
				y = 1.30
				z = .16
				endZ = .47
				bendZ = -.10
			}
			stride := k * a.walk
			if !front {
				stride = -stride
			}
			root := jointPoint(torso, k*x, y, z)
			joint := jointPoint(torso, k*(x+.13), y*.55+.08*a.flight, bendZ+.09*stride)
			toe := jointPoint(jointAt(base, yaw, 0), k*(x+.08), .035+.16*max(float32(0), stride)+.23*a.flight, endZ+.27*stride)
			rig.limb(gargLimb, root, joint, 0)
			rig.limb(gargLimb, joint, toe, 0)
			rig.draw(gargPaw, jointAt(toe, yaw+k*.18, 0), 0)
		}
	}
	// Reduced motion preserves the hairline, body windup and server-timed landing;
	// only floating grains and loose chips disappear.
	if effigy || rig.shadow || motion.reduced {
		return
	}
	if e.State == p.GargoyleStone || e.State == p.GargoyleWake {
		// A few grains fall from the shoulder only during a fraction of each cycle.
		for i := 0; i < 4; i++ {
			t := float32(math.Mod(tick*.017+float64(i)*.055+float64(e.ID%5)*.11, 1))
			if t > .48 {
				continue
			}
			q := jointPoint(torso, .47+.13*t, 1.25-4.5*t*t, .11+.036*float32(i))
			rl.DrawCube(rl.Vector3Transform(q, root), .021, .029, .019, rgb(gLime))
		}
	}
	if e.State == p.GargoyleLand {
		u := lichFraction(tick, e.PhaseTick, e.ImpactTick)
		for i := range 14 {
			v := radial(float64(i) * 2.399)
			dist := (.36 + 1.45*u) * (.81 + .18*float32(i%3)/2)
			q := rl.Vector3Add(base, v3(v.X*dist, (.34+.20*float32(i%2))*4*u*(1-u), v.Z*dist))
			size := .087 * (1 - .84*u)
			rl.DrawCube(q, size, .75*size, size, rgb([]uint32{gLime, gStone, gShade}[i%3]))
		}
	}
}
func gargPerch(dun *d.Dungeon, e p.EnemyState) float32 {
	if e.RoomID != "gargoyle" {
		return 0
	}
	r := dun.Room(e.RoomID)
	if r == nil {
		return 0
	}
	c := r.Bounds.Center().Add(p.Vec2{X: 4.7, Y: -4.2})
	return .229 * (1 - animStep((e.Position.Distance(c)-.27)/.64))
}
func drawGargArchitecture(g *PrimitiveGeometry, s *StylizedScene, dun *d.Dungeon, target point3) {
	if s != nil {
		for _, prop := range dun.Props {
			if dun.Lit(prop.Position) && s.visible(prop.Position, 2, target) && dun.CampaignGargoyleColumn(prop) {
				room := dun.Room(dun.FindRoom(prop.Position))
				campaignGargoylePier(g, s, prop, room, columnHeight(prop.Position, target, ModeStylized))
			}
		}
	}
	for _, room := range dun.Rooms {
		if !room.Visited || room.Bounds.Center().Distance(p.Vec2{X: target.X, Y: target.Z}) > 35 {
			continue
		}
		for _, at := range dun.CampaignGargoyleSeats(room) {
			rig := rigFor(g, s, &g.gargoyle, carveGargoyleActor, rl.MatrixIdentity())
			mat := rl.MatrixMultiply(rl.MatrixScale(1, .045, 1), rl.MatrixTranslate(at.X, .001, at.Y))
			rig.draw(gargCampaignBase, mat, 0)
			rig.finish()
		}
	}

	room := dun.Room("gargoyle")
	if room == nil || !room.Visited {
		return
	}
	for _, prop := range dun.Props {
		if prop.Kind != d.GargoyleDais && prop.Kind != d.GargoyleEffigy {
			continue
		}
		if !dun.Lit(prop.Position) {
			continue
		}
		rig := rigFor(g, s, &g.gargoyle, carveGargoyleActor, rl.MatrixIdentity())
		rig.draw(gargBase, jointAt(worldPosition(prop.Position, 0), 0, 0), 0)
		rig.finish()
		if prop.Kind == d.GargoyleEffigy {
			drawGargoyle(g, s, p.EnemyState{Position: prop.Position, State: p.GargoyleStone}, 0, true, .229)
		}
	}
}
