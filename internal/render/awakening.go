package render

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type awakeningArt struct {
	stone, rays, blocks rl.Mesh
	unlit               rl.Material
}

const altarRadius = config.AltarRadius
const altarStep = 2 * math.Pi / 3

func makeAwakening() awakeningArt {
	var stone, rays, blocks sculpture
	// The paving tops out at zero. Keep the grout, bevels and inlays
	// at distinct depths even at the far end of the camera zoom.
	stone.loft(0x191820, point3{}, 96, section{-.03, altarRadius, altarRadius, 0}, section{.012, altarRadius, altarRadius, 0})
	for band, radii := range [][2]float32{{.01, 1.05}, {1.07, 1.88}, {1.90, 1.97}, {1.99, 2.38}} {
		n := []int{12, 24, 48, 36}[band]
		step := 2 * math.Pi / float64(n)
		for i := 0; i < n; i++ {
			c := uint32(0x44424a) + uint32((i*7+band*3)%11)*0x030302
			if band == 2 {
				c = 0xbc874a
			}
			if band == 3 {
				c += 0x25231c
				if i%12 == 0 {
					c = 0xe59a42
				}
			}
			a := float64(i) * step
			corners := func(inset, y float32) [4]point3 {
				at := func(side float64, r float32) point3 {
					u := radial(a + side*(step/2-.006-float64(inset)*.48))
					return v3(u.X*r, y, u.Z*r)
				}
				lo, hi := radii[0]+inset, radii[1]-inset
				return [4]point3{at(-1, hi), at(1, hi), at(1, lo), at(-1, lo)}
			}
			low, top := corners(0, .013), corners(.018, .034)
			stone.quad(c, top[0], top[1], top[2], top[3])
			for j := range top {
				k := (j + 1) % 4
				stone.quad(c-0x151414, low[j], low[k], top[k], top[j])
			}
		}
	}
	for i := 0; i < 3; i++ {
		u := radial(float64(i) * altarStep)
		point := func(x, z, y float32) point3 { return v3(u.X*z+u.Z*x, y, u.Z*z-u.X*x) }
		for j, c := range []uint32{0xb65a14, 0xffb324, 0xfff5ac} {
			y := .041 + .007*float32(j)
			w := .32 - .09*float32(j)
			rays.quad(c, point(-w, .81, y), point(0, 1.84-.15*float32(j), y), point(w, .81, y), point(0, .14+.13*float32(j), y))
		}
		rays.loft(0xffda73, point(0, 2.18, 0), 8, section{.039, .091, .091, 0}, section{.048, .078, .078, 0})
	}
	rays.loft(0xffdf74, point3{}, 12, section{.06, .31, .31, 0}, section{.066, .26, .26, 0})

	// Bake the stepped version into one draw call. Only the top faces
	// are exposed from the game camera.
	const unit = float32(.12)
	for x := -20; x <= 20; x++ {
		for z := -20; z <= 20; z++ {
			dx, dz := float32(x)*unit, float32(z)*unit
			d := float32(math.Hypot(float64(dx), float64(dz)))
			if d > altarRadius {
				continue
			}
			c := uint32(0x292938)
			switch {
			case d > 2.31:
				c = 0x9c7042
			case d > 2:
				c = 0x595464
			case d > 1.87:
				c = 0xb47c39
			case d < .32:
				c = 0xffe684
			}
			for i := 0; i < 3; i++ {
				u := radial(float64(i) * altarStep)
				along, side := u.X*dx+u.Z*dz, abs32(u.Z*dx-u.X*dz)
				if along > 1.99 && side < .22 {
					c = 0xe89032
				}
				w := .36 - abs32(along-.82)*.32
				if along > .22 && along < 1.85 && side < w {
					c = 0xff9920
					if side < w-.12 {
						c = 0xffef99
					}
				}
			}
			h := unit / 2
			blocks.quad(c, v3(dx-h, .04, dz+h), v3(dx+h, .04, dz+h), v3(dx+h, .04, dz-h), v3(dx-h, .04, dz-h))
		}
	}
	return awakeningArt{stone.upload(), rays.upload(), blocks.upload(), rl.LoadMaterialDefault()}
}

func (a *awakeningArt) close() {
	releaseSculpture(a.stone)
	releaseSculpture(a.rays)
	releaseSculpture(a.blocks)
	rl.UnloadMaterial(a.unlit)
}

func awakeningVisible(d *dungeon.Dungeon, room *dungeon.Room, viewer p.Vec2) bool {
	if room.Role != dungeon.RoleAltar || !room.Visited {
		return false
	}
	center := room.Bounds.Center()
	return center.Distance(viewer) < 23 && d.LineClear(viewer, center)
}

func (r *Renderer) drawAwakening(viewer p.Vec2) {
	for _, room := range r.dungeon.Rooms {
		if !awakeningVisible(r.dungeon, room, viewer) {
			continue
		}
		pos := worldPosition(room.Bounds.Center(), 0)
		transform := modelTransform(pos, v3(1, 1, 1), 0)
		a := &r.awakening
		if r.stylized != nil {
			r.stylized.drawSculpture(a.stone, transform, rl.White)
			rl.DrawMesh(a.rays, a.unlit, transform)
		} else {
			rl.DrawMesh(a.blocks, a.unlit, transform)
		}
		now := rl.GetTime()
		for i := 0; i < 9; i++ {
			t := float32(math.Mod(now*.27+float64(i)*.618, 1))
			u := radial(float64(i)*2.4 + now*.13)
			d := .55 + float32(i%4)*.43
			q := rl.Vector3Add(pos, v3(u.X*d, .09+t*1.65, u.Z*d))
			size := .058 * 4 * t * (1 - t)
			rl.DrawCube(q, size, size*1.7, size, rgb(0xffcf56))
		}
	}
}
