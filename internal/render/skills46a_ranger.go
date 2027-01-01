package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

type rangerCopy46 struct {
	id         p.SkillID
	ru, effect string
	upgrades   [4][2]string
}

var rangerText46 = [...]rangerCopy46{
	{p.HareTurn, "Заячья петля", "Выстрелите и отпрыгните без неуязвимости. Петля на месте старта обездвижит преследователей.", [4][2]string{{"+7 countershot damage.", "+7 к урону ответной стрелы."}, {"+1.2 m backward spring.", "+1,2 м к длине отскока."}, {"Slow the first target for 1.5 s.", "Замедляет первую цель на 1,5 с."}, {"Pierce to a second foe for 70% damage.", "Стрела пробивает первую цель и наносит второй 70% урона."}}},
	{p.Flintskip, "Скачущий кремень", "Кремень раскаляется с каждым отскоком и всегда ищет новую цель.", [4][2]string{{"+6 first impact damage.", "+6 к урону первого попадания."}, {"+2 m bounce reach.", "+2 м к дальности отскока."}, {"+9 damage per ricochet.", "+9 к урону отскока."}, {"The flint can jump to one more foe.", "Кремень перескакивает ещё на одного врага."}}},
	{p.Wallpin, "Пригвоздить", "Вбейте врага в стену. Пригвождённая цель получает дополнительный урон.", [4][2]string{{"+8 ironhead damage.", "+8 к урону тяжёлого наконечника."}, {"+1 m shove distance.", "+1 м к дальности отбрасывания."}, {"+0.75 s pin duration.", "+0,75 с к обездвиживанию."}, {"Already slowed foes can be pinned in the open.", "Замедленных врагов можно пригвоздить и без стены."}}},
	{p.QuarryBell, "Ловчий бубенец", "Пометьте цель. Половина следующего ранения добавится к урону взрыва по всей группе.", [4][2]string{{"Spend 5 less mana on the bell.", "Бубенец стоит на 5 маны меньше."}, {"+1.2 m shatter radius.", "+1,2 м к радиусу осколков."}, {"+16 shatter damage to the quarry.", "+16 к урону по отмеченной цели."}, {"Bell fragments root struck foes for 1 s.", "Осколки обездвиживают задетых врагов на 1 с."}}},
	{p.FletchingWind, "Перьевая завеса", "Острые перья один раз ранят и замедляют каждого врага. Ловят обычные снаряды, включая сферы духов.", [4][2]string{{"+1 s crosswind duration.", "+1 с к длительности завесы."}, {"+1.5 m curtain width.", "+1,5 м к ширине завесы."}, {"Catch two additional projectiles.", "Завеса перехватывает ещё два снаряда."}, {"Each catch sends a 16-damage splinter to its visible shooter within 14 m.", "За перехват стрелок в прямой видимости до 14 м получает 16 урона."}}},
	{p.RoyalFalcon, "Королевский сапсан", "Смените позицию до разворота сапсана. Если он заденет врага дважды, то разорвёт его когтями.", [4][2]string{{"Spend 10 less mana to call the falcon.", "Призыв сокола стоит на 10 маны меньше."}, {"+2.5 m outbound reach.", "+2,5 м к дальности первого пролёта."}, {"On return, each crossed hero (including you) gains 30% speed for 1.5 s once.", "На обратном пути каждый задетый герой (включая вас) один раз получает +30% скорости на 1,5 с."}, {"The homeward rake deals 24 more damage.", "Обратный пролёт наносит на 24 урона больше."}}},
}

func init() {
	translations["No quarry in sight"] = "Нет цели для бубенца"
	for i, v := range rangerText46 {
		id := v.id
		a := config.Classes[p.Ranger].Abilities[id]
		translations[a.Name] = v.ru
		translations[a.Effect] = v.effect
		skillUpgrades[id] = map[string]string{}
		for j, rar := range config.UpgradeRarities {
			u := v.upgrades[j]
			skillUpgrades[id][rar] = u[0]
			translations[u[0]] = u[1]
		}
		skillIcon[id] = 6 + i
		expandedIcons[skillIconKey{p.Ranger, 6 + i}] = func(x, y int32, c color.RGBA) { rangerEmblem46(id, x, y, c) }
		expandedVisuals[id] = rangerVisual46
		expandedDescriptions[id] = func(a config.Ability) string { return rangerDesc46(id, a) }
	}
}
func rangerDesc46(id p.SkillID, a config.Ability) string {
	switch id {
	case p.HareTurn:
		return fmt.Sprintf(altarText("Shoot for %g and leap back %.4g m without invulnerability. Root foes within 1.8 m of takeoff for %g s.", "Стрела на %g, отскок на %.4g м без неуязвимости. На старте обездвиживает врагов в 1,8 м на %g с."), a.Damage, a.Radius, a.RootDuration)
	case p.Flintskip:
		return fmt.Sprintf(altarText("%g damage, then %d jumps within %g m. First bounce %g, each further bounce +%g. No repeats.", "Урон %g, затем до %d отскоков в пределах %g м. Первый наносит %g, каждый следующий на %g больше. Без повторов."), a.Damage, a.Count, a.Radius, a.SplashDamage, a.BonusDamage)
	case p.Wallpin:
		return fmt.Sprintf(altarText("%g damage and %g m shove. A wall pins for %g s. Any pin adds %g damage.", "Урон %g, толчок на %g м. У стены обездвиживает на %g с. Пригвождение добавляет %g урона."), a.Damage, a.Radius, a.RootDuration, a.BonusDamage)
	case p.QuarryBell:
		return fmt.Sprintf(altarText("Mark for %g s. Next wound bursts for %g on target, %g within %.4g m. Add half the wound, up to %g.", "Метка на %g с. Следующая рана вызывает взрыв на %g по цели и %g в радиусе %.4g м. Бонус всем — половина урона раны, до %g."), a.Duration, a.Damage, a.SplashDamage, a.Radius, a.BonusDamage)
	case p.FletchingWind:
		return fmt.Sprintf(altarText("Width %g m, up to %g s; ends after %d ordinary shots caught. Enemy contact: %g damage once, slows %g s.", "Ширина %g м, до %g с; исчезает, поймав %d обычных снарядов. Враг при касании: разово %g урона, замедление %g с."), a.Radius*2, a.Duration, a.Count, a.Damage, a.SlowDuration)
	default:
		return fmt.Sprintf(altarText("Fly %g m for %g. Return to your position at the turn for %g, plus %g against foes hit twice.", "Пролёт до %g м на %g урона. Возврат к вашей позиции в момент разворота наносит %g, по задетым дважды ещё %g."), a.Radius, a.Damage, a.LastDamage, a.BonusDamage)
	}
}
func rangerEmblem46(id p.SkillID, x, y int32, c color.RGBA) {
	ln := func(v ...int32) {
		for i := 2; i < len(v); i += 2 {
			rl.DrawLineEx(rl.Vector2{X: float32(x + v[i-2]), Y: float32(y + v[i-1])}, rl.Vector2{X: float32(x + v[i]), Y: float32(y + v[i+1])}, 2.4, c)
		}
	}
	switch id {
	case p.HareTurn:
		ln(-15, 8, -8, 3, -13, -12, -6, -8, -2, 0, 1, -17, 6, -14, 5, -4, 12, 2, 15, 7, 9, 10, 1, 7, -4, 14, -13, 15)
		ln(-16, -1, -11, -1)
	case p.Flintskip:
		ln(-17, 11, -7, 4, 0, 12, 14, -10)
		ln(4, -11, 15, -14, 16, -3)
		ln(-11, 1, -6, -6, -1, -1)
	case p.Wallpin:
		ln(-15, 14, 9, -10)
		ln(1, -10, 11, -13, 10, -3)
		ln(13, -17, 16, -17, 16, 16, 11, 16)
		ln(-13, 6, -6, 8, -6, 14)
	case p.QuarryBell:
		ln(-11, 8, -8, 1, -7, -7, -3, -11, 3, -11, 7, -7, 8, 1, 12, 8, -11, 8)
		ln(-3, 12, 0, 15, 3, 12)
		ln(0, -11, 0, -16, 5, -18)
		ln(-14, -4, -17, 0, -16, 4)
	case p.FletchingWind:
		ln(-15, 14, -2, -6, 12, -16, 13, -8, 8, 1, -3, 9, -13, 10)
		ln(-8, 7, -7, 0)
		ln(1, 1, 7, 0)
		ln(-15, -8, -7, -11)
		ln(6, 11, 14, 7)
	case p.RoyalFalcon:
		ln(-17, -12, -6, -8, 0, -1, 5, -9, 10, -10, 15, -6, 8, -5, 7, 1, 16, -3, 12, 5, 4, 10, 0, 16, -4, 12, -3, 7, -12, 1, -17, -12)
		ln(-12, -7, -6, 0, 1, 5)
	}
}
func rvAdd(a, b point3) point3            { return rl.Vector3Add(a, b) }
func rvScale(a point3, x float32) point3  { return rl.Vector3Scale(a, x) }
func rvMix(a, b point3, t float32) point3 { return rl.Vector3Lerp(a, b, t) }
func rvSin(x float32) float32             { return float32(math.Sin(float64(x))) }
func rvCos(x float32) float32             { return float32(math.Cos(float64(x))) }
func rvPaint(hex uint32, opacity float32) color.RGBA {
	c := rgb(hex)
	c.A = uint8(255 * max(0, min(float32(1), opacity)))
	return c
}
func rvRod(a, b point3, r1, r2 float32, c color.RGBA) {
	if rl.Vector3Distance(a, b) > .001 && r1+r2 > .001 {
		rl.DrawCylinderEx(a, b, r1, r2, 5, c)
	}
}
func rvLeaf(tip, root, side point3, c1, c2 color.RGBA) {
	mid := rvMix(root, tip, .45)
	a := rvAdd(mid, side)
	b := rvAdd(mid, rvScale(side, -1))
	ridge := rvAdd(mid, v3(0, .035, 0))
	// Double sided panels leave the tapered feather readable from either camera angle.
	for i, tr := range [4][3]point3{{root, a, ridge}, {a, tip, ridge}, {tip, b, ridge}, {b, root, ridge}} {
		c := c1
		if i >= 2 {
			c = c2
		}
		rl.DrawTriangle3D(tr[0], tr[1], tr[2], c)
		rl.DrawTriangle3D(tr[2], tr[1], tr[0], c)
	}
}
func rvArrow(a, b point3, age, travel float32, metal, plume uint32, fat float32) {
	d := rl.Vector3Normalize(rl.Vector3Subtract(b, a))
	side := v3(d.Z, 0, -d.X)
	tip := rvMix(a, b, min(float32(1), max(0, age/travel)))
	fade := min(float32(1), max(0, 1-(age-travel)*4))
	if fade <= 0 {
		return
	}
	pos := func(s float32) point3 { return rvAdd(tip, rvScale(d, -s)) }
	rvRod(pos(.88), pos(.16), .026*fat, .03*fat, rvPaint(0x53432f, fade))
	rvRod(pos(.26), tip, .083*fat, 0, rvPaint(metal, fade))
	for _, sign := range []float32{-1, 1} {
		rvLeaf(rvAdd(pos(.92), rvScale(side, sign*.15*fat)), pos(.61), v3(0, .045, 0), rvPaint(plume, fade), rvPaint(metal, fade*.9))
	}
	if age < travel {
		rvRod(rvMix(a, tip, .62), pos(.5), .016, .031, rvPaint(plume, .85))
	}
}

// Instant confirmed shots are already embedded on the contact tick. The bright
// shaft-line decays quickly; only chips and fletching linger after damage.
func rvHitArrow(a, b point3, age float32, metal, plume uint32, fat float32) {
	rvArrow(a, b, age+.07, .07, metal, plume, fat)
	if age < .14 {
		f := max(float32(0), 1-age/.14)
		rvRod(a, b, .012*fat*f, .035*fat*f, rvPaint(plume, .85*f))
	}
}
func rangerVisual46(r *Renderer, s p.Snapshot, a p.Area) {
	fx := &r.skillLight
	age := max(float32(0), frameTime(s)-float32(a.CastTick)/p.TickRate)
	from := worldPosition(a.Center, 1.08)
	cast, attached := r.effects.sockets46(a)
	if attached && (a.Skill == p.Wallpin || a.Skill == p.Flintskip) {
		from = cast.tip
	}
	end := func(i int, h float32) point3 { return worldPosition(a.Path[i], h) }
	side2 := a.Direction.Perp()
	side := v3(side2.X, 0, side2.Y)
	switch a.Skill {
	case p.HareTurn:
		if len(a.Path) < 2 {
			return
		}
		t := animStep(age / .5)
		radius := float32(config.HareSnareRadius) * (1 - .91*t)
		fx.floor(lightRipple, a.Center, radius*1.12, -t, 0x88fa50, 1-t)
		// A braided pair of thorn vines tightens around the takeoff point.
		for j := range 2 {
			at := func(k float32) point3 {
				ang := k*math.Pi*2 + t*2 + float32(j)*math.Pi
				twist := k*math.Pi*10 + float32(j)*math.Pi
				d := radius + .086*rvCos(twist)
				return worldPosition(a.Center.Add(p.Vec2{X: rvCos(ang) * d, Y: rvSin(ang) * d}), .18+.34*t+.12*rvSin(twist))
			}
			for i := range 32 {
				a, b := at(float32(i)/32), at(float32(i+1)/32)
				fx.strip(lightRay, a, b, .10, .10, []uint32{0x69ed57, 0xffd06a}[j], 1-t)
				if i%4 == 0 {
					q := rvAdd(rvMix(a, from, .27), v3(0, .29, 0))
					fx.strip(lightFeather, a, q, .105, .1, 0xc0ff53, 1-t)
				}
			}
		}
		landing := end(len(a.Path)-1, .13)
		for _, sign := range []float32{-1, 1} {
			fx.strip(lightSpark, rvAdd(from, rvScale(side, .24*sign)), rvAdd(landing, rvScale(side, .48*sign)), .26, .04, 0x6fff9c, 1-t)
		}
		fx.beam(from, end(0, .96), .126, 0x9cff73, 1-t)
		if a.VolleyCount > 0 {
			fx.burst(end(0, .96), age, 1.04, 0xb7ff75, 13)
		}
		if a.VolleyCount == 2 && len(a.Path) > 2 {
			fx.beam(end(0, .96), end(1, .96), .16, 0xffed60, 1-t)
		}
	case p.Flintskip:
		last := from
		for i := range a.Path {
			dst := end(i, .98)
			t := age - float32(i)*.055
			fade := g46Fade(max(0, t) / .37)
			color := []uint32{0xffb134, 0xff7c12, 0xff481b, 0xff2956}[min(3, i)]
			// Show the entire resolved path at contact and send a hot core along it.
			fx.strip(lightRay, last, dst, .10, .2, color, .69*fade)
			if t >= 0 && t < .34 {
				tip := rvMix(last, dst, min(float32(1), t/.063))
				fx.beam(rvMix(last, tip, animStep(t/.29)), tip, .16, color, fade)
				fx.glow(tip, .58, color, fade)
				if i < a.VolleyCount {
					fx.burst(dst, t, 1.05+float32(i)*.21, color, 12+2*i)
				}
			}
			last = dst
		}
	case p.Wallpin:
		if len(a.Path) == 0 {
			return
		}
		dst := end(len(a.Path)-1, .92)
		t := animStep(age / .48)
		rvHitArrow(from, dst, age, 0xe8ecff, 0xd6442b, 2.4)
		fx.strip(lightSpark, from, dst, .14, .42, 0xff401e, 1-t)
		fx.beam(from, dst, .115, 0xff8024, 1-t)
		if a.VolleyCount > 0 {
			fx.burst(dst, age, 1.45, 0xff721d, 16)
			axis := rl.Vector3Normalize(rl.Vector3Subtract(dst, from))
			for j := range 3 {
				center := rvMix(from, dst, .43+.21*float32(j)+.14*t)
				size := .53 - .1*float32(j)
				fx.plane(lightRipple, center, rvScale(side, size), v3(0, size, 0), 0xff8a49, 1-t)
			}
			if a.StrongFinal {
				for _, sign := range []float32{-1, 1} {
					base := rvAdd(rvAdd(dst, rvScale(axis, -.27)), rvScale(side, sign*.77))
					base.Y = .07
					fx.beam(base, rvAdd(dst, v3(0, .44, 0)), .19, 0xff5635, 1-t)
				}
			}
		}
	case p.QuarryBell:
		at := worldPosition(a.Center, 2.86)
		if a.StrongFinal {
			t := animStep(age / .42)
			fx.floor(lightRipple, a.Center, a.Radius*t*1.14, age, 0xff9b27, 1-t)
			fx.burst(at, age, 1.74, 0xffab29, 18)
			for _, q := range a.Path {
				fx.strip(lightSpark, at, worldPosition(q, .61), .3, .063, 0xffca71, 1-t)
			}
			return
		}
		if len(a.Path) > 0 && age < .19 {
			src := end(0, 1.15)
			if attached {
				src = cast.tip
			}
			rvArrow(src, at, age, .14, 0xf4cb74, 0xcf8e5e, .75)
		}
		// A hanging, swinging bell inside a broken, rotating sight.
		sway := rvSin(age*7) * .14
		top := rvAdd(at, rvScale(fx.right, sway))
		base := rvAdd(top, rvAdd(v3(0, -.38, 0), rvScale(fx.right, sway)))
		rvRod(top, base, .094, .24, rgb(0xb8752c))
		rvRod(rvAdd(base, v3(0, .08, 0)), base, .255, .282, rgb(0xffcd6e))
		rl.DrawSphereEx(rvAdd(base, v3(0, -.07, 0)), .08, 5, 8, rgb(0xffac20))
		center := rvAdd(at, v3(0, -.19, 0))
		fx.glow(center, 1.04, 0xff7516, .72)
		for j := range 4 {
			u := float32(j)*math.Pi*.5 + .34*rvSin(age*3)
			axis := rvAdd(rvScale(fx.right, rvCos(u)), rvScale(fx.up, rvSin(u)))
			q := rvAdd(center, rvScale(axis, .56))
			fx.beam(rvAdd(center, rvScale(axis, .39)), q, .092, 0xffbc28, .98)
			fx.star(q, .245, 0xffae33, .95)
		}
		fx.floor(lightRipple, a.Center, .81+.08*rvSin(age*5), age, 0xff981a, .87)
	case p.FletchingWind:
		if len(a.Path) < 2 {
			return
		}
		left, right := end(0, .14), end(1, .14)
		now := frameTime(s)
		life := min(float32(1), max(float32(0), (a.Until-now)/.25))
		normal := worldPosition(a.Direction, 0)
		fx.beam(left, right, .13, 0x40fddb, life)
		for i := range 16 {
			u := (float32(i) + .5) / 16
			theta := now*4 + u*7
			foot := rvMix(left, right, u)
			h := 1.4 + .4*rvSin(theta) + .38*rvCos(2*theta)
			tip := rvAdd(foot, rvAdd(rvScale(normal, .23*rvSin(theta)), v3(0, h, 0)))
			fx.strip(lightSpark, foot, tip, .45, .12, 0x26c9c4, life*.46)
		}
		for i := range 22 {
			u := float32(math.Mod(float64(now*.39+float32(i)*.618), 1))
			phase := now*5 + float32(i)*2.4
			y := .23 + float32(i%5)*.29 + .17*rvCos(phase)
			root := rvAdd(rvMix(left, right, u), rvAdd(v3(0, y, 0), rvScale(normal, .16*rvSin(phase))))
			tip := rvAdd(root, rvAdd(rvScale(side, .41+.32*rvCos(phase)), v3(0, .5+.28*rvSin(phase), 0)))
			fx.strip(lightFeather, root, tip, .14, .14, 0x7affd9, life*rvSin(u*math.Pi))
		}
		for i := range a.VolleyCount {
			q := rvMix(left, right, float32(i+1)/float32(a.VolleyCount+1))
			fx.star(rvAdd(q, v3(0, .22, 0)), .47, 0xbbffed, life)
		}
		if len(a.Path) > 2 {
			at := end(2, 1.1)
			fx.burst(at, age, 1.46, 0x98ffcb, 17)
			if len(a.Path) > 3 {
				fx.beam(at, end(3, 1), .18, 0x7cffaa, g46Fade(age/.35))
			}
		}
	case p.RoyalFalcon:
		if len(a.Path) < 2 {
			return
		}
		flight := a.Path[1].Sub(a.Path[0])
		dir := flight.Normalize()
		if dir == (p.Vec2{}) {
			dir = p.Vec2{Y: 1}
		}
		u := min(float32(1), a.Center.Distance(a.Path[0])/max(float32(.01), flight.Length()))
		loft := 1.15 + 1.1*rvSin(u*3.14)
		// Sub-tick drawing moves the silhouette forward but never beyond its server endpoint.
		ahead := min(a.Center.Distance(a.Path[1]), max(float32(0), s.FrameOffset)*16)
		returning := a.VolleyCount == 2
		bank, lift := float32(0), float32(0)
		if returning && len(a.Path) > 2 && age < 4.0/p.TickRate {
			// The server pauses four ticks to turn. Bank the silhouette through
			// that arc instead of flipping it, staying on its confirmed center.
			in := a.Path[0].Sub(a.Path[2]).Normalize()
			start := math.Atan2(float64(in.X), float64(in.Y))
			end := math.Atan2(float64(dir.X), float64(dir.Y))
			angle := math.Atan2(math.Sin(end-start), math.Cos(end-start))
			turn := max(float32(0), min(float32(1), age*p.TickRate/4))
			yaw := start + angle*float64(turn*turn*(3-2*turn))
			dir = p.Vec2{X: float32(math.Sin(yaw)), Y: float32(math.Cos(yaw))}
			lift = rvSin(turn * math.Pi)
			bank = float32(math.Copysign(.64, angle)) * lift
			ahead = 0
		}
		base := worldPosition(a.Center.Add(dir.Mul(ahead)), loft+.3*lift)
		if attached && !returning {
			base = rvMix(cast.palm, base, animStep(age/.115))
		}
		rvFalcon46(fx, base, dir, frameTime(s), returning, bank)
	}
}
func rvFalcon46(fx *skillLightBatch, base point3, dir p.Vec2, now float32, returning bool, bank float32) {
	d := v3(dir.X, 0, dir.Y)
	side := v3(dir.Y, 0, -dir.X)
	co, si := rvCos(bank), rvSin(bank)
	q := func(x, y, z float32) point3 {
		return rvAdd(base, rvAdd(rvScale(side, x*co-y*si), rvAdd(v3(0, x*si+y*co, 0), rvScale(d, z))))
	}
	bronze, cream, dark := rgb(0xa56635), rgb(0xffedb2), rgb(0x302039)
	glint := uint32(0xff8a19)
	if returning {
		glint = 0x40fdda
		bronze = rgb(0x277f83)
	}
	flap := rvSin(now * 12)
	fx.glow(base, 1.52, glint, .72)
	fx.star(q(0, .15, .4), .48, 0xffdb73, .96)
	for j := -1; j <= 1; j++ {
		x := float32(j) * .25
		fx.strip(lightSpark, q(x, -.1, -.38), q(2*x, .04, -2.36), .24, .04, glint, .84)
	}
	rvRod(q(0, 0, -.42), q(0, .06, .24), .135, .19, bronze)
	rvRod(q(0, .05, .22), q(0, .16, .42), .15, .095, cream)
	rvRod(q(0, .12, .4), q(0, .08, .56), .078, .005, dark)
	for _, sign := range []float32{-1, 1} {
		root := q(sign*.075, .04, .16)
		elbow := q(sign*.64, .21+.23*flap, .35)
		outer := q(sign*1.41, .2+.65*flap, .17)
		rvLeaf(elbow, root, rvScale(d, .32), bronze, cream)
		rvLeaf(outer, elbow, rvScale(d, .23), bronze, cream)
		fx.beam(elbow, outer, .101, glint, .78)
		for j := range 10 {
			u := float32(j) / 9
			tip := q(sign*(1.71-1.42*u), .10+flap*(.74-.50*u), -.13-.66*u-.14*rvSin(u*math.Pi))
			fore := q(sign*(1.31-1.12*u), .16+flap*(.56-.4*u), .19+.23*rvSin(u*math.Pi))
			rvLeaf(tip, fore, rvScale(side, .112), cream, bronze)
			fx.strip(lightFeather, fore, tip, .11, .08, glint, .84)
			if j%3 == 0 {
				prev := tip
				for k := range 10 {
					t := float32(k+1) * .1
					next := q(sign*(1.71-1.42*u+.24*t), .1+rvSin(now*12-1.95*t)*(.74-.5*u), -.13-.66*u-.14*rvSin(u*math.Pi)-t*(2.35-.6*u))
					fx.strip(lightRay, prev, next, .12, .12, glint, .88*(1-t))
					prev = next
				}
			}
		}
	}
	for j := -1; j <= 1; j++ {
		rvLeaf(q(float32(j)*.24, -.03, -.83+.07*float32(j*j)), q(float32(j)*.06, .02, -.23), rvScale(side, .085), dark, cream)
	}
}
