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
	camera              rl.Camera3D
	dungeon             *dungeon.Dungeon
	interpolation       *view.Interpolator
	cameraTarget        rl.Vector3
	distance            float32
	attackStarted       map[protocol.EntityID]time.Time
	playerAttackStarted map[protocol.EntityID]time.Time
}

func New() *Renderer {
	r := &Renderer{geometry: NewPrimitiveGeometry(), dungeon: dungeon.Standard(), interpolation: view.NewInterpolator(), distance: 21, attackStarted: make(map[protocol.EntityID]time.Time), playerAttackStarted: make(map[protocol.EntityID]time.Time)}
	r.camera = rl.NewCamera3D(rl.Vector3{X: 10, Y: 17, Z: 14}, rl.Vector3{}, rl.Vector3{Y: 1}, 48, rl.CameraPerspective)
	return r
}
func (r *Renderer) Close()                                 { r.geometry.Close() }
func (r *Renderer) AddSnapshot(snapshot protocol.Snapshot) { r.interpolation.Add(snapshot, time.Now()) }
func (r *Renderer) Ready() bool                            { return r.interpolation.Ready() }
func (r *Renderer) Current(localID protocol.EntityID) protocol.Snapshot {
	return r.interpolation.Sample(localID, time.Now())
}
func (r *Renderer) Latest() protocol.Snapshot { return r.interpolation.Latest() }
func (r *Renderer) Camera() rl.Camera3D       { return r.camera }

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
	amount := dt * 6
	if amount > 1 {
		amount = 1
	}
	r.cameraTarget = rl.Vector3Lerp(r.cameraTarget, target, amount)
	r.distance -= rl.GetMouseWheelMove() * 1.4
	if r.distance < 13 {
		r.distance = 13
	}
	if r.distance > 30 {
		r.distance = 30
	}
	offset := rl.Vector3{X: r.distance * .48, Y: r.distance * .82, Z: r.distance * .67}
	r.camera.Target = r.cameraTarget
	r.camera.Position = rl.Vector3Add(r.cameraTarget, offset)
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
	rl.BeginDrawing()
	rl.ClearBackground(color.RGBA{R: 12, G: 15, B: 22, A: 255})
	rl.BeginMode3D(r.camera)
	r.drawDungeon(snapshot)
	r.drawTelegraphs(snapshot)
	r.drawDashEffects(snapshot)
	r.drawFountains(snapshot)
	r.drawTraps(snapshot, localID)
	r.drawEntities(snapshot)
	r.drawAim(aim)
	rl.EndMode3D()
	r.drawHealthBars(snapshot)
	r.drawHUD(snapshot, localID, messages, status)
	if menu {
		r.drawMenu()
	}
	rl.EndDrawing()
}
func (r *Renderer) drawDungeon(snapshot protocol.Snapshot) {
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
		r.drawEnemy(enemy)
	}
	for _, player := range snapshot.Players {
		r.drawPlayer(player, snapshot.Tick)
	}
}
func (r *Renderer) drawPlayer(player protocol.PlayerState, tick uint64) {
	position := worldPosition(player.Position, 0)
	tint := classColor(player.Class)
	if player.Dead {
		tint = color.RGBA{R: 85, G: 85, B: 90, A: 255}
	}
	rl.DrawCircle3D(rl.Vector3Add(position, rl.Vector3{Y: .02}), .65, rl.Vector3{X: 1}, 90, color.RGBA{R: 15, G: 15, B: 18, A: 180})
	yaw := float32(math.Atan2(float64(player.Aim.X), float64(player.Aim.Y)))
	if player.Class == protocol.Guardian {
		r.geometry.Draw(ShapeCube, rl.Vector3Add(position, rl.Vector3{Y: .75}), rl.Vector3{X: 1.05, Y: 1.35, Z: .8}, yaw, tint)
		shieldOffset := view.OrbitOffset(yaw, .65, .12)
		shieldPosition := rl.Vector3Add(position, rl.Vector3{X: shieldOffset.X, Y: .75, Z: shieldOffset.Y})
		r.geometry.Draw(ShapeCube, shieldPosition, rl.Vector3{X: .18, Y: 1.1, Z: .85}, yaw, color.RGBA{R: 130, G: 175, B: 220, A: 255})
		progress, attacking := r.guardianAttackProgress(player)
		r.drawMeleeWeapon(position, yaw, -.55, progress, attacking, color.RGBA{R: 220, G: 220, B: 225, A: 255})
	} else {
		r.geometry.Draw(ShapeCylinder, rl.Vector3Add(position, rl.Vector3{Y: .7}), rl.Vector3{X: 1, Y: 1.3, Z: 1}, yaw, tint)
		if player.Class == protocol.Ranger {
			r.drawArcherBow(position, yaw, "")
		} else {
			r.drawHealingStaff(position, yaw, player.DamageBuffUntil > float32(tick)/30)
		}
	}
	r.geometry.Draw(ShapeSphere, rl.Vector3Add(position, rl.Vector3{Y: 1.65}), rl.Vector3{X: .72, Y: .72, Z: .72}, 0, tint)
	if player.ShieldUntil > float32(tick)/30 {
		rl.DrawSphereWires(rl.Vector3Add(position, rl.Vector3{Y: .9}), 1.1, 8, 12, color.RGBA{R: 70, G: 190, B: 245, A: 170})
	}
	if player.RootedUntil > float32(tick)/30 {
		rl.DrawCircle3D(rl.Vector3Add(position, rl.Vector3{Y: .08}), .9, rl.Vector3{X: 1}, 90, color.RGBA{R: 150, G: 80, B: 200, A: 255})
	}
	if player.StunnedUntil > float32(tick)/30 {
		rl.DrawCircle3D(rl.Vector3Add(position, rl.Vector3{Y: 1.9}), .45, rl.Vector3{X: 1}, 90, color.RGBA{R: 250, G: 200, B: 65, A: 255})
	}
}
func (r *Renderer) drawEnemy(enemy protocol.EnemyState) {
	position := worldPosition(enemy.Position, 0)
	if enemy.Dead {
		delete(r.attackStarted, enemy.ID)
		r.geometry.Draw(ShapeCube, rl.Vector3Add(position, rl.Vector3{Y: .15}), rl.Vector3{X: 1.2, Y: .25, Z: .5}, 0, color.RGBA{R: 90, G: 85, B: 75, A: 255})
		return
	}
	yaw := float32(math.Atan2(float64(enemy.Aim.X-enemy.Position.X), float64(enemy.Aim.Y-enemy.Position.Y)))
	r.geometry.Draw(ShapeCylinder, rl.Vector3Add(position, rl.Vector3{Y: .7}), rl.Vector3{X: .75, Y: 1.25, Z: .75}, yaw, boneColor)
	r.geometry.Draw(ShapeSphere, rl.Vector3Add(position, rl.Vector3{Y: 1.55}), rl.Vector3{X: .65, Y: .65, Z: .65}, 0, boneColor)
	if enemy.Kind == protocol.SkeletonArcher {
		r.drawArcherBow(position, yaw, enemy.State)
		return
	}
	if enemy.Kind == protocol.SkeletonCleric {
		r.geometry.Draw(ShapeCylinder, rl.Vector3Add(position, rl.Vector3{Y: .55}), rl.Vector3{X: .95, Y: 1.0, Z: .95}, yaw, color.RGBA{R: 45, G: 120, B: 95, A: 255})
		r.drawHealingStaff(position, yaw, enemy.State == "heal")
		return
	}
	progress := float32(0)
	attacking := enemy.State == "attack" || enemy.State == "stun_attack"
	if attacking {
		start, ok := r.attackStarted[enemy.ID]
		if !ok {
			start = time.Now()
			r.attackStarted[enemy.ID] = start
		}
		progress = float32(time.Since(start).Seconds()) / .65
	} else {
		delete(r.attackStarted, enemy.ID)
	}
	r.drawMeleeWeapon(position, yaw, .55, progress, attacking, color.RGBA{R: 220, G: 220, B: 215, A: 255})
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
	height := projectile.Height
	if height <= 0 {
		height = .65
	}
	tail, head := view.ProjectileEndpoints(projectile.Position, projectile.Velocity, .4)
	tail3, head3 := worldPosition(tail, height), worldPosition(head, height)
	rl.DrawCylinderEx(tail3, head3, .055, .055, 6, tint)
	direction := rl.Vector3Normalize(rl.Vector3Subtract(head3, tail3))
	rl.DrawCylinderEx(head3, rl.Vector3Add(head3, rl.Vector3Scale(direction, .22)), .16, 0, 6, tint)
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
