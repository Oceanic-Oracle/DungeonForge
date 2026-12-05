package render

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	white         = color.RGBA{R: 235, G: 235, B: 225, A: 255}
	guardianColor = color.RGBA{R: 65, G: 130, B: 220, A: 255}
	rangerColor   = color.RGBA{R: 75, G: 180, B: 95, A: 255}
	clericColor   = color.RGBA{R: 225, G: 190, B: 75, A: 255}
	boneColor     = color.RGBA{R: 205, G: 200, B: 175, A: 255}
)

type Renderer struct {
	geometry            *PrimitiveGeometry
	stylized            *StylizedScene
	mode                Mode
	debug               bool
	camera              rl.Camera3D
	dungeon             *dungeon.Dungeon
	interpolation       *view.Interpolator
	cameraTarget        rl.Vector3
	cameraInitialized   bool
	distance            float32
	attackStarted       map[protocol.EntityID]time.Time
	playerAttackStarted map[protocol.EntityID]time.Time
	lastLocalHit        protocol.EntityID
	shakeUntil          time.Time
	shakeStrength       float32
}

func New(options ...Options) *Renderer {
	settings := Options{Renderer: string(ModeStylized), AssetRoot: "assets/stylized"}
	if len(options) > 0 {
		settings = options[0]
	}
	mode, err := ParseMode(settings.Renderer)
	if err != nil {
		mode = ModeVoxel
	}
	if settings.AssetRoot == "" {
		settings.AssetRoot = "assets/stylized"
	}
	r := &Renderer{geometry: NewPrimitiveGeometry(), mode: mode, debug: settings.Debug, dungeon: dungeon.Standard(), interpolation: view.NewInterpolator(), distance: 19, attackStarted: make(map[protocol.EntityID]time.Time), playerAttackStarted: make(map[protocol.EntityID]time.Time)}
	r.camera = rl.NewCamera3D(rl.Vector3{X: 10, Y: 17, Z: 14}, rl.Vector3{}, rl.Vector3{Y: 1}, 48, rl.CameraPerspective)
	if mode == ModeStylized {
		r.distance = 15
		r.camera.Fovy = 43
		r.stylized = NewStylizedScene(r.dungeon, settings.AssetRoot)
	}
	return r
}
func (r *Renderer) Close() {
	if r.stylized != nil {
		r.stylized.Close()
	}
	r.geometry.Close()
}
func (r *Renderer) AddSnapshot(snapshot protocol.Snapshot) { r.interpolation.Add(snapshot, time.Now()) }
func (r *Renderer) Ready() bool                            { return r.interpolation.Ready() }
func (r *Renderer) Current(localID protocol.EntityID) protocol.Snapshot {
	return r.interpolation.Sample(localID, time.Now())
}
func (r *Renderer) Latest() protocol.Snapshot { return r.interpolation.Latest() }
func (r *Renderer) Camera() rl.Camera3D       { return r.camera }
func (r *Renderer) Mode() Mode                { return r.mode }

func (r *Renderer) ToggleMode(assetRoot string) Mode {
	if r.stylized != nil {
		r.stylized.Close()
		r.stylized = nil
	}
	if assetRoot == "" {
		assetRoot = "assets/stylized"
	}
	if r.mode == ModeStylized {
		r.mode = ModeVoxel
		r.distance = 19
		r.camera.Fovy = 48
		return r.mode
	}
	r.mode = ModeStylized
	r.distance = 15
	r.camera.Fovy = 43
	r.stylized = NewStylizedScene(r.dungeon, assetRoot)
	return r.mode
}

func LocalPlayer(snapshot protocol.Snapshot, id protocol.EntityID) (protocol.PlayerState, bool) {
	for _, p := range snapshot.Players {
		if p.ID == id {
			return p, true
		}
	}
	return protocol.PlayerState{}, false
}
func worldPosition(position protocol.Vec2, y float32) rl.Vector3 {
	return rl.Vector3{X: position.X, Y: y, Z: position.Y}
}
func classColor(class protocol.ClassID) color.RGBA {
	switch class {
	case protocol.Guardian:
		return guardianColor
	case protocol.Ranger:
		return rangerColor
	default:
		return clericColor
	}
}

func (r *Renderer) UpdateCamera(snapshot protocol.Snapshot, localID protocol.EntityID, dt float32) {
	local, ok := LocalPlayer(snapshot, localID)
	if !ok {
		return
	}
	target := worldPosition(local.Position, 0)
	if !r.cameraInitialized {
		r.cameraTarget = target
		r.cameraInitialized = true
	}
	amount := dt * 6
	if r.mode == ModeStylized {
		amount = 1 - float32(math.Exp(float64(-dt*5.5)))
	}
	if amount > 1 {
		amount = 1
	}
	r.cameraTarget = rl.Vector3Lerp(r.cameraTarget, target, amount)
	r.distance -= rl.GetMouseWheelMove() * 1.4
	minimum, maximum := float32(13), float32(30)
	if r.mode == ModeStylized {
		minimum, maximum = 11, 24
	}
	if r.distance < minimum {
		r.distance = minimum
	}
	if r.distance > maximum {
		r.distance = maximum
	}
	offset := rl.Vector3{X: r.distance * .48, Y: r.distance * .82, Z: r.distance * .67}
	if r.mode == ModeStylized {
		offset = rl.Vector3{X: r.distance * .34, Y: r.distance * .94, Z: r.distance * .72}
	}
	r.camera.Target = r.cameraTarget
	r.camera.Position = rl.Vector3Add(r.cameraTarget, offset)
	if time.Now().Before(r.shakeUntil) {
		fade := float32(time.Until(r.shakeUntil).Seconds()) / .2
		phase := float64(time.Now().UnixNano()) / 18000000
		shake := rl.Vector3{X: float32(math.Sin(phase)) * r.shakeStrength * fade, Y: float32(math.Cos(phase*1.3)) * r.shakeStrength * fade}
		r.camera.Position = rl.Vector3Add(r.camera.Position, shake)
		r.camera.Target = rl.Vector3Add(r.camera.Target, shake)
	}
}
func (r *Renderer) MouseGround() protocol.Vec2 {
	ray := rl.GetMouseRay(rl.GetMousePosition(), r.camera)
	if ray.Direction.Y >= -.001 {
		return protocol.Vec2{}
	}
	t := -ray.Position.Y / ray.Direction.Y
	point := rl.Vector3Add(ray.Position, rl.Vector3Scale(ray.Direction, t))
	return protocol.Vec2{X: point.X, Y: point.Z}
}
func (r *Renderer) Movement() protocol.Vec2 {
	forward := rl.Vector3Subtract(r.camera.Target, r.camera.Position)
	direction := protocol.Vec2{X: forward.X, Y: forward.Z}.Normalize()
	right := direction.Perp()
	move := protocol.Vec2{}
	if rl.IsKeyDown(rl.KeyW) {
		move = move.Add(direction)
	}
	if rl.IsKeyDown(rl.KeyS) {
		move = move.Sub(direction)
	}
	if rl.IsKeyDown(rl.KeyD) {
		move = move.Add(right)
	}
	if rl.IsKeyDown(rl.KeyA) {
		move = move.Sub(right)
	}
	return move.Normalize()
}

func (r *Renderer) Draw(snapshot protocol.Snapshot, localID protocol.EntityID, aim protocol.Vec2, messages []string, menu bool, status string) {
	r.registerHitFeedback(snapshot, localID)
	if r.stylized != nil {
		r.stylized.Update(snapshot, r.camera, r.cameraTarget, rl.GetFrameTime())
		r.stylized.RenderShadows(snapshot, r.cameraTarget)
	}
	rl.BeginDrawing()
	rl.ClearBackground(color.RGBA{R: 12, G: 15, B: 22, A: 255})
	rl.BeginMode3D(r.camera)
	r.drawDungeon(snapshot)
	r.drawTelegraphs(snapshot)
	r.drawDashEffects(snapshot)
	r.drawFountains(snapshot)
	r.drawTraps(snapshot, localID)
	r.drawEntities(snapshot)
	r.drawHitEffects3D(snapshot)
	if r.stylized != nil {
		r.stylized.DrawHitAccents(snapshot)
		r.stylized.DrawParticles()
	}
	r.drawAim(aim)
	rl.EndMode3D()
	r.drawHealthBars(snapshot)
	r.drawDamageNumbers(snapshot, localID)
	r.drawHUD(snapshot, localID, messages, status)
	r.drawHitOverlay(snapshot, localID)
	if r.debug {
		r.drawDebug(snapshot)
	}
	if menu {
		r.drawMenu()
	}
	rl.EndDrawing()
}
func (r *Renderer) drawDungeon(snapshot protocol.Snapshot) {
	if r.stylized != nil {
		r.stylized.DrawDungeon(snapshot, r.cameraTarget)
		return
	}
	states := make(map[protocol.RoomID]string)
	for _, room := range snapshot.Rooms {
		states[room.ID] = room.State
	}
	for _, room := range r.dungeon.Rooms {
		tint := color.RGBA{R: 55, G: 58, B: 67, A: 255}
		if states[room.ID] == dungeon.RoomActive {
			tint = color.RGBA{R: 70, G: 50, B: 52, A: 255}
		}
		if room.ID == "fountain" {
			tint = color.RGBA{R: 45, G: 65, B: 70, A: 255}
		}
		center := room.Bounds.Center()
		size := room.Bounds.Max.Sub(room.Bounds.Min)
		r.geometry.Draw(ShapeCube, worldPosition(center, -.2), rl.Vector3{X: size.X, Y: .35, Z: size.Y}, 0, tint)
		r.roomWalls(room)
		r.drawRoomDecor(room)
	}
	for _, corridor := range r.dungeon.Corridors {
		center := corridor.Center()
		size := corridor.Max.Sub(corridor.Min)
		r.geometry.Draw(ShapeCube, worldPosition(center, -.18), rl.Vector3{X: size.X, Y: .3, Z: size.Y}, 0, color.RGBA{R: 48, G: 51, B: 59, A: 255})
		r.wall(protocol.Vec2{X: corridor.Min.X, Y: center.Y}, .25, size.Y)
		r.wall(protocol.Vec2{X: corridor.Max.X, Y: center.Y}, .25, size.Y)
	}
	for _, door := range snapshot.Doors {
		r.drawDoor(door)
	}
}
func (r *Renderer) wall(center protocol.Vec2, width, length float32) {
	r.geometry.Draw(ShapeCube, worldPosition(center, 1), rl.Vector3{X: width, Y: 2.2, Z: length}, 0, color.RGBA{R: 82, G: 79, B: 83, A: 255})
}
func (r *Renderer) horizontalWall(y, minX, maxX float32, opening bool) {
	if !opening {
		r.wall(protocol.Vec2{X: (minX + maxX) / 2, Y: y}, maxX-minX, .25)
		return
	}
	for _, segment := range [][2]float32{{minX, -2}, {2, maxX}} {
		if segment[1] > segment[0] {
			center := protocol.Vec2{X: (segment[0] + segment[1]) / 2, Y: y}
			r.geometry.Draw(ShapeCube, worldPosition(center, 1), rl.Vector3{X: segment[1] - segment[0], Y: 2.2, Z: .25}, 0, color.RGBA{R: 82, G: 79, B: 83, A: 255})
		}
	}
}
func (r *Renderer) roomWalls(room *dungeon.Room) {
	bounds := room.Bounds
	r.wall(protocol.Vec2{X: bounds.Min.X, Y: bounds.Center().Y}, .25, bounds.Max.Y-bounds.Min.Y)
	r.wall(protocol.Vec2{X: bounds.Max.X, Y: bounds.Center().Y}, .25, bounds.Max.Y-bounds.Min.Y)
	southOpening := room.ID != "start"
	northOpening := room.ID != "throne"
	r.horizontalWall(bounds.Min.Y, bounds.Min.X, bounds.Max.X, southOpening)
	r.horizontalWall(bounds.Max.Y, bounds.Min.X, bounds.Max.X, northOpening)
}
func (r *Renderer) drawDoor(door protocol.DoorState) {
	if door.Closed {
		r.geometry.Draw(ShapeCube, worldPosition(door.Position, 1.15), rl.Vector3{X: door.Width, Y: 2.5, Z: .35}, 0, color.RGBA{R: 145, G: 55, B: 48, A: 255})
		return
	}
	for _, side := range []float32{-1, 1} {
		position := door.Position.Add(protocol.Vec2{X: side * (door.Width/2 - .15)})
		r.geometry.Draw(ShapeCube, worldPosition(position, 1), rl.Vector3{X: .25, Y: 2.2, Z: .35}, 0, color.RGBA{R: 65, G: 150, B: 95, A: 255})
	}
}
func (r *Renderer) drawTelegraphs(snapshot protocol.Snapshot) {
	for _, enemy := range snapshot.Enemies {
		if enemy.Dead {
			continue
		}
		origin := worldPosition(enemy.Position, .12)
		switch enemy.State {
		case "place_trap":
			rl.DrawCircle3D(worldPosition(enemy.Aim, .12), .65, rl.Vector3{X: 1}, 90, color.RGBA{R: 240, G: 100, B: 45, A: 220})
		case "retreat":
			rl.DrawCircle3D(origin, .9, rl.Vector3{X: 1}, 90, color.RGBA{R: 240, G: 160, B: 45, A: 180})
		case "stun_attack":
			rl.DrawCircle3D(origin, 1.15, rl.Vector3{X: 1}, 90, color.RGBA{R: 250, G: 190, B: 55, A: 240})
		case "heal":
			rl.DrawCircle3D(origin, 1.1, rl.Vector3{X: 1}, 90, color.RGBA{R: 80, G: 230, B: 145, A: 220})
			rl.DrawCircle3D(worldPosition(enemy.Aim, .15), 1.2, rl.Vector3{X: 1}, 90, color.RGBA{R: 110, G: 250, B: 170, A: 220})
		case "stunned":
			rl.DrawCircle3D(origin, 1, rl.Vector3{X: 1}, 90, color.RGBA{R: 90, G: 170, B: 250, A: 255})
		}
	}
}
func (r *Renderer) drawFountains(snapshot protocol.Snapshot) {
	for _, fountain := range snapshot.Fountains {
		if r.stylized != nil {
			r.stylized.DrawFountain(fountain)
			continue
		}
		position := worldPosition(fountain.Position, 0)
		r.geometry.Draw(ShapeCylinder, rl.Vector3Add(position, rl.Vector3{Y: .25}), rl.Vector3{X: 2, Y: .5, Z: 2}, 0, color.RGBA{R: 75, G: 90, B: 105, A: 255})
		r.geometry.Draw(ShapeCylinder, rl.Vector3Add(position, rl.Vector3{Y: .8}), rl.Vector3{X: .45, Y: 1.2, Z: .45}, 0, color.RGBA{R: 85, G: 150, B: 190, A: 255})
		r.geometry.Draw(ShapeSphere, rl.Vector3Add(position, rl.Vector3{Y: 1.65}), rl.Vector3{X: .7, Y: .7, Z: .7}, 0, color.RGBA{R: 70, G: 190, B: 240, A: 255})
		rl.DrawCircle3D(rl.Vector3Add(position, rl.Vector3{Y: .04}), 1.5, rl.Vector3{X: 1}, 90, color.RGBA{R: 60, G: 190, B: 240, A: 180})
	}
}
func (r *Renderer) drawTraps(snapshot protocol.Snapshot, localID protocol.EntityID) {
	for _, trap := range snapshot.Traps {
		if !view.TrapVisible(trap, localID) {
			continue
		}
		tint := color.RGBA{R: 220, G: 170, B: 45, A: 220}
		if trap.Hostile {
			tint = color.RGBA{R: 220, G: 65, B: 45, A: 220}
		}
		if trap.Triggered {
			tint.A = 255
		} else if trap.ArmTime <= 0 && trap.OwnerID == localID {
			tint.A = 120
		}
		position := worldPosition(trap.Position, .06)
		r.geometry.Draw(ShapeCylinder, position, rl.Vector3{X: 1.1, Y: .1, Z: 1.1}, 0, tint)
		rl.DrawCircle3D(position, .8, rl.Vector3{X: 1}, 90, tint)
	}
}
func (r *Renderer) drawAim(aim protocol.Vec2) {
	rl.DrawCircle3D(worldPosition(aim, .05), .3, rl.Vector3{X: 1}, 90, color.RGBA{R: 220, G: 230, B: 220, A: 190})
}
func (r *Renderer) drawEntities(snapshot protocol.Snapshot) {
	for _, projectile := range snapshot.Projectiles {
		r.drawProjectile(projectile)
	}
	for _, enemy := range snapshot.Enemies {
		if r.stylized != nil {
			r.stylized.DrawEnemy(enemy)
		} else {
			r.drawSkeletonModel(enemy)
		}
	}
	for _, player := range snapshot.Players {
		if r.stylized != nil {
			r.stylized.DrawPlayer(player, snapshot.Tick)
		} else {
			r.drawPlayerModel(player, snapshot.Tick)
		}
	}
}
func (r *Renderer) drawProjectile(projectile protocol.ProjectileState) {
	tint := color.RGBA{R: 235, G: 195, B: 95, A: 255}
	if projectile.Hostile {
		tint = color.RGBA{R: 245, G: 85, B: 55, A: 255}
	}
	if projectile.Kind == protocol.Bolt {
		tint = color.RGBA{R: 100, G: 190, B: 245, A: 255}
	}
	if projectile.Kind == protocol.Net {
		r.drawNet(projectile)
		return
	}
	if r.stylized != nil && r.stylized.DrawProjectile(projectile) {
		return
	}
	height := projectile.Height
	if height <= 0 {
		height = .65
	}
	appearance := view.AppearanceForProjectile(projectile.Kind)
	if projectile.Kind == protocol.PowerArrow {
		tint = color.RGBA{R: 85, G: 245, B: 180, A: 255}
	}
	tail, head := view.ProjectileEndpoints(projectile.Position, projectile.Velocity, appearance.HalfLength)
	tail3, head3 := worldPosition(tail, height), worldPosition(head, height)
	direction := rl.Vector3Normalize(rl.Vector3Subtract(head3, tail3))
	if projectile.Kind == protocol.PowerArrow {
		glow := tint
		glow.A = 75
		rl.DrawCylinderEx(tail3, head3, appearance.ShaftRadius*1.9, appearance.ShaftRadius*1.9, 8, glow)
		for index := 1; index <= 3; index++ {
			point := rl.Vector3Add(tail3, rl.Vector3Scale(direction, float32(index)*-.24))
			rl.DrawSphere(point, .16-float32(index)*.025, glow)
		}
	}
	rl.DrawCylinderEx(tail3, head3, appearance.ShaftRadius, appearance.ShaftRadius, 6, tint)
	rl.DrawCylinderEx(head3, rl.Vector3Add(head3, rl.Vector3Scale(direction, appearance.HeadLength)), appearance.HeadRadius, 0, 6, tint)
}
func (r *Renderer) DrawClassSelection(status string) {
	rl.BeginDrawing()
	rl.ClearBackground(color.RGBA{R: 12, G: 15, B: 22, A: 255})
	rl.DrawText("DUNGEONFORGE", 300, 100, 48, clericColor)
	rl.DrawText("Choose a class", 440, 180, 24, white)
	rl.DrawText("1  GUARDIAN - melee, group shield, stun", 330, 260, 22, guardianColor)
	rl.DrawText("2  RANGER   - arrows, power shot, traps", 330, 310, 22, rangerColor)
	rl.DrawText("3  CLERIC   - limited healing, cleanse", 330, 360, 22, clericColor)
	rl.DrawText(status, 250, 450, 20, color.RGBA{R: 240, G: 130, B: 100, A: 255})
	rl.EndDrawing()
}
func DebugText(value interface{}) string { return fmt.Sprint(value) }
