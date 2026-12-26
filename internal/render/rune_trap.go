package render

import (
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

// A runic binding seal. Only the raised crystal and the engraved inlays
// carry team colour, leaving the iron frame readable in both modes.
func runeTrap(hostile bool) rl.Mesh {
	var b sculpture
	glow := uint32(0xffbd38)
	if hostile {
		glow = 0xff3915
	}
	b.loft(slate, point3{}, 16, section{0, .56, .56, 0}, section{.066, .56, .56, 0}, section{.104, .48, .48, 0})
	b.rod(soot, v3(0, .104, 0), v3(0, .117, 0), .42, .42, 16)
	b.rod(bronze, v3(0, .118, 0), v3(0, .149, 0), .202, .202, 8)
	b.rod(glow, v3(0, .149, 0), v3(0, .207, 0), .134, .15, 8)
	b.rod(glow, v3(0, .207, 0), v3(0, .302, 0), .15, 0, 8)
	for i := 0; i < 8; i++ {
		pt := func(j, r, y float32) point3 {
			u := radial(float64(float32(i)+j) * math.Pi / 4)
			return v3(u.X*r, y, u.Z*r)
		}
		b.rod(bronze, pt(0, .514, .10), pt(1, .514, .10), .036, .036, 6)
		b.rod(glow, pt(0, .345, .124), pt(3, .345, .124), .014, .014, 5)
		b.rod(steel, pt(0, .435, .086), pt(0, .658, .137), .102, .067, 6)
		b.rod(brightEdge, pt(0, .658, .137), pt(0, .59, .264), .067, 0, 6)
		b.rod(glow, pt(0, .412, .17), pt(0, .599, .208), .02, .018, 5)
		b.rod(gilded, pt(.5, .464, .104), pt(.5, .464, .153), .033, .026, 6)
	}
	return b.upload()
}

func (r *Renderer) drawTraps(snapshot protocol.Snapshot, localID protocol.EntityID) {
	for _, t := range snapshot.Traps {
		if !view.TrapVisible(t, localID) {
			// The buried seal stays hidden once armed. A careful player
			// can still notice the three dull gouges where it landed.
			if t.Hostile && t.Armed {
				for i := range 3 {
					a := float64(uint64(t.ID)%11) + float64(i)*2.21
					v := radial(a)
					q := rl.Vector3Add(worldPosition(t.Position, .038), rl.Vector3Scale(v, .13+.07*float32(i)))
					rl.DrawCylinderEx(q, rl.Vector3Add(q, rl.Vector3Scale(v, .18)), .046, .012, 4, rgb(0x706052))
				}
			}
			continue
		}
		r.drawSeal(t)
	}
}
func (r *Renderer) drawSeal(t protocol.TrapState) {
	mesh := r.traps[0]
	tint := rgb(0xffb745)
	if t.Hostile {
		mesh = r.traps[1]
		tint = rgb(0xf65022)
	}
	scale := float32(1)
	if t.ArmTime > 0 {
		scale = max(.4, 1-t.ArmTime*.74)
	}
	rise := scale
	if t.Triggered {
		rise += 2.1 * min(1, max(0, t.Life/.45))
	}
	base := worldPosition(t.Position, .032)
	transform := modelTransform(base, v3(scale, rise, scale), .3927)
	if s := r.stylized; s != nil {
		s.contact(base, .92, .92, 0, 176)
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", .6)
		s.setFloat("actorLight", .65)
		s.drawSculpture(mesh, transform, rl.White)
		s.setFloat("actorLight", 0)
	} else {
		m := r.geometry.material
		m.GetMap(rl.MapDiffuse).Color = rl.White
		rl.DrawMesh(mesh, m, transform)
	}
	if !t.Hostile && !t.Triggered && t.Radius > 0 {
		rl.DrawCircle3D(worldPosition(t.Position, .045), t.Radius, v3(1, 0, 0), 90, rl.Fade(tint, .35))
	}
	if !t.Hostile {
		tint.A = 143
		rl.DrawCircle3D(worldPosition(t.Position, .048), 1, v3(1, 0, 0), 90, tint)
	}
}
