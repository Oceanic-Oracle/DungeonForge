package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func darkLabel(e p.EnemyState) string {
	tr := altarText
	switch e.State {
	case p.RaiseDead:
		return tr("Raise · deal 18", "Подъём · нанесите 18")
	case p.CorpseBlast:
		return tr("Corpse blast!", "Взрыв останков!")
	case p.LifeDrain:
		return tr("Drain · deal 18", "Вытягивание · нанесите 18")
	case p.SickleCast:
		return tr("Soul sickle", "Серп душ")
	case p.MimicBite:
		return tr("Bite!", "Укус!")
	case p.MimicLeap:
		return tr("Leap!", "Прыжок!")
	case p.MimicPull:
		return tr("Tongue!", "Язык!")
	case p.MimicReel:
		return tr("Dash away!", "Рывок!")
	case p.MimicSwallow:
		return tr("Hit the mimic!", "Бейте мимика!")
	}
	if e.Kind == p.Mimic {
		return tr("Mimic", "Мимик")
	}
	if e.BoneShield > 0 {
		return tr("Bone shield", "Костяной щит")
	}
	return tr("Necromancer", "Некромант")
}

const (
	graveCoat = iota
	graveHood
	graveEyes
	graveSleeve
	graveStaff
	graveJewel
	graveBone
	graveCape
	graveFingers
	graveParts
)

func carveNecromancer(voxel bool) []carving {
	kit := make([]carving, graveParts)
	for i := range kit {
		kit[i].voxel = voxel
	}
	const (
		cloth = 0x201e30
		fold  = 0x553771
		hem   = 0xd79c4e
		ivory = 0xd9c899
		shade = 0x0b1214
		flame = 0x81ff87
	)
	b := &kit[graveCoat]
	b.form(cloth, point3{}, section{.08, .46, .39, -.06}, section{.52, .38, .31, -.02}, section{1, .22, .21, 0}, section{1.45, .38, .22, .07}, section{1.64, .23, .17, .14})
	for i := range 19 {
		a := float64(i) * math.Pi * 2 / 19
		u, v := radial(a-.15), radial(a+.15)
		start := v3(.21*u.X, 1.14, .2*u.Z)
		edge := func(q point3, y float32) point3 { return v3(.5*q.X, y, .45*q.Z-.1) }
		b.sheet([]uint32{fold, cloth, 0x302a41}[i%3], start, v3(.21*v.X, 1.14, .2*v.Z), edge(v, .05+float32(i%3)*.07), edge(u, .12+float32(i%4)*.06))
	}
	b.form(hem, point3{}, section{.94, .26, .23, 0}, section{1.04, .26, .23, 0})
	b.box(0x54314e, v3(0, .69, .32), .25, .84, .04)
	b.rod(hem, v3(0, .98, .18), v3(0, .98, .39), .139, .086, 6)
	for _, k := range []float32{-1, 1} {
		b.form(fold, v3(.31*k, 1.45, .09), section{-.18, .26, .25, 0}, section{.1, .19, .2, 0}, section{.16, .09, .13, 0})
		for j := range 3 {
			x := k * (.22 + .108*float32(j))
			b.rod(ivory, v3(x, 1.42, .09), v3(x+k*.13, 1.7+.05*float32(j), .02), .064, .006, 6)
			b.spine(hem, .017, v3(.3*k, 1.53, .29), v3(.2*k, 1.33, .33), v3(0, 1.25-.09*float32(j), .33))
		}
	}
	// A segmented ivory collar sits above the folded mantle.
	for _, k := range []float32{-1, 1} {
		for i := range 4 {
			y := 1.52 - float32(i)*.089
			w := .51 - .054*float32(i)
			b.spine(0xc0ad89, .035, v3(k*w, y+.085, .02), v3(k*(w-.08), y, .26), v3(k*.14, y-.068, .352))
		}
		b.spine(hem, .043, v3(.23*k, 1.52, .265), v3(.11*k, 1.31, .353), v3(0, 1.17, .38))
		// Horns sweep out of the pauldrons and back over the shoulders.
		b.rod(0x876646, v3(.4*k, 1.49, .03), v3(.65*k, 1.69, -.056), .169, .107, 8)
		b.rod(ivory, v3(.65*k, 1.69, -.056), v3(.74*k, 1.95, -.22), .111, .048, 7)
		b.rod(0xffefd0, v3(.74*k, 1.95, -.22), v3(.70*k, 2.13, -.32), .05, .001, 7)
	}
	b.rod(hem, v3(0, 1.29, .34), v3(0, 1.29, .39), .15, .128, 6)
	b.rod(0x59d897, v3(0, 1.29, .394), v3(0, 1.29, .46), .105, .056, 6)
	b = &kit[graveCape]
	for i := -4; i <= 4; i++ {
		k := float32(i)
		top, foot := k*.074, k*.139
		y := -1.24 + .13*animSin(float32(i)*1.95)
		left, right := v3(foot-.073, y, -.47), v3(foot+.073, y+.07, -.47)
		b.sheet([]uint32{0x34204e, 0x563468, 0x4a2d5a}[(i+6)%3], v3(top-.039, 0, 0), v3(top+.039, 0, 0), right, left)
		b.spine(hem, .016, left, right)
	}
	b = &kit[graveFingers]
	b.form(ivory, point3{}, section{-.04, .08, .08, 0}, section{.09, .105, .055, .03})
	for j := -2; j <= 2; j++ {
		x := float32(j) * .043
		b.spine(ivory, .018, v3(x, .073, 0), v3(x*1.35, .19-x*x*5, .055), v3(x*1.38, .21-x*x*6, .122))
	}
	b = &kit[graveHood]
	b.form(fold, point3{}, section{-.22, .34, .32, 0}, section{.1, .303, .28, .028}, section{.35, .245, .21, -.055}, section{.53, .073, .092, -.22}, section{.56, .022, .044, -.34})
	b.form(shade, v3(0, 0, .219), section{-.19, .226, .13, 0}, section{.11, .233, .136, 0}, section{.29, .061, .092, 0})
	b.form(ivory, v3(0, -.045, .332), section{-.125, .078, .05, 0}, section{.054, .151, .078, 0}, section{.124, .13, .06, 0})
	for i := -2; i <= 2; i++ {
		b.box(ivory, v3(.029*float32(i), -.176, .373), .022, .076, .044)
	}
	for _, k := range []float32{-1, 1} {
		b.spine(hem, .019, v3(.27*k, -.214, .255), v3(.22*k, .145, .263), v3(0, .327, .245))
		b.box(shade, v3(k*.073, .01, .4), .119, .081, .04)
		kit[graveEyes].rod(flame, v3(k*.072, .01, .411), v3(k*.072, .01, .443), .039, .021, 7)
	}
	// Tarnished diadem and a lit stone directly above the brow.
	for i := -2; i <= 2; i++ {
		k := float32(i)
		b.rod(hem, v3(k*.103, .213, .247-k*k*.012), v3(k*.139, .56-.041*k*k, .183-k*k*.009), .07, .009, 5)
	}
	kit[graveEyes].rod(flame, v3(0, .29, .26), v3(0, .29, .32), .057, .03, 6)
	b = &kit[graveSleeve]
	b.form(cloth, point3{}, section{0, .137, .137, 0}, section{.75, .12, .12, 0}, section{1, .166, .166, 0})
	b.rod(hem, v3(0, .9, 0), v3(0, .97, 0), .161, .175, 8)
	b = &kit[graveStaff]
	b.rod(0x795335, v3(0, -1.05, 0), v3(0, .88, 0), .039, .052, 7)
	for i := range 5 {
		b.rod(hem, v3(0, .66+float32(i)*.055, 0), v3(0, .69+float32(i)*.055, 0), .066, .066, 7)
	}
	for _, k := range []float32{-1, 1} {
		b.spine(ivory, .039, v3(0, .79, 0), v3(k*.195, 1, 0), v3(k*.143, 1.16, 0), v3(k*.089, 1.23, 0))
	}
	kit[graveJewel].form(flame, point3{}, section{.87, .018, .018, 0}, section{1.07, .108, .11, 0}, section{1.28, .01, .01, 0})
	b = &kit[graveBone]
	b.spine(ivory, .048, v3(.04, -.3, 0), v3(-.04, 0, 0), v3(0, .31, 0))
	for _, k := range []float32{-1, 1} {
		b.box(ivory, v3(.01, .3*k, 0), .18, .085, .12)
	}
	return kit
}

func drawNecromancer(g *PrimitiveGeometry, e p.EnemyState, tick float64, s *StylizedScene) {
	if e.Dead && tick >= float64(e.PhaseTick)+32 {
		delete(g.dark, e.ID)
		return
	}
	pose, t, root, staff := g.gravePose(e, tick)
	lift, yaw := pose.lift, pose.yaw
	rig := rigFor(g, s, &g.necromancer, carveNecromancer, root)
	defer rig.finish()
	if s != nil && !rig.shadow {
		s.contact(worldPosition(e.Position, 0), .6, .47, yaw, 142)
	}
	rig.draw(graveCoat, rl.MatrixIdentity(), 0)
	rig.draw(graveCape, jointAt(v3(0, 1.54, -.114), -.31*pose.turn+.087*animSin(t), .13+.28*pose.walk+.1*animSin(t*1.31)), 0)
	head := jointAt(v3(0, 1.73, .21), .18*pose.turn+.07*animSin(t*.6), .17-.28*lift+.04*animSin(t*1.5))
	rig.draw(graveHood, head, .05)
	rig.draw(graveEyes, head, 1.3)
	for _, k := range []float32{-1, 1} {
		hand := v3(k*(.48+.18*lift), 1.01+.1*animSin(t+1)+.52*lift, .36+.45*lift-.11*pose.walk*animSin(pose.gait))
		if k > 0 {
			hand = jointPoint(staff, 0, 0, 0)
		}
		elbow := v3(k*.465, 1.06+.21*lift, .1)
		rig.limb(graveSleeve, v3(k*.32, 1.48, .06), elbow, 0)
		rig.limb(graveSleeve, elbow, hand, .05)
		if k > 0 {
			rig.draw(graveStaff, staff, .06)
			rig.draw(graveJewel, staff, 1.05+.6*lift)
		} else {
			rig.draw(graveFingers, jointAt(hand, -.44, 1.4-.96*lift), .18)
		}
	}
	if e.BoneShield > 0 {
		for i := range 6 {
			a := float32(tick)*.066 + float32(i)*math.Pi/3
			rig.draw(graveBone, jointAt(v3(.79*animSin(a), .97+.16*animSin(2*a), .79*animSin(a+math.Pi/2)), a, .27), .6)
		}
	}
}

const (
	lowerFangs = iota
	upperFangs
	mimicEyes
	mimicArm
	mimicFoot
	mimicKnee
	mimicParts
)

func carveMimic(voxel bool) []carving {
	kit := make([]carving, mimicParts)
	for i := range kit {
		kit[i].voxel = voxel
	}
	lower, upper := &kit[lowerFangs], &kit[upperFangs]
	lower.box(0x441931, v3(0, .596, 0), 1.27, .13, .81)
	lower.box(0x8e3542, v3(0, .663, .395), 1.34, .08, .096)
	upper.box(0x822b3c, v3(0, -.013, .84), 1.34, .082, .135)
	for i := -5; i <= 5; i++ {
		x := float32(i) * .12
		size := .15 + .09*float32((i+6)%2)
		if i == 4 || i == -4 {
			size = .342
		}
		lower.rod(0xddbb94, v3(x, .66, .432), v3(x*.96, .67+size*.74, .38), .064, .008, 6)
		upper.rod(0xffe6bf, v3(x, .013, .88), v3(x*.92, -size, .862), .069, .007, 7)
	}
	for _, k := range []float32{-1, 1} {
		upper.rod(0x390e21, v3(k*.34, .145, .94), v3(k*.34, .145, .993), .15, .137, 10)
		kit[mimicEyes].rod(0xff9a32, v3(k*.34, .145, .99), v3(k*.34, .145, 1.02), .109, .094, 10)
		upper.box(0x190b18, v3(k*.34, .145, 1.029), .043, .161, .026)
		upper.rod(0x522737, v3(k*.14, .192, 1), v3(k*.56, .31, .944), .055, .087, 6)
	}
	for _, k := range []float32{-1, 1} {
		// Large hooked corner teeth and a second row along the cheeks.
		upper.rod(0xdfb57b, v3(k*.596, .038, .902), v3(k*.646, -.24, .947), .106, .069, 8)
		upper.rod(0xffedc0, v3(k*.646, -.24, .947), v3(k*.56, -.445, .865), .071, .004, 7)
		for i := range 5 {
			z := float32(i) * .119
			upper.rod(0xfde5b1, v3(k*.59, .01, z+.2), v3(k*.55, -.12-z*.17, z+.25), .059, .004, 6)
			lower.rod(0xf3daac, v3(k*.58, .64, z-.32), v3(k*.56, .83, z-.29), .058, .005, 6)
		}
		// Curved brass ear guards and the outer rim of the eye socket.
		upper.spine(0xbf8341, .045, v3(.17*k, .19, 1.014), v3(.33*k, .306, .99), v3(.55*k, .36, .95), v3(.74*k, .44, .74))
		upper.rod(0x8c4c2b, v3(.56*k, .24, .71), v3(.84*k, .35, .64), .106, .073, 6)
		upper.rod(0xf2bd70, v3(.84*k, .35, .64), v3(.96*k, .52, .52), .073, .003, 6)
		kit[mimicEyes].rod(0xffec94, v3(.387*k, .18, 1.018), v3(.387*k, .18, 1.038), .031, .024, 6)
		lower.spine(0xc48642, .043, v3(.69*k, .66, .42), v3(.57*k, .37, .53), v3(.43*k, .25, .52))
	}
	knee := &kit[mimicKnee]
	knee.form(0x72243e, point3{}, section{-.18, .06, .09, 0}, section{-.04, .207, .19, 0}, section{.122, .16, .17, 0}, section{.18, .082, .08, 0})
	knee.rod(0xc28944, v3(0, .07, 0), v3(0, .126, 0), .186, .163, 7)
	knee.rod(0xe4c282, v3(0, .13, 0), v3(0, .348, -.102), .093, .006, 6)
	arm := &kit[mimicArm]
	arm.form(0x64213b, point3{}, section{0, .137, .137, 0}, section{.34, .17, .17, 0}, section{.82, .095, .095, 0}, section{1, .11, .11, 0})
	for i := range 3 {
		y := .46 + float32(i)*.11
		arm.rod(0x953649, v3(0, y, 0), v3(0, y+.045, 0), .146-.012*float32(i), .138-.012*float32(i), 7)
	}
	foot := &kit[mimicFoot]
	foot.box(0x532134, v3(0, .057, .073), .32, .19, .31)
	for i := -1; i <= 1; i++ {
		x := float32(i) * .116
		foot.rod(0xf0cd91, v3(x, .095, .14), v3(x*1.35, -.034, .39-x*x*5), .063, .008, 6)
	}
	return kit
}
func (r *Renderer) drawMimic(e p.EnemyState, tick float64) {
	if e.Dead {
		delete(r.geometry.dark, e.ID)
		return
	}
	sleep := e.State == p.MimicSleeping
	t := undeadIdlePhase(tick * .14)
	u := lichFraction(tick, e.PhaseTick, e.ImpactTick)
	pose := darkMotion{jaw: .042 + .024*animSin(t*.54)}
	if !sleep {
		pose = r.geometry.darkPose(e, tick)
	}
	yaw := pose.yaw
	walk := animSin(pose.gait) * pose.walk
	flight := float32(0)
	if e.State == p.MimicLeap {
		f := min(float32(1), max(float32(0), float32(tick-float64(e.ImpactTick)+config.MimicAirTicks)/config.MimicAirTicks))
		flight = 4 * f * (1 - f)
		pose.pitch += .38 * animSin((2*f-1)*math.Pi)
	}
	lift := .018 + (.45+.028*animSin(t*2)+.058*animSin(2*pose.gait)*pose.walk-.21*pose.flex)*pose.wake + 1.53*flight
	body := jointAt(worldPosition(e.Position, lift), yaw, pose.pitch-.085*walk)
	body = rl.MatrixMultiply(rl.MatrixRotateZ(.063*walk-.085*pose.turn), body)
	angle := pose.jaw
	if !sleep {
		angle *= pose.wake
	}
	lid := rl.MatrixMultiply(rl.MatrixMultiply(rl.MatrixRotateX(angle), rl.MatrixTranslate(0, .7, -.48)), body)
	draw := func(mesh rl.Mesh, m rl.Matrix) {
		if r.stylized != nil {
			r.stylized.drawSculpture(mesh, m, rl.White)
		} else {
			mat := r.geometry.material
			mat.GetMap(rl.MapDiffuse).Color = rl.White
			rl.DrawMesh(mesh, mat, m)
		}
	}
	if r.stylized != nil {
		r.stylized.contact(worldPosition(e.Position, 0), 1.32, .93, yaw, uint8(195/(1+lift*.5)))
	}
	draw(r.chest.base, body)
	draw(r.chest.lid, lid)
	local := func(x, y, z float32) point3 { return jointPoint(body, x, y, z) }
	if sleep {
		for i := range 7 {
			u := float32(i) / 6
			pos := local(.8+.24*u+.055*u*animSin(t+.7*u), .068+.48*(1-u)*(1-u), .07+.45*u)
			rl.DrawCircle3D(pos, .059, v3(1, 0, 0), float32(i%2)*62, rgb(0xb59058))
		}
		return
	}
	rig := rigFor(r.geometry, r.stylized, &r.geometry.mimic, carveMimic, rl.MatrixIdentity())
	defer rig.finish()
	rig.draw(lowerFangs, body, 0)
	rig.draw(upperFangs, lid, .08)
	rig.draw(mimicEyes, lid, 1.25)
	for _, k := range []float32{-1, 1} {
		for _, side := range []float32{-1, 1} {
			stride := k * side * walk
			knee := local(k*(1.09+.13*pose.flex-.19*flight), .24+.17*stride+.21*flight, .51*side-.13-.13*pose.turn)
			toe := local(k*(.96+.16*pose.flex-.23*flight), -.39+.23*max(0, stride)+.23*flight, side*.65+k*side*animSin(pose.gait+math.Pi/2)*pose.walk*.41-.19*flight)
			if lift < 1 {
				toe.Y = .066 + .21*max(0, stride) + flight*lift
			}
			rig.limb(mimicArm, local(k*.67, .36, side*.26), knee, .02)
			rig.limb(mimicArm, knee, toe, .03)
			rig.draw(mimicKnee, jointAt(knee, yaw+k*1.24, -.31+.22*stride), .08)
			rig.draw(mimicFoot, jointAt(toe, yaw+k*.41, 0), .06)
		}
	}
	base := local(0, .81, .21)
	tip := local(.16*animSin(t), .51+.055*animSin(t*1.3), 1.22)
	if e.State == p.MimicSwallow {
		tip = base
	}
	if e.State == p.MimicPull {
		tip = rl.Vector3Lerp(tip, worldPosition(e.SwarmPoint, .78), animStep((u-.43)/.5))
	}
	if e.State == p.MimicReel {
		tip = worldPosition(e.Aim, .82)
	}
	if e.State == p.MimicBite {
		tip = rl.Vector3Lerp(tip, base, animStep(u))
	}
	// A missed or interrupted grab recoils instead of vanishing in a frame.
	if pose.tongue && e.State != p.MimicReel && e.State != p.MimicPull {
		dist := rl.Vector3Distance(pose.tip, tip)
		if dist > .1 {
			tip = rl.Vector3Lerp(pose.tip, tip, min(1, pose.recoil/dist))
		}
	}
	pose.tip, pose.tongue = tip, rl.Vector3Distance(tip, base) > 1.05
	r.geometry.dark[e.ID] = pose
	prev := base
	for i := 1; i <= 9; i++ {
		f := float32(i) / 9
		at := rl.Vector3Lerp(base, tip, f)
		at.Y += animSin(f*math.Pi) * (.24 + .094*animSin(t-f*5))
		at.X += animSin(f*math.Pi) * .094 * animSin(t*1.8-f*6)
		width := .165 - .093*f
		rl.DrawCylinderEx(prev, at, width+.012, width, 8, rgb(0xb32c52))
		a, b := prev, at
		a.Y += width + .003
		b.Y += width - .006
		rl.DrawCylinderEx(a, b, .03, .024, 5, rgb(0xff7686))
		prev = at
	}
}

func (r *Renderer) drawDarkMagic(s p.Snapshot) {
	now := swarmTime(s)
	time := float32(now / p.TickRate)
	for _, e := range s.Enemies {
		if e.Dead {
			continue
		}
		if e.RaisedBy != 0 {
			ring(e.Position, .1, .56, rl.Fade(rgb(0x85ffac), .85))
		}
		if e.Kind != p.Necromancer {
			continue
		}
		age := float32(max(0, now-float64(e.PhaseTick)))
		if e.ImpactTick == 0 && (e.State != p.CorpseBlast+"_end" || age > 15) {
			continue
		}
		g := newLichSpellMesh(&r.kingWake, r.camera, r.dungeon, e.RoomID, e.Position, true)
		g.scene, g.mode = r.stylized, r.mode
		u := lichFraction(now, e.PhaseTick, e.ImpactTick)
		staff := r.geometry.graveSocket(e, now)
		const jade = 0x5de6ac
		const violet = 0xc58cff
		const amber = 0xff8055
		switch e.State {
		case p.LifeDrain:
			target := worldPosition(e.Aim, 1)
			g.tether(staff, target, time, .93, .14, jade, true)
			g.glow(staff, .58, .72, .68, jade)
			g.glow(target, .43, .65, .37, violet)
			g.helix(e.Position, .73, 1.66, time*4, .76, jade, 1)
		case p.RaiseDead:
			g.tether(staff, worldPosition(e.Aim, .21), time, .78, .096, violet, false)
			for j := range 3 {
				g.helix(e.Aim, .75, .32+1.75*u, time*4, .88, jade, j)
			}
		case p.SickleCast:
			g.glow(staff, .27+.34*u, .34+.24*u, .9, jade)
			g.sickle(staff, time*12, .17+.39*u)
		case p.CorpseBlast:
			if c, ok := corpseBlastTarget(s, e, now); ok &&
				(r.dungeon == nil || r.dungeon.Lit(c.Position)) {
				at := worldPosition(c.Position, .22)
				g.tether(staff, at, time, .67, .063, violet, false)
				// Low light clings to the bones, instead of obscuring them
				// with a large rising orb. The material light comes from
				// this same confirmed body in lightScene.
				g.glow(at, .41, .15+.08*u, .28+.2*u, amber)
			}
		case p.CorpseBlast + "_end":
			for j := range 18 {
				d := radial(float64(j) * 2.39996)
				u := age / 15
				d.Y = .36 + float32(j%4)*.11
				at := rl.Vector3Add(worldPosition(e.SwarmPoint, .18), rl.Vector3Scale(d, 3*u))
				at.Y -= 1.1 * u * u
				g.shard(at, d, .091, .47, 1-u, jade)
				g.glow(at, .34, .34, .53*(1-u), violet)
			}
		}
		g.flush()
	}
}
