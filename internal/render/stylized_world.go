package render

import (
	"math"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	styledStone = rgb(granite)
	styledWall  = rgb(slate)
	styledTrim  = rgb(limestone)
	styledMetal = rgb(steel)
	styledWood  = rgb(rawhide)
)

type cryptWorld struct {
	floors                                                 map[dungeon.Rect]rl.Mesh
	wall, fire, standard, tomb, debris, font, cage, throne rl.Mesh
}

func makeCryptWorld(d *dungeon.Dungeon) cryptWorld {
	w := cryptWorld{floors: make(map[dungeon.Rect]rl.Mesh), wall: arcade(), fire: brazier(), standard: burialStandard(), tomb: tomb(), debris: debris(), font: cryptFont(), cage: cage(), throne: throne()}
	for i, r := range d.Rooms {
		w.floors[r.Bounds] = paving(r.Bounds, i)
	}
	for _, c := range d.Corridors {
		w.floors[c] = paving(c, 0)
	}
	return w
}
func (w cryptWorld) close() {
	for _, m := range w.floors {
		releaseSculpture(m)
	}
	for _, m := range []rl.Mesh{w.wall, w.fire, w.standard, w.tomb, w.debris, w.font, w.cage, w.throne} {
		releaseSculpture(m)
	}
}
func (s *StylizedScene) prop(m rl.Mesh, p point3, angle float32) {
	s.drawSculpture(m, modelTransform(p, v3(1, 1, 1), angle), rl.White)
}

func (s *StylizedScene) DrawDungeon(snapshot protocol.Snapshot, target point3) {
	if !s.shadowPass {
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", .26)
	}
	for _, r := range s.dungeon.Rooms {
		b := r.Bounds
		if !s.visible(b.Center(), b.Max.X-b.Min.X, target) {
			continue
		}
		s.hall(b, r.ID != "start", r.ID != "throne")
		// Keep the doorway and playable center unobstructed.
		for _, side := range []float32{-1, 1} {
			x := (b.Max.X - 3.68) * side
			s.prop(s.world.standard, v3(x, 0, b.Min.Y+.478), 0)
			s.prop(s.world.standard, v3(x, 0, b.Max.Y-.478), math.Pi)
			s.prop(s.world.debris, v3(x, 0, b.Min.Y+.37), 0)
			s.prop(s.world.debris, v3(x, 0, b.Max.Y-.37), math.Pi)
		}
	}
	for _, p := range s.dungeon.Props {
		if !s.dungeon.Lit(p.Position) || !s.visible(p.Position, 2, target) {
			continue
		}
		s.contact(worldPosition(p.Position, 0), p.Half.X*1.35+p.Radius+.39, p.Half.Y*1.35+p.Radius+.39, p.Yaw, 206)
		switch p.Kind {
		case dungeon.Cage:
			s.prop(s.world.cage, worldPosition(p.Position, 0), p.Yaw)
		case dungeon.Sarcophagus:
			s.prop(s.world.tomb, worldPosition(p.Position, 0), p.Yaw)
		case dungeon.Throne:
			s.prop(s.world.throne, worldPosition(p.Position, 0), p.Yaw)
		}
	}
	for _, c := range s.dungeon.Corridors {
		if s.visible(c.Center(), 8, target) {
			s.hall(c, true, true)
		}
	}
	for _, d := range snapshot.Doors {
		if !s.visible(d.Position, 4, target) {
			continue
		}
		s.prop(s.gates.arch, worldPosition(d.Position, 0), gateArchYaw(d))
		for _, transform := range gateTransforms(d, s.gates.motion[d.ID].angle) {
			s.drawSculpture(s.gates.leaf, transform, rl.White)
		}
	}
	for _, torch := range s.torches {
		if torch.room == nil || s.visible(torch.room.Bounds.Center(), torch.room.Bounds.Max.X-torch.room.Bounds.Min.X, target) {
			s.drawStyledTorch(torch)
		}
	}
}

func (s *StylizedScene) hall(b dungeon.Rect, entry, exit bool) {
	if !s.shadowPass {
		s.prop(s.world.floors[b], worldPosition(b.Center(), 0), 0)
	}
	span := func(x, z, length, yaw float32) {
		if length <= 0 {
			return
		}
		n := max(1, int(math.Round(float64(length/3))))
		step := length / float32(n)
		for i := 0; i < n; i++ {
			offset := step*(float32(i)+.5) - length*.5
			p := v3(x+offset, 0, z)
			if yaw != 0 {
				p = v3(x, 0, z-offset)
			}
			s.drawSculpture(s.world.wall, modelTransform(p, v3(step/3, 1, 1), yaw), rl.White)
		}
	}
	center, length := b.Center().Y, b.Max.Y-b.Min.Y
	corridor := b.Max.X-b.Min.X <= 4.1
	if corridor {
		center, length = corridorWallSpan(s.dungeon, b)
	}
	for _, x := range []float32{b.Min.X, b.Max.X} {
		span(x, center, length, math.Pi/2)
	}
	if corridor {
		return
	}
	for i, open := range []bool{entry, exit} {
		z := b.Min.Y
		if i == 1 {
			z = b.Max.Y
		}
		if !open {
			span(b.Center().X, z, b.Max.X-b.Min.X, 0)
			continue
		}
		span((b.Min.X-2)/2, z, -2-b.Min.X, 0)
		span((b.Max.X+2)/2, z, b.Max.X-2, 0)
	}
}

func (s *StylizedScene) drawStyledTorch(torch styledTorch) {
	s.prop(s.world.fire, worldPosition(torch.position, 0), 0)
	if s.shadowPass || !s.dungeon.Lit(torch.position) {
		return
	}
	for j := 0; j < 9; j++ {
		phase := float64(s.time*6 + torch.phase + float32(j)*2.399)
		u := radial(float64(j) * 2.399)
		a := worldPosition(torch.position, 1.43)
		a.X += u.X * .142
		a.Z += u.Z * .142
		d := rl.Vector3Add(a, v3(.08*float32(math.Sin(phase)), .399+.211*float32(math.Sin(phase*1.7)), .064*float32(math.Cos(phase))))
		bend := rl.Vector3Lerp(a, d, .51)
		bend.X += .063 * float32(math.Cos(phase))
		bend.Z -= .047 * float32(math.Sin(phase))
		rl.DrawCylinderEx(a, bend, .096, .065, 7, rgb(0xff9421))
		rl.DrawCylinderEx(bend, d, .065, 0, 7, rgb(0xec5715))
		rl.DrawCylinderEx(a, rl.Vector3Lerp(a, bend, .92), .109, .035, 7, rgb(0xffdf83))
	}
}

func (s *StylizedScene) DrawFountain(f protocol.FountainState) {
	s.prop(s.world.font, worldPosition(f.Position, 0), 0)
}
