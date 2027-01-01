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
	wallBounds                                                     rl.BoundingBox
	floors                                                         map[dungeon.Rect]rl.Mesh
	plainFloors                                                    map[dungeon.Rect]bool
	wall, fire, standard, tomb, debris, font, cage, throne, column rl.Mesh
}

func makeCryptWorld(d *dungeon.Dungeon) cryptWorld {
	w := cryptWorld{floors: make(map[dungeon.Rect]rl.Mesh), wall: arcade(), fire: brazier(), standard: burialStandard(), tomb: tomb(), debris: debris(), font: cryptFont(), cage: cage(), throne: throne()}
	w.wallBounds = rl.GetMeshBoundingBox(w.wall)
	var stone sculpture
	pillar(&stone, 0, 0)
	w.column = stone.upload()
	w.replaceFloors(d)
	return w
}
func plainFloor(r *dungeon.Room) bool {
	return r.Role == dungeon.RoleAltar || dungeon.BossArenaTheme(r) != "" || r.ID == "spears" || r.ID == "possessed_knight"
}

func (w *cryptWorld) replaceFloors(d *dungeon.Dungeon) {
	for _, m := range w.floors {
		releaseSculpture(m)
	}
	clear(w.floors)
	w.plainFloors = make(map[dungeon.Rect]bool)
	for i, r := range d.AllRooms() {
		plain := plainFloor(r)
		w.floors[r.Bounds] = paving(r.Bounds, i, !plain)
		w.plainFloors[r.Bounds] = plain
	}
	for _, c := range d.Corridors {
		w.floors[c] = paving(c, 0, c.ShiftX == 0 && c.ShiftY == 0)
	}
}
func (w cryptWorld) close() {
	for _, m := range w.floors {
		releaseSculpture(m)
	}
	for _, m := range []rl.Mesh{w.wall, w.fire, w.standard, w.tomb, w.debris, w.font, w.cage, w.throne, w.column} {
		releaseSculpture(m)
	}
}
func (s *StylizedScene) prop(m rl.Mesh, p point3, angle float32) {
	s.drawSculpture(m, modelTransform(p, v3(1, 1, 1), angle), rl.White)
}

func (s *StylizedScene) DrawDungeon(snapshot protocol.Snapshot, target point3) {
	clip := currentWallClip(s.world.wallBounds, s.shadowPass)
	// Once the final caster is discovered, remove the ornamental floor
	// medallion. It resembles a spell radius and competes with real runes.
	// Don't identify an undiscovered campaign room by its hidden spawn.
	for _, state := range snapshot.Rooms {
		if !state.Visited || state.Boss != protocol.Lich {
			continue
		}
		for i, room := range s.exploration.rooms(s.dungeon) {
			if room.ID != state.ID || s.world.plainFloors[room.Bounds] {
				continue
			}
			releaseSculpture(s.world.floors[room.Bounds])
			s.world.floors[room.Bounds] = paving(room.Bounds, i, false)
			s.world.plainFloors[room.Bounds] = true
			break
		}
	}
	if !s.shadowPass {
		s.setInt("useNormalMap", 0)
		s.setFloat("specularStrength", .26)
	}
	mask := s.mask
	if s.shadowPass {
		mask = s.depthMask
	}
	for _, r := range s.exploration.rooms(s.dungeon) {
		b := r.Bounds
		if !s.visible(b.Center(), b.Max.Sub(b.Min).Length()/2+2, target) {
			continue
		}
		if !r.Visited {
			segments := s.exploration.thresholds[r.ID]
			if len(segments) == 0 {
				continue
			}
			mask.set(segments)
			s.hall(b, false, roomStone(r.Region), &clip)
			mask.set(nil)
			continue
		}
		s.hall(b, false, roomStone(r.Region), &clip)
		// Keep the doorway and playable center unobstructed.
		for _, side := range []float32{-1, 1} {
			x := b.Center().X + ((b.Max.X-b.Min.X)/2-3.68)*side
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
		case dungeon.Column:
			if s.dungeon.CampaignGargoyleColumn(p) {
				continue
			}
			base := p.Radius / .424
			mask.withRoomStone(s.dungeon, p.Position, func() {
				scale := v3(base, columnHeight(p.Position, target, ModeStylized), base)
				s.drawSculpture(s.world.column, modelTransform(worldPosition(p.Position, 0), scale, 0), rl.White)
			})
		case dungeon.Cage:
			s.drawSculpture(s.world.cage, modelTransform(worldPosition(p.Position, 0), cageModelScale(p), p.Yaw), rl.White)
		case dungeon.Sarcophagus:
			s.prop(s.world.tomb, worldPosition(p.Position, 0), p.Yaw)
		case dungeon.Throne:
			s.prop(s.world.throne, worldPosition(p.Position, 0), p.Yaw)
		case dungeon.SoulObelisk, dungeon.KnightMemorial:
			s.prop(s.gates.themeProp(p.Kind), worldPosition(p.Position, 0), p.Yaw)
		}
	}
	for i, c := range s.dungeon.Corridors {
		if !s.exploration.passages[i] {
			continue
		}
		box := c.Envelope()
		if s.visible(c.Center(), box.Max.Sub(box.Min).Length()/2+2, target) {
			s.hall(c, true, passageStone(s.dungeon, i), &clip)
		}
	}
	for _, d := range snapshot.Doors {
		if !s.exploration.gates[d.ID] || !s.visible(d.Position, 4, target) {
			continue
		}
		transform := gateArchTransform(s.dungeon, d)
		theme := s.dungeon.DoorTheme(d.ID)
		reveal := false
		if s.foreground.door(d.ID, theme, s.shadowPass) {
			reveal = s.foregroundUniforms.begin(s.foreground, true)
		}
		mask.withRoomStone(s.dungeon, d.Position, func() {
			s.drawSculpture(s.gates.arch, transform, rl.White)
		})
		s.foregroundUniforms.end(reveal)
		if theme != "" {
			s.drawSculpture(s.gates.themeArch(theme), transform, rl.White)
		}
		for _, leaf := range gateTransforms(s.dungeon, d, s.gates.motion[d.ID].angle) {
			s.drawSculpture(s.gates.themeLeaf(theme), leaf, rl.White)
		}
	}
	for _, torch := range s.torches {
		if torch.room == nil || torch.room.Visited && s.visible(torch.room.Bounds.Center(), torch.room.Bounds.Max.Sub(torch.room.Bounds.Min).Length()/2+2, target) {
			s.drawStyledTorch(torch)
		}
	}
}

// Transform the floor and every wall section around the same midpoint.
// Door arches stay on the flat room walls at the projected endpoints.
func hallTransform(b dungeon.Rect, at, scale point3, yaw float32) rl.Matrix {
	return passageTransform(modelTransform(at, scale, yaw), b.Shear(), b.Center())
}

func passageTransform(m rl.Matrix, s, c protocol.Vec2) rl.Matrix {
	if s == (protocol.Vec2{}) {
		return m
	}
	shear := rl.MatrixIdentity()
	shear.M8, shear.M2 = s.X, s.Y
	shear.M12, shear.M14 = -s.X*c.Y, -s.Y*c.X
	return rl.MatrixMultiply(m, shear)
}

func (s *StylizedScene) hall(b dungeon.Rect, corridor bool, style masonry, clip *wallClip) {
	if !s.shadowPass {
		s.mask.stone(style)
		defer s.mask.stone(masonry{})
		stainedFloor(s.shader, s.scenes[b].stains, func() {
			s.drawSculpture(s.world.floors[b], hallTransform(b, worldPosition(b.Center(), 0), v3(1, 1, 1), 0), rl.White)
		})
	}
	if s.foreground.wall(b, corridor, s.shadowPass) {
		reveal := s.foregroundUniforms.begin(s.foreground, false)
		defer s.foregroundUniforms.end(reveal)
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
			transform := hallTransform(b, p, v3(step/3, 1, 1), yaw)
			if !clip.outside(transform) {
				s.drawSculpture(s.world.wall, transform, rl.White)
			}
		}
	}
	if corridor {
		center, length := corridorWallSpan(s.dungeon, b)
		if s.dungeon.Horizontal(b) {
			for _, y := range []float32{b.Min.Y, b.Max.Y} {
				span(center, y, length, 0)
			}
		} else {
			for _, x := range []float32{b.Min.X, b.Max.X} {
				span(x, center, length, math.Pi/2)
			}
		}
		return
	}
	wallSegments(s.dungeon, b, true, func(x, y, w float32) { span(x, y, w, math.Pi/2) })
	horizontalWalls(s.dungeon, b, func(x, y, w float32) { span(x, y, w, 0) })
}

func (s *StylizedScene) drawStyledTorch(torch styledTorch) {
	s.prop(s.world.fire, worldPosition(torch.position, 0), torch.yaw)
}

func (s *StylizedScene) DrawFountain(f protocol.FountainState) {
	s.prop(s.world.font, worldPosition(f.Position, 0), 0)
}
