package render

import (
	"image/color"

	"dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func (s *StylizedScene) drawFantasyBanner(position protocol.Vec2, tint color.RGBA) {
	if s.drawModel("banner", worldPosition(position, .42), rl.Vector3{X: 1, Y: 1, Z: 1}, 0, tint) {
		return
	}
	gold := color.RGBA{R: 186, G: 141, B: 62, A: 255}
	base := worldPosition(position, .42)
	s.draw(styledCape, materialCloth, base, rl.Vector3{X: 1.35, Y: 1.28, Z: 1}, 0, tint)
	left := worldPosition(position.Add(protocol.Vec2{X: -.72}), 2.25)
	right := worldPosition(position.Add(protocol.Vec2{X: .72}), 2.25)
	s.segment(left, right, .065, materialMetal, gold)
	for _, point := range []rl.Vector3{left, right} {
		s.draw(styledSphere, materialMetal, point, rl.Vector3{X: .13, Y: .13, Z: .13}, 0, gold)
	}
	s.draw(styledShield, materialMetal, worldPosition(position, 1.48), rl.Vector3{X: .48, Y: .5, Z: .55}, 0, gold)
}

func (s *StylizedScene) drawStoneSentinel(position protocol.Vec2, yaw float32) {
	base := worldPosition(position, 0)
	stone := color.RGBA{R: 112, G: 110, B: 119, A: 255}
	edge := color.RGBA{R: 145, G: 134, B: 119, A: 255}
	s.draw(styledBlock, materialStone, rl.Vector3Add(base, rl.Vector3{Y: .14}), rl.Vector3{X: 1, Y: .28, Z: 1}, yaw, edge)
	s.draw(styledCone, materialStone, modelPoint(base, yaw, 0, .79, 0), rl.Vector3{X: .72, Y: 1.05, Z: .6}, yaw, stone)
	s.draw(styledCylinder, materialStone, modelPoint(base, yaw, 0, 1.3, 0), rl.Vector3{X: .52, Y: .5, Z: .42}, yaw, stone)
	for _, side := range []float32{-.34, .34} {
		s.draw(styledSphere, materialStone, modelPoint(base, yaw, side, 1.48, 0), rl.Vector3{X: .3, Y: .2, Z: .36}, yaw, edge)
	}
	s.draw(styledSphere, materialStone, modelPoint(base, yaw, 0, 1.72, 0), rl.Vector3{X: .4, Y: .44, Z: .4}, yaw, edge)
	s.draw(styledCone, materialStone, modelPoint(base, yaw, 0, 1.98, -.02), rl.Vector3{X: .4, Y: .28, Z: .4}, yaw, stone)
	s.draw(styledShield, materialStone, modelPoint(base, yaw, -.38, 1.03, .2), rl.Vector3{X: .52, Y: .65, Z: .6}, yaw, edge)
	s.segmentMesh(styledBlade, modelPoint(base, yaw, .38, .55, .18), modelPoint(base, yaw, .38, 1.7, .18), .16, materialStone, edge)
}

func (s *StylizedScene) drawDoorArch(door protocol.DoorState) {
	if len(s.modelMeshes["doorway"]) == 0 && s.drawModel("doorway", worldPosition(door.Position, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, 0, styledTrim) {
		return
	}
	if s.drawModelPart("doorway", worldPosition(door.Position, 0), rl.Vector3{X: 1, Y: 1, Z: 1}, 0, styledTrim, "wall_doorway") {
		return
	}
	gold := color.RGBA{R: 154, G: 117, B: 61, A: 255}
	for _, side := range []float32{-1, 1} {
		position := door.Position.Add(protocol.Vec2{X: side * (door.Width/2 + .12)})
		s.draw(styledBlock, materialTrim, worldPosition(position, 1.25), rl.Vector3{X: .42, Y: 2.5, Z: .68}, 0, styledTrim)
		for _, y := range []float32{.18, 2.36} {
			s.draw(styledBlock, materialTrim, worldPosition(position, y), rl.Vector3{X: .62, Y: .28, Z: .82}, 0, styledTrim)
		}
	}
	s.draw(styledBlock, materialTrim, worldPosition(door.Position, 2.62), rl.Vector3{X: door.Width + .8, Y: .38, Z: .72}, 0, styledTrim)
	s.draw(styledBlock, materialTrim, worldPosition(door.Position, 2.94), rl.Vector3{X: .62, Y: .36, Z: .8}, 0, styledTrim)
	s.draw(styledSphere, materialMetal, worldPosition(door.Position, 2.69), rl.Vector3{X: .22, Y: .22, Z: .16}, 0, gold)
}
