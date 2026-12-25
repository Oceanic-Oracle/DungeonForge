package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

type fireSample struct {
	root, tip point3
	at        float32
}

// A short blade ribbon belongs to the blade itself, not the attack's
// hit radius. Both ordinary Guardian attacks and Morgrave use the cold
// stroke; the Avatar retains its longer orange burning blade.
type bladeRibbonStyle struct {
	life, opacity, inset float32
	tint                 color.RGBA
}

func coldBladeRibbon() bladeRibbonStyle { return bladeRibbonStyle{.065, .36, .44, rgb(0xc9eaff)} }
func hotBladeRibbon() bladeRibbonStyle  { return bladeRibbonStyle{.135, .55, .26, rgb(0xff6420)} }

func drawBladeRibbon(points []fireSample, now float32, style bladeRibbonStyle) {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		col := rl.Fade(style.tint, style.opacity*swingEase(1-(now-a.at)/style.life))
		x, y := rl.Vector3Lerp(a.root, a.tip, style.inset), rl.Vector3Lerp(b.root, b.tip, style.inset)
		surfaceQuad(x, a.tip, b.tip, y, col)
		surfaceQuad(y, b.tip, a.tip, x, col)
	}
}

// There is one Guardian slot per party. Retain a short, bounded history
// of the socket in world space, never reproject it through the current aim.
type fireHistory struct {
	owner  p.EntityID
	points [12]fireSample
	count  int
}
type bladeMotion struct {
	batch *flameBatch

	history                     *fireHistory
	swordTip                    *point3
	age, span, start, heat, now float32
	attack                      p.Area
}

func (f *skillFrame) motion(hero p.PlayerState) bladeMotion {
	if f == nil || hero.Dead || hero.Class != p.Guardian {
		return bladeMotion{}
	}
	now := frameTime(f.snapshot)
	m := bladeMotion{batch: f.fire, now: now, heat: armorHeat(hero, now)}
	if f.embers.owner != hero.ID || m.heat == 0 {
		f.embers = fireHistory{owner: hero.ID}
	}
	if hero.AttackPending {
		if m.heat > 0 {
			m.history = &f.embers
		} else if swing := f.swords[hero.ID]; swing != nil && hero.AttackDuration > 0 {
			t := swordTempo(1 - hero.AttackStateLeft/hero.AttackDuration)
			if t >= .40 && t <= .80 {
				m.history = &swing.trail
			}
		}
		m.swordTip = &f.swordTip
	}
	for _, a := range f.snapshot.Areas {
		if a.Skill != p.Cleave || a.Owner != hero.ID || len(a.Path) == 0 {
			continue
		}
		m.attack = a
		m.age = now - float32(a.CastTick)/p.TickRate
		m.span = math.Pi
		if a.Direction == (p.Vec2{}) {
			m.span *= 2
		}
		m.start = float32(math.Atan2(float64(a.Path[0].X), float64(a.Path[0].Y))) - math.Pi/2
	}
	return m
}
func heatLevel(h p.PlayerState, now float32) float32 {
	if h.Dead || h.AvatarUntil <= now {
		return 0
	}
	return swingEase((now - float32(h.AvatarStart)/p.TickRate - .08) / .24)
}
func (m bladeMotion) weight() float32 {
	if m.span == 0 {
		return 0
	}
	return swingEase((.48 - m.age) / .21)
}
func (m bladeMotion) duration() float32 { return .16 + .06*(m.span/math.Pi-1) }

// Torso rotation supplies most of a spin. The wrist leads into recovery.
func (m bladeMotion) angles(age float32) (body, wrist float32) {
	t := min(float32(1), max(float32(0), age/m.duration()))
	wrist = -.53 + 1.31*t
	body = m.start + m.span*t - wrist
	return
}
func (m bladeMotion) turn(yaw float32) float32 {
	body, _ := m.angles(m.age)
	delta := float64(body - yaw)
	return yaw + float32(math.Atan2(math.Sin(delta), math.Cos(delta)))*m.weight()
}
func (m bladeMotion) grip(age float32) (point3, point3) {
	_, w := m.angles(age)
	t := min(float32(1), age/m.duration())
	return v3(-.44+.46*t, 1.26-.26*t, .72+.12*float32(math.Sin(math.Pi*float64(t)))), radial(float64(w))
}
func (m bladeMotion) edge(age float32) (point3, point3, point3) {
	yaw, _ := m.angles(age)
	hand, axis := m.grip(age)
	base := modelTransform(worldPosition(m.attack.Center, 0), v3(1, 1, 1), yaw)
	hand = rl.Vector3Transform(hand, base)
	axis = rl.Vector3Transform(axis, rl.MatrixRotateY(-yaw))
	root := rl.Vector3Add(hand, rl.Vector3Scale(axis, .147))
	tip := rl.Vector3Add(root, rl.Vector3Scale(axis, .992*(1+config.AvatarReachBonus*m.heat)))
	d := rl.Vector3Subtract(tip, worldPosition(m.attack.Center, tip.Y))
	air := rl.Vector3Add(worldPosition(m.attack.Center, tip.Y), rl.Vector3Scale(rl.Vector3Normalize(d), m.attack.Radius))
	return root, tip, air
}
func (m bladeMotion) trail() {
	if m.span == 0 || m.age > m.duration()+.17 {
		return
	}
	var a, b, c point3
	for i := 0; i <= 36; i++ {
		age := max(0, m.age-.17) + (min(m.duration(), m.age)-max(0, m.age-.17))*float32(i)/36
		x, y, z := m.edge(age)
		if i > 0 {
			fade := swingEase(1 - (m.age-age)/.17)
			band := func(u, v, w, q point3, col color.RGBA) {
				surfaceQuad(u, v, w, q, col)
				surfaceQuad(q, w, v, u, col)
			}
			power := float32(.68 + .28*math.Sin(float64(age)*179))
			band(a, rl.Vector3Lerp(a, b, .86), rl.Vector3Lerp(x, y, .86), x, rl.Fade(white, fade*power*.6))
			band(b, rl.Vector3Lerp(b, c, .91), rl.Vector3Lerp(y, z, .91), y, rl.Fade(rgb(0xcfe8ff), fade*power*.39))
			band(rl.Vector3Lerp(b, c, .91), c, z, rl.Vector3Lerp(y, z, .91), rl.Fade(white, fade))
			edge := rgb(0xff8234)
			if m.heat == 0 {
				edge = white
			}
			band(rl.Vector3Lerp(a, b, .86), b, y, rl.Vector3Lerp(x, y, .86), rl.Fade(edge, fade))
		}
		a, b, c = x, y, z
	}
}
func drawContacts(a p.Area, now float32) {
	t := now - float32(a.CastTick)/p.TickRate
	if t < 0 || t > .18 || len(a.Path) < 2 {
		return
	}
	for _, hit := range a.Path[1:] {
		d := hit.Sub(a.Center).Normalize()
		for i := -2; i <= 2; i++ {
			v := d.Add(d.Perp().Mul(float32(i) * .45))
			at := func(t float32) point3 { return worldPosition(hit.Add(v.Mul(t*4)), 1+t*float32(i+3)-t*t*10) }
			rl.DrawCylinderEx(at(t), at(t+.038), .035*(1-t/.18), 0, 4, rgb(0xffdc92))
		}
	}
}
func (m bladeMotion) fire(root, tip point3) {
	if m.swordTip != nil && m.weight() == 0 {
		*m.swordTip = tip
	}
	if h := m.history; h != nil && m.weight() == 0 {
		style := hotBladeRibbon()
		if m.heat == 0 {
			style = coldBladeRibbon()
		}
		n := 0
		for _, sample := range h.points[:h.count] {
			age := m.now - sample.at
			if age >= 0 && age < style.life && rl.Vector3Distance(sample.root, root) < 2 {
				h.points[n] = sample
				n++
			}
		}
		if n == len(h.points) {
			copy(h.points[:], h.points[1:])
			n--
		}
		if n == 0 || m.now-h.points[n-1].at > .006 {
			h.points[n] = fireSample{root, tip, m.now}
			n++
		}
		h.count = n
		drawBladeRibbon(h.points[:n], m.now, style)
	}
	if m.heat <= 0 {
		return
	}
	rl.DrawCylinderEx(root, tip, .077, .022, 6, rl.Fade(rgb(0xffb335), m.heat))
	m.batch.add(flame{root, rl.Vector3Subtract(tip, root), .36, 1, 0, m.heat, bladeFire})
}
