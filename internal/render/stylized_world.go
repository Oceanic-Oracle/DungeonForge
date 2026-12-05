package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	styledStone = color.RGBA{R: 92, G: 96, B: 105, A: 255}
	styledWall  = color.RGBA{R: 105, G: 101, B: 108, A: 255}
	styledTrim  = color.RGBA{R: 126, G: 119, B: 119, A: 255}
	styledMetal = color.RGBA{R: 78, G: 83, B: 91, A: 255}
	styledWood  = color.RGBA{R: 91, G: 57, B: 38, A: 255}
)

func (s *StylizedScene) DrawDungeon(snapshot protocol.Snapshot, target rl.Vector3) {
	states := make(map[protocol.RoomID]string, len(snapshot.Rooms))
	for _, room := range snapshot.Rooms {
		states[room.ID] = room.State
	}
	for _, room := range s.dungeon.Rooms {
		if !s.visible(room.Bounds.Center(), room.Bounds.Max.X-room.Bounds.Min.X, target) {
			continue
		}
		s.drawStyledFloor(room.Bounds, states[room.ID])
		s.drawStyledRoomWalls(room)
		s.drawStyledRoomDecor(room)
	}
	for _, corridor := range s.dungeon.Corridors {
		if s.visible(corridor.Center(), 8, target) {
			s.drawStyledFloor(corridor, dungeon.RoomCleared)
			center := corridor.Center()
			length := corridor.Max.Y - corridor.Min.Y
			s.drawWallRun(protocol.Vec2{X: corridor.Min.X, Y: center.Y}, .35, length, true)
			s.drawWallRun(protocol.Vec2{X: corridor.Max.X, Y: center.Y}, .35, length, true)
		}
	}
	for _, door := range snapshot.Doors {
		if s.visible(door.Position, 4, target) {
			s.drawStyledDoor(door)
		}
	}
	for _, torch := range s.torches {
		if s.visible(torch.position, 2, target) {
			s.drawStyledTorch(torch)
		}
	}
}

func (s *StylizedScene) drawStyledFloor(bounds dungeon.Rect, state string) {
	if s.shadowPass {
		return
	}
	for x := bounds.Min.X + 1; x < bounds.Max.X; x += 2 {
		for y := bounds.Min.Y + 1; y < bounds.Max.Y; y += 2 {
			position := protocol.Vec2{X: x, Y: y}
			tint := styledStone
			variation := int32(math.Abs(float64(x*17+y*31))) % 4
			tint.R += uint8(variation * 3)
			tint.G += uint8(variation * 2)
			if state == dungeon.RoomActive {
				tint.R += 7
				tint.B -= 4
			}
			if !s.drawModel("floor", worldPosition(position, 0), rl.Vector3{X: 2, Y: 1, Z: 2}, 0, tint) {
				s.draw(styledBlock, materialStone, worldPosition(position, -.11), rl.Vector3{X: 1.96, Y: .16, Z: 1.96}, 0, tint)
			}
			if variation == 0 {
				s.draw(styledBlock, materialTrim, worldPosition(position, -.002), rl.Vector3{X: .7, Y: .018, Z: .035}, .65, color.RGBA{R: 62, G: 64, B: 73, A: 255})
			}
		}
	}
}

func (s *StylizedScene) drawStyledRoomWalls(room *dungeon.Room) {
	bounds := room.Bounds
	center := bounds.Center()
	s.drawWallRun(protocol.Vec2{X: bounds.Min.X, Y: center.Y}, .42, bounds.Max.Y-bounds.Min.Y, true)
	s.drawWallRun(protocol.Vec2{X: bounds.Max.X, Y: center.Y}, .42, bounds.Max.Y-bounds.Min.Y, true)
	southOpening := room.ID != "start"
	northOpening := room.ID != "throne"
	s.drawHorizontalStyledWall(bounds.Min.Y, bounds.Min.X, bounds.Max.X, southOpening)
	s.drawHorizontalStyledWall(bounds.Max.Y, bounds.Min.X, bounds.Max.X, northOpening)
	for _, x := range []float32{bounds.Min.X, bounds.Max.X} {
		for _, y := range []float32{bounds.Min.Y, bounds.Max.Y} {
			s.drawStyledColumn(protocol.Vec2{X: x, Y: y})
		}
	}
}

func (s *StylizedScene) drawHorizontalStyledWall(y, minX, maxX float32, opening bool) {
	if !opening {
		s.drawWallRun(protocol.Vec2{X: (minX + maxX) / 2, Y: y}, maxX-minX, .42, false)
		return
	}
	for _, segment := range [][2]float32{{minX, -2}, {2, maxX}} {
		if segment[1] > segment[0] {
			s.drawWallRun(protocol.Vec2{X: (segment[0] + segment[1]) / 2, Y: y}, segment[1]-segment[0], .42, false)
		}
	}
}

func (s *StylizedScene) drawWallRun(center protocol.Vec2, width, length float32, vertical bool) {
	runLength, thickness := width, length
	if vertical {
		runLength, thickness = length, width
	}
	yaw := float32(0)
	if vertical {
		yaw = math.Pi / 2
	}
	segmentLength := float32(1.7)
	_, modular := s.models["wall"]
	if modular {
		segmentLength = 2
	}
	count := int(math.Ceil(float64(runLength / segmentLength)))
	if count < 1 {
		count = 1
	}
	step := runLength / float32(count)
	if modular {
		for index := 0; index < count; index++ {
			offset := -runLength/2 + step*(float32(index)+.5)
			position := center
			if vertical {
				position.Y += offset
			} else {
				position.X += offset
			}
			s.drawModel("wall", worldPosition(position, 0), rl.Vector3{X: step / 2, Y: .9, Z: 1}, yaw, styledWall)
		}
		return
	}
	baseScale := rl.Vector3{X: runLength + .12, Y: .3, Z: thickness + .18}
	capScale := rl.Vector3{X: runLength + .18, Y: .25, Z: thickness + .22}
	if vertical {
		baseScale = rl.Vector3{X: thickness + .18, Y: .3, Z: runLength + .12}
		capScale = rl.Vector3{X: thickness + .22, Y: .25, Z: runLength + .18}
	}
	s.draw(styledBlock, materialTrim, worldPosition(center, .14), baseScale, 0, styledTrim)
	for row := 0; row < 3; row++ {
		for index := 0; index < count; index++ {
			offset := -runLength/2 + step*(float32(index)+.5)
			position := center
			if vertical {
				position.Y += offset
			} else {
				position.X += offset
			}
			s.draw(styledBlock, materialWall, worldPosition(position, .53+float32(row)*.65), rl.Vector3{X: step - .055, Y: .59, Z: thickness}, yaw, styledWall)
		}
	}
	s.draw(styledBlock, materialTrim, worldPosition(center, 2.39), capScale, 0, styledTrim)
}

func (s *StylizedScene) drawStyledColumn(position protocol.Vec2) {
	base := worldPosition(position, 0)
	if s.drawModel("column", base, rl.Vector3{X: 1, Y: 1, Z: 1}, 0, styledTrim) {
		return
	}
	s.draw(styledBlock, materialTrim, rl.Vector3Add(base, rl.Vector3{Y: .16}), rl.Vector3{X: .85, Y: .3, Z: .85}, 0, styledTrim)
	s.draw(styledCylinder, materialWall, rl.Vector3Add(base, rl.Vector3{Y: 1.25}), rl.Vector3{X: .54, Y: 1.95, Z: .54}, 0, styledWall)
	for _, y := range []float32{.42, 2.12} {
		s.draw(styledTorus, materialTrim, rl.Vector3Add(base, rl.Vector3{Y: y}), rl.Vector3{X: .95, Y: .7, Z: .95}, 0, styledTrim)
	}
	s.draw(styledBlock, materialTrim, rl.Vector3Add(base, rl.Vector3{Y: 2.35}), rl.Vector3{X: .88, Y: .3, Z: .88}, 0, styledTrim)
}

func (s *StylizedScene) drawStyledRoomDecor(room *dungeon.Room) {
	if room.ID != "start" {
		return
	}
	center := room.Bounds.Center()
	burgundy := color.RGBA{R: 96, G: 28, B: 43, A: 255}
	gold := color.RGBA{R: 176, G: 132, B: 56, A: 255}
	s.draw(styledBlock, materialCloth, worldPosition(center, .025), rl.Vector3{X: 5.4, Y: .035, Z: 3.2}, 0, burgundy)
	for _, x := range []float32{-2.62, 2.62} {
		s.draw(styledBlock, materialCloth, worldPosition(center.Add(protocol.Vec2{X: x}), .048), rl.Vector3{X: .1, Y: .018, Z: 3.05}, 0, gold)
	}
	s.draw(styledTorus, materialMetal, worldPosition(center, .075), rl.Vector3{X: 2.8, Y: .35, Z: 2.8}, 0, gold)
	for index := 0; index < 4; index++ {
		angle := float32(index) * math.Pi / 2
		direction := protocol.Vec2{X: float32(math.Cos(float64(angle))), Y: float32(math.Sin(float64(angle)))}
		s.segment(worldPosition(center.Add(direction.Mul(.25)), .07), worldPosition(center.Add(direction.Mul(.72)), .07), .035, materialMetal, gold)
	}
	s.draw(styledSphere, materialStone, worldPosition(center, .11), rl.Vector3{X: .22, Y: .12, Z: .22}, 0, color.RGBA{R: 135, G: 35, B: 45, A: 255})
	for _, x := range []float32{-4.8, 4.8} {
		s.drawFantasyBanner(protocol.Vec2{X: x, Y: room.Bounds.Min.Y + .32}, burgundy)
	}
	if !s.drawModel("table", worldPosition(protocol.Vec2{X: -5.3, Y: 3.8}, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, math.Pi/2, styledWood) {
		s.drawStoneSentinel(protocol.Vec2{X: -6.55, Y: -4.45}, 0)
	}
	s.drawModel("chest", worldPosition(protocol.Vec2{X: -6.35, Y: -4.35}, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, .25, styledWood)
	if !s.drawModel("barrel", worldPosition(protocol.Vec2{X: 6.45, Y: -4.25}, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, 0, styledWood) {
		s.drawStoneSentinel(protocol.Vec2{X: 6.55, Y: -4.45}, 0)
	}
	s.drawModel("barrel", worldPosition(protocol.Vec2{X: 6.55, Y: 4.15}, 0), rl.Vector3{X: .85, Y: .85, Z: .85}, .4, styledWood)
	s.drawModel("rubble", worldPosition(protocol.Vec2{X: 5.4, Y: 3.65}, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, -.35, styledStone)
}

func (s *StylizedScene) drawStyledTorch(torch styledTorch) {
	base := worldPosition(torch.position, 0)
	if !s.drawModel("torch", base, rl.Vector3{X: 1, Y: 1, Z: 1}, 0, color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		s.draw(styledBlock, materialStone, rl.Vector3Add(base, rl.Vector3{Y: .1}), rl.Vector3{X: .55, Y: .18, Z: .55}, 0, styledTrim)
		s.segment(rl.Vector3Add(base, rl.Vector3{Y: .18}), rl.Vector3Add(base, rl.Vector3{Y: 1.28}), .16, materialWood, styledWood)
		s.draw(styledTorus, materialMetal, rl.Vector3Add(base, rl.Vector3{Y: 1.3}), rl.Vector3{X: .8, Y: .65, Z: .8}, 0, styledMetal)
		for _, side := range []float32{-1, 1} {
			s.segment(rl.Vector3Add(base, rl.Vector3{X: side * .2, Y: 1.05}), rl.Vector3Add(base, rl.Vector3{X: side * .25, Y: 1.45}), .045, materialMetal, styledMetal)
		}
	}
	if s.shadowPass {
		return
	}
	flame := rl.Vector3Add(base, rl.Vector3{Y: 1.58})
	pulse := .95 + .09*float32(math.Sin(float64(s.time*13+torch.phase)))
	rl.DrawSphere(flame, .17*pulse, color.RGBA{R: 255, G: 116, B: 35, A: 255})
	rl.DrawSphere(rl.Vector3Add(flame, rl.Vector3{Y: .05}), .095*pulse, color.RGBA{R: 255, G: 220, B: 105, A: 255})
}

func (s *StylizedScene) drawStyledDoor(door protocol.DoorState) {
	s.drawDoorArch(door)
	if len(s.modelMeshes["doorway"]) > 0 {
		closure := s.doorClosure[door.ID]
		if closure > .001 {
			lift := (1 - closure) * 3.2
			s.drawModelPart("doorway", worldPosition(door.Position, lift), rl.Vector3{X: 1, Y: 1, Z: 1}, 0, styledTrim, "wall_doorway_door")
		}
		return
	}
	if !door.Closed {
		return
	}
	for index := 0; index < 7; index++ {
		x := door.Position.X - door.Width/2 + .25 + float32(index)*(door.Width-.5)/6
		s.segment(worldPosition(protocol.Vec2{X: x, Y: door.Position.Y}, .12), worldPosition(protocol.Vec2{X: x, Y: door.Position.Y}, 2.45), .095, materialMetal, styledMetal)
	}
	for _, y := range []float32{.45, 1.45, 2.3} {
		s.draw(styledBlock, materialWood, worldPosition(door.Position, y), rl.Vector3{X: door.Width, Y: .16, Z: .22}, 0, styledWood)
	}
}

func (s *StylizedScene) DrawFountain(fountain protocol.FountainState) {
	base := worldPosition(fountain.Position, 0)
	stone := color.RGBA{R: 84, G: 99, B: 112, A: 255}
	s.draw(styledCylinder, materialStone, rl.Vector3Add(base, rl.Vector3{Y: .18}), rl.Vector3{X: 2.15, Y: .32, Z: 2.15}, 0, stone)
	s.draw(styledTorus, materialTrim, rl.Vector3Add(base, rl.Vector3{Y: .48}), rl.Vector3{X: 2.8, Y: 1.2, Z: 2.8}, 0, styledTrim)
	s.draw(styledCylinder, materialTrim, rl.Vector3Add(base, rl.Vector3{Y: .85}), rl.Vector3{X: .42, Y: 1.2, Z: .42}, 0, stone)
	s.draw(styledSphere, materialStone, rl.Vector3Add(base, rl.Vector3{Y: 1.52}), rl.Vector3{X: .65, Y: .65, Z: .65}, 0, color.RGBA{R: 70, G: 170, B: 210, A: 255})
	if !s.shadowPass {
		rl.DrawCircle3D(rl.Vector3Add(base, rl.Vector3{Y: .39}), .9, rl.Vector3{X: 1}, 90, color.RGBA{R: 75, G: 190, B: 230, A: 200})
	}
}
