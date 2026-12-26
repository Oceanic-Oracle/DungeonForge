package render

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

type dashInk struct{ shadow, silk, edge uint32 }

func dashColors(class protocol.ClassID) dashInk {
	switch class {
	case protocol.Guardian:
		return dashInk{0x425b81, 0xa6cde9, 0xe6f4ff}
	case protocol.Cleric:
		return dashInk{0x845d34, 0xf2cc87, 0xffefd8}
	case protocol.Ranger:
		return dashInk{0x375b55, 0x88c8ae, 0xd7f0cc}
	default:
		return dashInk{0x5c5050, 0xbda991, 0xe4d7b8}
	}
}

// A small pleated slipstream caught by the character's shoulders and heels.
// The center is translucent and the outer vertices vanish into the scene;
// the stone under an ordinary dodge remains unmarked.
type dashStroke struct {
	inset, span, side, height, width, opacity, curl float32
	tint                                            uint32
}

func appendDashStroke(b *kingWakeFX, route view.DashRoute, travel, age, seed float32, cam rl.Camera3D, s dashStroke) {
	fade := swingEase((.275 - age) / .19)
	scale := swingEase(route.Length / .85)
	head := travel - s.inset*scale - .34*swingEase(age/.25)
	span := min(head, s.span*min(float32(1), route.Length/2.5)) * (.62 + .38*fade)
	if fade <= 0 || span < .035 {
		return
	}
	const sections = 7
	var prev [3]wakeVertex
	for j := 0; j <= sections; j++ {
		u := float32(j) / sections // near the body -> old end of fold
		at, dir := route.At(head - span*u)
		side := dir.Perp()
		billow := kingSin(u*3.65 + seed + s.curl)
		k := kingSin(math.Pi * u)
		sideOffset := s.side*(.78+.38*u) + (.08*u+.062*(1-fade))*billow
		center := worldPosition(at.Add(side.Mul(scale*sideOffset)), s.height+.12*k+.16*u*(1-fade)+.07*u*billow)
		eye := rl.Vector3Normalize(rl.Vector3Subtract(cam.Position, center))
		normal := rl.Vector3Normalize(rl.Vector3CrossProduct(worldPosition(dir, 0), eye))
		if rl.Vector3LengthSqr(normal) < .5 {
			normal = v3(0, 1, 0)
		}
		w := s.width * scale * (.18 + .82*k) * (.55 + .45*fade)
		col := wakeColor(s.tint, s.opacity*fade*scale*(.4+.6*(1-u))*k)
		edge := col
		edge.A = 0
		row := [3]wakeVertex{{rl.Vector3Subtract(center, rl.Vector3Scale(normal, w)), edge}, {center, col}, {rl.Vector3Add(center, rl.Vector3Scale(normal, w)), edge}}
		if j > 0 {
			b.quad(prev[0], prev[1], row[1], row[0])
			b.quad(prev[1], prev[2], row[2], row[1])
		}
		prev = row
	}
}

// A blink folds inward at takeoff and opens at the destination. Isolated
// rising motes, never a ribbon between endpoints or a ring on the floor.
func appendBlink(b *kingWakeFX, e protocol.DashEffect, age, seed float32, cam rl.Camera3D) {
	t := min(float32(1), age/.32)
	for end := 0; end < 2; end++ {
		at := e.From
		radius := .61*(1-t) + .11
		rise := .67 * t
		accent := uint32(0xa6d7ef)
		if end == 1 {
			at = e.To
			radius = .18 + .49*t
			rise = .60 * (1 - t)
			accent = 0xffdda1
		}
		for i := 0; i < 8; i++ {
			phase := seed + float32(i)*2.39996
			dir := protocol.Vec2{X: kingCos(phase), Y: kingSin(phase)}
			pos := at.Add(dir.Mul(radius * (.69 + .22*kingSin(phase*3))))
			center := worldPosition(pos, .20+float32(i%4)*.33+rise)
			eye := rl.Vector3Normalize(rl.Vector3Subtract(cam.Position, center))
			across := rl.Vector3Normalize(rl.Vector3CrossProduct(v3(0, 1, 0), eye))
			if rl.Vector3LengthSqr(across) < .5 {
				across = v3(1, 0, 0)
			}
			size := (1 - t) * (.16 + .075*kingCos(phase))
			top := rl.Vector3Add(center, worldPosition(dir.Mul(size*.46), size))
			low := rl.Vector3Add(center, worldPosition(dir.Mul(-size*.34), -size*1.5))
			w := rl.Vector3Scale(across, size*.34)
			core := wakeVertex{center, wakeColor(accent, (1-t)*.92)}
			edge := wakeColor(accent, 0)
			tips := [4]wakeVertex{{top, edge}, {rl.Vector3Add(center, w), edge}, {low, edge}, {rl.Vector3Subtract(center, w), edge}}
			for k := range tips {
				b.tri(core, tips[k], tips[(k+1)%4])
			}
		}
	}
}
func (r *Renderer) drawDashEffects(s protocol.Snapshot) {
	b := &r.dashWake
	b.count = 0
	for _, e := range s.Dashes {
		age := dashAge(s, e)
		if age >= .32 {
			continue
		}
		var class protocol.ClassID
		var at protocol.Vec2
		found := false
		for _, h := range s.Players {
			if h.ID == e.EntityID {
				at, class, found = h.Position, h.Class, !h.Dead
				break
			}
		}
		if !found {
			for _, n := range s.Enemies {
				if n.ID == e.EntityID {
					at, found = n.Position, !n.Dead
					break
				}
			}
		}
		if !found && !e.Teleport {
			continue
		}
		// 4 folds * 7 segments * 12 vertices; a blink uses only 192.
		const maxEvent = 4 * 7 * 12
		if b.count+maxEvent > kingWakeVertices {
			b.drawMesh()
			b.count = 0
		}
		b.storage()
		seed := float32((uint64(e.EntityID)*97+e.StartTick)%37) * .86
		if e.Teleport {
			appendBlink(b, e, age, seed, r.camera)
			continue
		}
		route := view.Route(e)
		travel := route.Travel(at)
		if travel <= .05 {
			continue
		}
		ink := dashColors(class)
		for _, fold := range [...]dashStroke{
			{.07, 2.25, -.13, .77, .32, .54, .15, ink.shadow}, // broad, dark cloth under the lit seam
			{.09, 2.70, -.21, .94, .18, .81, .65, ink.silk},
			{.12, 2.24, -.26, 1.00, .061, .93, .92, ink.edge},
			{.19, 1.55, .23, .39, .115, .70, 3.54, ink.silk},
		} {
			appendDashStroke(b, route, travel, age, seed, r.camera, fold)
		}
	}
	b.drawMesh()
}
