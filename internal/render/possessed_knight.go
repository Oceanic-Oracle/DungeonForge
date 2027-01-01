package render

import (
	c "dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

type knightRigPose struct {
	sword, torso, head                          rl.Matrix
	shoulders, hands, elbows, feet, knees, hips [2]point3
	fall                                        float32
}

func knightPose(e p.EnemyState, tick float64) knightRigPose {
	return knightPoseHit(e, tick, rigReaction{})
}
func knightPoseHit(e p.EnemyState, tick float64, hit rigReaction) knightRigPose {
	var k knightRigPose
	age := float32(tick - float64(e.PhaseTick))
	state := e.State
	speed := min(1, e.Velocity.Length()/2.64)
	stride := float32(math.Mod(tick/30*6.4+float64(e.ID%13), 2*math.Pi))
	if state != c.KnightAdvance {
		speed = 0
	}
	bob := .031 * speed * abs32(animSin(stride))
	blade := c.KnightSword(state, age)
	drop := float32(0)
	if state == c.KnightOpen || state == c.KnightMiss {
		drop = .084 * (1 - animStep((age-20)/12))
	}
	if e.Dead {
		k.fall = animStep(age / 16)
		blade = c.KnightBladePose{X: .08, Y: 1.04, Z: .48, Yaw: 1.49, Pitch: -.34}
	}
	load := float32(0)
	turn := float32(.14)
	if state == c.KnightFirst || state == c.KnightSecond {
		load = .075 * animSin(blade.Yaw)
		turn = .38
	}
	if state == c.KnightRiposte {
		load = .139 * animStep((age-17)/6) * (1 - animStep((age-24)/10))
	}
	if e.State == "stunned" {
		drop = .113
	}
	core := rl.Vector3Add(v3(load*.28, 1.53+bob-drop, load), rl.Vector3Scale(rl.Vector3Add(hit.wave, hit.shoulders), .28))
	k.torso = jointAt(core, turn*animSin(blade.Yaw), .026+drop*.44+load*.79)
	k.head = jointAt(rl.Vector3Add(jointPoint(k.torso, 0, .363, 0), rl.Vector3Scale(hit.head, .32)), -.045, .06+drop*1.76)
	x, y, z := blade.Axis()
	axis := v3(x, y, z)
	grip := v3(blade.X, blade.Y, blade.Z)
	k.sword = kingAxis(grip, axis, 1, 1)
	for i, side := range []float32{-1, 1} {
		k.shoulders[i] = jointPoint(k.torso, side*.33, .083, 0)
		k.hands[i] = rl.Vector3Add(grip, rl.Vector3Scale(axis, side*.128))
		k.elbows[i], _ = spearBend(k.shoulders[i], k.hands[i], v3(side*.93, -.62, -.13), .483)
		k.hips[i] = jointPoint(k.torso, side*.148, -.48, 0)
		s := speed * animSin(stride+float32(i)*math.Pi)
		k.feet[i] = v3(side*.208, .119+max(float32(0), s)*.092, side*.132+s*.222)
		k.knees[i], _ = spearBend(k.hips[i], k.feet[i], v3(.20*side, .02, .99), .495)
	}
	return k
}
func drawPossessedKnight(g *PrimitiveGeometry, e p.EnemyState, snap p.Snapshot, s *StylizedScene) {
	tick := swarmTime(snap)
	dir := e.Aim.Sub(e.Position)
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	k := knightPoseHit(e, tick, enemyReaction(snap, e).local(yaw))
	f := k.fall
	root := jointAt(worldPosition(e.Position, hordeLift(e, tick)+f*.34), yaw, -1.52*f)
	rig := rigFor(g, s, &g.knight, carveKnight, root)
	defer rig.finish()
	if s != nil {
		s.contact(worldPosition(e.Position, 0), .66, .53+.57*f, yaw, 142)
		if !rig.shadow {
			s.setFloat("specularStrength", .58)
		}
	}
	rig.draw(knTorso, k.torso, 0)
	rig.draw(knHelm, k.head, 0)
	rig.draw(knVisor, k.head, (1-f)*.58)
	for i := 0; i < 2; i++ {
		side := float32(i*2 - 1)
		rig.draw(knPauldron, jointAt(k.shoulders[i], side*.19, 0), 0)
		rig.limb(knUpper, k.shoulders[i], k.elbows[i], 0)
		rig.limb(knFore, k.elbows[i], k.hands[i], 0)
		glove := k.sword
		glove.M12, glove.M13, glove.M14 = k.hands[i].X, k.hands[i].Y, k.hands[i].Z
		rig.draw(knHand, glove, 0)
		rig.limb(knThigh, k.hips[i], k.knees[i], 0)
		rig.limb(knShin, k.knees[i], k.feet[i], 0)
		foot := k.feet[i]
		foot.Y -= .118
		rig.draw(knFoot, jointAt(foot, .145*side, 0), 0)
	}
	rig.draw(knBlade, k.sword, 0)
	rig.draw(knRune, k.sword, 0)
	if rig.shadow || e.Dead {
		return
	}
	age := float32(tick - float64(e.PhaseTick))
	fx := float32(0)
	at := float32(.62)
	tint := rgb(0xffcd86)
	if e.State == c.KnightGuard && age >= c.KnightParryStart && age < c.KnightParryEnd {
		t := (age - c.KnightParryStart) / (c.KnightParryEnd - c.KnightParryStart)
		at = .34 + t*1.22
		fx = .07 + .038*animSin(t*math.Pi)
		tint = rgb(0x9adde4)
	} else if e.State == c.KnightRiposte && age >= 0 && age < 6 {
		at = .32
		fx = .135 * (1 - age/6)
		if !motion.reduced {
			center := rl.Vector3Transform(jointPoint(k.sword, 0, at, 0), root)
			for _, dir := range []point3{{X: -.68, Y: .78, Z: .22}, {X: .72, Y: .43, Z: .14}, {X: .29, Y: .96, Z: -.32}} {
				a := rl.Vector3Add(center, rl.Vector3Scale(dir, .022*age))
				b := rl.Vector3Add(a, rl.Vector3Scale(dir, .082*(1-age/6)))
				g46Rod(a, b, .012*(1-age/6), 0, rgb(0xffdea1))
			}
		}
	} else if wind, n, _ := c.KnightTiming(e.State); n > 0 && age > float32(wind) && age <= float32(wind+n) {
		at = 1.53
		fx = .073
		if !motion.reduced && (e.State == c.KnightFirst || e.State == c.KnightSecond) {
			// Quarter of the cold steel edge, sampled from its actual preceding
			// pose (<35ms). No predicted cone, no decal, no lingering impact.
			prev := max(float32(wind), age-.94)
			pt := func(t, dist float32) point3 {
				x, y, z := c.KnightSword(e.State, t).Point(dist)
				return jointPoint(root, x, y, z)
			}
			for i := 0; i < 3; i++ {
				u := prev + (age-prev)*float32(i)/3
				v := prev + (age-prev)*float32(i+1)/3
				g46Quad(pt(u, 1.10), pt(v, 1.10), pt(v, 1.60), pt(u, 1.60), g46Color(0xa6c2d3, .06+.045*float32(i)))
			}
		}
	}
	if fx > 0 {
		gleam(rl.Vector3Transform(jointPoint(k.sword, 0, at, 0), root), fx, tint)
	}
}
func knightLabel(e p.EnemyState, t float64) string {
	age := t - float64(e.PhaseTick)
	switch e.State {
	case c.KnightGuard:
		if age >= c.KnightParryStart && age < c.KnightParryEnd {
			return altarText("Parry!", "Парирование!")
		}
		return altarText("Raising guard", "Стойка")
	case c.KnightFirst:
		return altarText("First cut", "Первый удар")
	case c.KnightSecond:
		return altarText("Second cut", "Второй удар")
	case c.KnightRiposte:
		return altarText("Riposte!", "Выпад!")
	case c.KnightOpen, c.KnightMiss:
		return altarText("Open", "Открыт")
	}
	return altarText("Possessed knight", "Одержимый рыцарь")
}
