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
	{p.HareTurn, "Заячья петля", "Выстрелите вперёд и отпрыгните назад. Этот прыжок не даёт неуязвимости.", [4][2]string{{"+7 countershot damage.", "+7 к урону ответной стрелы."}, {"+1.2 m backward spring.", "+1,2 м к длине отскока."}, {"Slow the first target for 1.5 s.", "Замедляет первую цель на 1,5 с."}, {"Pierce to a second foe for 70% damage.", "Стрела пробивает первую цель и наносит второй 70% урона."}}},
	{p.Flintskip, "Скачущий кремень", "Кремнёвый наконечник отскакивает от первой цели в соседнего врага. Каждый отскок ищет новую цель.", [4][2]string{{"+6 first impact damage.", "+6 к урону первого попадания."}, {"+2 m bounce reach.", "+2 м к дальности отскока."}, {"+9 damage per ricochet.", "+9 к урону отскока."}, {"The flint can jump to one more foe.", "Кремень перескакивает ещё на одного врага."}}},
	{p.Wallpin, "Пригвоздить", "Тяжёлая стрела отталкивает первого врага. Если тот упирается в стену или препятствие, пригвождает его.", [4][2]string{{"+8 ironhead damage.", "+8 к урону тяжёлого наконечника."}, {"+1 m shove distance.", "+1 м к дальности отбрасывания."}, {"+0.75 s pin duration.", "+0,75 с к обездвиживанию."}, {"Already slowed foes can be pinned in the open.", "Замедленных врагов можно пригвоздить и без стены."}}},
	{p.QuarryBell, "Ловчий бубенец", "Пометьте врага бубенцом. Следующее ранение разобьёт его, нанеся урон цели и врагам рядом.", [4][2]string{{"Spend 5 less mana on the bell.", "Бубенец стоит на 5 маны меньше."}, {"+1.2 m shatter radius.", "+1,2 м к радиусу осколков."}, {"+16 shatter damage to the quarry.", "+16 к урону по отмеченной цели."}, {"Bell fragments root struck foes for 1 s.", "Осколки обездвиживают задетых врагов на 1 с."}}},
	{p.FletchingWind, "Перьевая завеса", "Поперечный ветер рвёт вражеские стрелы, сети, обычные заряды и сферы духов. Магию босса не останавливает.", [4][2]string{{"+1 s crosswind duration.", "+1 с к длительности завесы."}, {"+1.5 m curtain width.", "+1,5 м к ширине завесы."}, {"Catch two additional projectiles.", "Завеса перехватывает ещё два снаряда."}, {"Each catch sends a 16-damage splinter to its visible shooter within 14 m.", "За перехват стрелок в прямой видимости до 14 м получает 16 урона."}}},
	{p.RoyalFalcon, "Королевский сапсан", "Сапсан пронзает строй и в точке разворота берёт курс на вашу новую позицию. Каждый пролёт бьёт врага лишь раз.", [4][2]string{{"Spend 10 less mana to call the falcon.", "Призыв сокола стоит на 10 маны меньше."}, {"+2.5 m outbound reach.", "+2,5 м к дальности первого пролёта."}, {"Returning wings hasten crossed allies by 30% for 1.5 s.", "На обратном пути крылья ускоряют задетых союзников на 30% на 1,5 с."}, {"The homeward rake deals 24 more damage.", "Обратный пролёт наносит на 24 урона больше."}}},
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
		return fmt.Sprintf(altarText("Arrow: %g damage. Spring back %g m; no invulnerability.", "Стрела: %g урона. Отскок на %g м без неуязвимости."), a.Damage, a.Radius)
	case p.Flintskip:
		return fmt.Sprintf(altarText("%g first hit, then %d jumps of %g damage within %g m. No repeat hits.", "%g урона первой цели; затем отскоков: %d, по %g урона в пределах %g м. В одну цель дважды не бьёт."), a.Damage, a.Count, a.SplashDamage, a.Radius)
	case p.Wallpin:
		return fmt.Sprintf(altarText("%g damage; push %g m. Pin for %g s if blocked by scenery.", "%g урона; отталкивает на %g м. При столкновении со стеной обездвиживает на %g с."), a.Damage, a.Radius, a.RootDuration)
	case p.QuarryBell:
		return fmt.Sprintf(altarText("Mark for %g s. The next wound shatters it: %g to the quarry, %g within %g m.", "Метка на %g с. Следующее ранение разобьёт её: %g урона цели, %g соседям в пределах %g м."), a.Duration, a.Damage, a.SplashDamage, a.Radius)
	case p.FletchingWind:
		return fmt.Sprintf(altarText("%g m wide for %g s; catches %d ordinary enemy shots or nets, not boss magic.", "Ширина %g м, время %g с. Ловит до %d обычных снарядов и сетей, но не магию босса."), a.Radius*2, a.Duration, a.Count)
	default:
		return fmt.Sprintf(altarText("Swoop up to %g m for %g damage; at the turn, aim back at your new position for %g.", "Пролёт до %g м наносит %g урона; затем сапсан поворачивает к вашей новой позиции и наносит %g."), a.Radius, a.Damage, a.LastDamage)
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
func rvBurst(at point3, age float32, n int, metal, light uint32, scale float32) {
	if age < 0 || age > .43 {
		return
	}
	t := age / .43
	for i := 0; i < n; i++ {
		u := float32(i) * 2.39996
		dir := v3(rvCos(u), .4+float32(i%3)*.35, rvSin(u))
		q := rvAdd(at, rvScale(dir, t*scale))
		q.Y -= t * t * .6
		rvRod(rvAdd(q, rvScale(dir, -(.08+t*.16)*scale)), q, .026*(1-t), .012*(1-t), rvPaint([]uint32{metal, light}[i%2], 1-t))
	}
}
func rangerVisual46(r *Renderer, s p.Snapshot, a p.Area) {
	age := max(float32(0), frameTime(s)-float32(a.CastTick)/p.TickRate)
	from := worldPosition(a.Center, 1.08)
	end := func(i int, h float32) point3 { return worldPosition(a.Path[i], h) }
	side2 := a.Direction.Perp()
	side := v3(side2.X, 0, side2.Y)
	switch a.Skill {
	case p.HareTurn:
		if len(a.Path) < 2 {
			return
		}
		dst := end(0, .96)
		rvHitArrow(from, dst, age, 0xc0e5ca, 0x68cdae, 1)
		if a.VolleyCount > 0 {
			rvBurst(dst, age, 6, 0x9bd6c0, 0xecface, .45)
		}
		if a.VolleyCount == 2 && len(a.Path) > 2 {
			rvHitArrow(dst, end(1, .95), age, 0xe3f4bb, 0x74d9b6, .75)
		}
		landing := end(len(a.Path)-1, .13)
		for i := 0; i < 5; i++ {
			u := float32(i) / 5
			pos := rvMix(worldPosition(a.Center, .12), landing, u)
			pos = rvAdd(pos, rvScale(side, (.5-float32(i%2))*.24))
			t := age - u*.10
			if t < 0 || t > .37 {
				continue
			}
			f := t / .37
			leaf := rvAdd(pos, rvAdd(rvScale(side, rvSin(float32(i)*2.1)*f*.35), v3(0, rvSin(f*3.14)*.45, 0)))
			rvLeaf(rvAdd(leaf, rvScale(side, .17)), leaf, v3(0, .05, 0), rvPaint(0x89b79b, 1-f), rvPaint(0x4c766a, 1-f))
		}
	case p.Flintskip:
		last := from
		for i := range a.Path {
			dst := end(i, .98)
			t := age
			if t < .24 {
				rvHitArrow(last, dst, t, 0xffdd8d, 0xfea344, .8)
				rvRod(rvMix(last, dst, .10), dst, .012, .025, rvPaint(0xffbe5d, max(0, 1-t/.24)))
			}
			if i < a.VolleyCount {
				rvBurst(dst, t, 8, 0xe8933a, 0xffe189, .60)
			}
			last = dst
		}
	case p.Wallpin:
		if len(a.Path) == 0 {
			return
		}
		dst := end(0, .88)
		if len(a.Path) > 1 {
			dst = end(1, .88)
		}
		rvHitArrow(from, dst, age, 0xacb5c3, 0xbc6c43, 1.8)
		if a.VolleyCount > 0 {
			rvBurst(dst, age, 7, 0xd19361, 0xb7bdca, .55)
		}
		if a.StrongFinal {
			rvBurst(dst, age, 10, 0x88868b, 0xe0c7a6, .98)
			for i := 0; i < 2; i++ {
				o := rvAdd(dst, rvScale(side, (float32(i)-.5)*.24))
				rvRod(rvAdd(o, v3(0, .3, 0)), rvAdd(o, rvScale(side, (.5-float32(i))*.30)), .035, .004, rvPaint(0x37383b, 1-age))
			}
		}
	case p.QuarryBell:
		at := worldPosition(a.Center, 2.1)
		if a.StrongFinal {
			rvBurst(at, age, 14, 0xbf713c, 0xffdc87, 1.25)
			rvBurst(worldPosition(a.Center, .9), age-.04, 12, 0xb06e48, 0xe9a459, 1.5)
			return
		}
		if len(a.Path) > 0 && age < .19 {
			rvArrow(end(0, 1.15), at, age, .14, 0xf4cb74, 0xcf8e5e, .75)
		}
		sway := rvSin(age*6) * .08
		top := rvAdd(at, v3(sway, .28, 0))
		rvRod(rvAdd(top, v3(0, .18, 0)), top, .018, .022, rgb(0x7d4431))
		bottom := rvAdd(top, v3(sway, -.32, 0))
		rvRod(top, rvMix(top, bottom, .70), .08, .14, rgb(0xd39a53))
		rvRod(rvMix(top, bottom, .7), bottom, .14, .215, rgb(0xdba95b))
		rvRod(bottom, rvAdd(bottom, v3(0, -.045, 0)), .218, .203, rgb(0x714531))
		rl.DrawSphereEx(rvAdd(bottom, v3(sway, -.08, 0)), .062, 4, 6, rgb(0xffdc8e))
		for i := 0; i < 3; i++ {
			t := age*2.7 + float32(i)*2.1
			pos := rvAdd(top, v3(rvCos(t)*.32, .08*rvSin(t*2), rvSin(t)*.32))
			rvLeaf(rvAdd(pos, v3(.03, .12, .02)), pos, v3(.045, 0, 0), rgb(0xd5a552), rgb(0x77482d))
		}
	case p.FletchingWind:
		if len(a.Path) < 2 {
			return
		}
		left, right := end(0, .18), end(1, .18)
		for _, foot := range []point3{left, right} {
			rvRod(foot, rvAdd(foot, v3(0, 1.4, 0)), .055, .019, rgb(0x577566))
			rvLeaf(rvAdd(foot, v3(.18, 1.58, 0)), rvAdd(foot, v3(0, .94, 0)), rvScale(side, .12), rgb(0xcfe8b9), rgb(0x708c77))
		}
		ft := frameTime(s)
		// Counter-rotating wisps curl through the feathers; never draw a solid
		// wall or a polygon outlining the collision surface.
		normal := v3(a.Direction.X, 0, a.Direction.Y)
		for strand := 0; strand < 4; strand++ {
			wave := ft*.64 + float32(strand)*.27
			u := .5 + .32*rvSin(wave*2.7)
			sense := float32(1)
			if strand%2 == 1 {
				sense = -1
			}
			wisp := func(t float32) point3 {
				x := u + sense*(t-.5)*.34
				phase := t*4.4 + wave*5
				q := rvMix(left, right, x)
				q = rvAdd(q, rvScale(normal, .20*rvSin(phase)))
				q.Y += .26 + float32(strand)*.27 + .22*rvCos(phase)
				return q
			}
			last := wisp(0)
			for j := 1; j <= 6; j++ {
				t := float32(j) / 6
				next := wisp(t)
				belly := rvSin((t - 1.0/12.0) * 3.14)
				rvRod(last, next, .010+.018*belly, .013+.016*belly, rvPaint(0xa6e7d5, .18+.48*belly))
				last = next
			}
		}
		for i := 0; i < 6+a.VolleyCount; i++ {
			u := float32(math.Mod(float64(ft*.45+float32(i)*.145), 1))
			if i%2 != 0 {
				u = 1 - u
			}
			q := rvMix(left, right, u)
			phase := ft*6 + float32(i)*2.4
			q.Y += .2 + 1.35*float32(i%4)/3 + .18*rvSin(phase)
			sweep := rvScale(side, .32*rvCos(phase*.5))
			tip := rvAdd(q, rvAdd(sweep, v3(.08, .38, 0)))
			rvLeaf(tip, q, rvScale(side, .11), rgb(0xc9ead2), rgb(0x489e8c))
			rvRod(rvAdd(q, rvScale(side, -.4)), q, .01, .025, rvPaint(0x82c9bd, .72))
		}
		if len(a.Path) > 2 {
			at := end(2, 1.1)
			rvBurst(at, age, 9, 0xacdbc6, 0xe3d39b, .8)
			if len(a.Path) > 3 && age < .35 {
				rvHitArrow(at, end(3, 1), age, 0xbdeac9, 0x69beac, .8)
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
		rvFalcon46(base, dir, frameTime(s), returning, bank)
	}
}
func rvFalcon46(base point3, dir p.Vec2, now float32, returning bool, bank float32) {
	d := v3(dir.X, 0, dir.Y)
	side := v3(dir.Y, 0, -dir.X)
	co, si := rvCos(bank), rvSin(bank)
	q := func(x, y, z float32) point3 {
		return rvAdd(base, rvAdd(rvScale(side, x*co-y*si), rvAdd(v3(0, x*si+y*co, 0), rvScale(d, z))))
	}
	bronze, cream, dark := rgb(0x995738), rgb(0xffdf96), rgb(0x352f43)
	glint := uint32(0xe4b56d)
	if returning {
		glint = 0x94daca
	}
	flap := rvSin(now * 12)
	rvRod(q(0, 0, -.42), q(0, .06, .24), .135, .19, bronze)
	rvRod(q(0, .05, .22), q(0, .16, .42), .15, .095, cream)
	rvRod(q(0, .12, .4), q(0, .08, .56), .078, .005, dark)
	for _, sign := range []float32{-1, 1} {
		root := q(sign*.07, .04, .16)
		elbow := q(sign*.52, .14+.24*flap, .17)
		rvLeaf(elbow, root, rvScale(d, .26), bronze, cream)
		for j := 0; j < 5; j++ {
			u := float32(j) / 4
			tip := q(sign*(1.12-.33*u), .10+flap*(.43+.06*u), .13-.74*u)
			fore := q(sign*(.32+.16*(1-u)), .12+.19*flap, .12-.25*u)
			rvLeaf(tip, fore, rvScale(d, .092), []color.RGBA{bronze, cream}[j%2], dark)
			if j == 0 || j == 4 {
				tail := rvAdd(tip, rvScale(d, -1.0+.13*u))
				rvRod(tail, tip, .006, .035, rvPaint(glint, .74))
			}
		}
	}
	for j := -1; j <= 1; j++ {
		rvLeaf(q(float32(j)*.24, -.03, -.83+.07*float32(j*j)), q(float32(j)*.06, .02, -.23), rvScale(side, .085), dark, cream)
	}
}
