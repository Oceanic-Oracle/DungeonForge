package render

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"time"

	"dungeonforge/internal/config"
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
	results            resultView
	disableShadows     bool
	fracture           kingFractureFX
	shoutGround        shoutRippleFX
	landing            kingLandingFX
	kingWake           kingWakeFX
	lichArrival        lichArrivalFX
	dashWake           kingWakeFX
	outline            wardOutline
	flames             flameBatch
	skillLight         skillLightBatch
	HideInteraction    bool
	HideRunDialogs     bool
	WaitingWithoutCopy bool
	dealVisible        bool
	deal               dealPresentation
	effects            skillFrame
	scenes             map[dungeon.Rect]battleScene
	remains            [2][3]rl.Mesh
	altar              altarWindow
	chest              chestArt
	cryptKey           cryptKeyArt
	awakening          awakeningArt
	rats               ratChorus
	hordeLastTick      uint64
	melee              meleeAudio
	sound              gameAudio
	ambience           roomAudio
	chart              chartCamera
	transit            portalTransit
	Run                protocol.Welcome
	runID              uint64
	exploration        *exploration
	ghost              bool
	reward             rewardSelection
	rewardFX           rewardEffects
	hud                hudMotion

	worldPlates, numberPlates plateLayout
	plateContext              combatPlateContext

	// DialogDim is the world opacity reduction behind a choice, in [0,1].
	DialogDim float32
	gates     gateSet
	traps     [2]rl.Mesh
	geometry  *PrimitiveGeometry
	stylized  *StylizedScene
	// Retain the GPU resources across quality switches. Only the active
	// scene is exposed through stylized to the drawing code.
	parked3D            *StylizedScene
	zoom3D              float32
	mode                Mode
	debug               bool
	saturation          int
	camera              rl.Camera3D
	dungeon             *dungeon.Dungeon
	interpolation       *view.Interpolator
	altarShift          rl.Vector3
	cameraTarget        rl.Vector3
	passageTilt         float32
	cameraInitialized   bool
	distance            float32
	attackStarted       map[protocol.EntityID]time.Time
	playerAttackStarted map[protocol.EntityID]time.Time
	foreground          foregroundReveal
	departedPoses       []protocol.EntityID
}

func New(options ...Options) *Renderer {
	settings := Options{Renderer: string(ModeStylized), AssetRoot: "assets/stylized"}
	if len(options) > 0 {
		settings = options[0]
	}
	mode, err := ParseMode(settings.Renderer)
	if err != nil {
		mode = ModeStylized
	}
	if settings.AssetRoot == "" {
		settings.AssetRoot = "assets/stylized"
	}
	r := &Renderer{disableShadows: settings.DisableShadows, DialogDim: .38, traps: [2]rl.Mesh{runeTrap(false), runeTrap(true)}, geometry: NewPrimitiveGeometry(), mode: mode, debug: settings.Debug, dungeon: &dungeon.Dungeon{}, interpolation: view.NewInterpolator(), distance: 19, attackStarted: make(map[protocol.EntityID]time.Time), playerAttackStarted: make(map[protocol.EntityID]time.Time)}
	r.remains = [2][3]rl.Mesh{makeRemains(true), makeRemains(false)}
	r.flames.init()
	r.lichArrival.init()
	r.skillLight.init()
	r.chest = makeChest()
	r.awakening = makeAwakening()
	r.gates = gateSet{arch: gateArch(), leaf: gateLeaf(), motion: make(map[string]gateMotion)}
	r.camera = rl.NewCamera3D(rl.Vector3{X: 10, Y: 17, Z: 14}, rl.Vector3{}, rl.Vector3{Y: 1}, 48, rl.CameraPerspective)
	if mode == ModeStylized {
		r.distance = 15
		r.camera.Fovy = 43
		r.stylized = newStylizedScene(r.dungeon, settings.AssetRoot, &r.gates, r.disableShadows)
	}
	r.SetSaturation(config.DefaultSaturation)
	return r
}
func (r *Renderer) Close() {
	if r.lichArrival.shader.ID != 0 {
		rl.UnloadShader(r.lichArrival.shader)
	}
	r.kingWake.close()
	r.dashWake.close()
	r.fracture.close()
	r.deal.close()
	for _, kit := range r.remains {
		for _, m := range kit {
			releaseSculpture(m)
		}
	}
	r.outline.close()
	r.flames.close()
	r.skillLight.close()
	r.chest.close()
	r.cryptKey.close()
	r.awakening.close()
	r.melee.close()
	r.sound.close()
	r.ambience.close()
	r.rats.close()
	if r.parked3D != nil {
		r.parked3D.Close()
	}
	if r.stylized != nil {
		r.stylized.Close()
	}
	releaseSculpture(r.gates.arch)
	releaseSculpture(r.gates.leaf)
	r.gates.closeBossEnvironment()
	for _, m := range r.traps {
		releaseSculpture(m)
	}
	r.geometry.Close()
}
func (r *Renderer) AddSnapshot(snapshot protocol.Snapshot) {
	if snapshot.RunID == r.runID {
		previous := r.Latest()
		if prev := previous.Training.Epoch; prev != 0 && snapshot.Training.Epoch != prev {
			if snapshot.Training.Epoch < prev {
				return
			}
			r.ResetSession()
			clear(r.scenes)
			r.exploration = nil
		}
		if !r.interpolation.Ready() {
			r.sound.kingTick = snapshot.Tick
			r.melee.timeline.join(snapshot)
			r.sound.events.join(snapshot)
		} else if snapshot.Tick > previous.Tick {
			r.advancePoseLifetime(&previous, &snapshot)
		}
		r.interpolation.Add(snapshot, time.Now())
	}
}

// InstallMap runs between frames, including when the 3D backend is parked.
func (r *Renderer) InstallMap(run uint64, d *dungeon.Dungeon) {
	r.dungeon = d
	r.scenes = make(map[dungeon.Rect]battleScene)
	r.CloseAltar()
	r.runID = run
	r.exploration = nil
	for _, room := range d.Rooms {
		room.Visited = room.Role == dungeon.RoleStart
	}
	r.ResetSession()
	for _, s := range []*StylizedScene{r.stylized, r.parked3D} {
		if s != nil {
			s.bindMap(d)
			if s.world.floors != nil {
				s.world.replaceFloors(d)
			}
		}
	}
}
func (r *Renderer) OverHotbar() bool {
	return rl.CheckCollisionPointRec(rl.GetMousePosition(), abilityPanel())
}
func (r *Renderer) ResetRunWindows() {
	r.results = resultView{}
	motion.reset()
	r.deal.reset()
	r.CloseAltar()
	r.chest = chestArt{base: r.chest.base, lid: r.chest.lid}
	r.chart = chartCamera{}
	r.transit = portalTransit{}
	r.reward = rewardSelection{}
	// Reinstalling the same map on reconnect preserves the seen offers.
	r.rewardFX.resetWindow()
}
func (r *Renderer) ResetSession() {
	r.foreground = foregroundReveal{}
	r.departedPoses = nil
	r.shoutGround = shoutRippleFX{}
	r.hud = hudMotion{}
	r.worldPlates, r.numberPlates = plateLayout{}, plateLayout{}
	r.plateContext = combatPlateContext{}
	r.effects = skillFrame{}
	r.flames.items = r.flames.items[:0]
	r.flames.releaseTrails()
	r.ResetRunWindows()
	r.melee.stop()
	r.sound.stop()
	r.ambience.stop()
	r.rats.stop()
	if r.geometry != nil {
		r.geometry.walks = nil
		r.geometry.poses = nil
		r.geometry.dark = nil
		r.geometry.spearActions = nil
		r.geometry.spearGaits = nil
		r.geometry.spearStances = nil
	}
	r.interpolation = view.NewInterpolator()
	r.cameraInitialized = false
	r.altarShift = rl.Vector3{}
	r.cameraTarget = rl.Vector3{}
	r.passageTilt = 0
	clear(r.gates.motion)
	clear(r.attackStarted)
	clear(r.playerAttackStarted)
	for _, s := range []*StylizedScene{r.stylized, r.parked3D} {
		if s != nil {
			s.foreground = foregroundReveal{}
			clear(s.actorPoses)
			clear(s.particles[:])
			s.lastHitID = 0
			s.emissionAccumulator = 0
			s.particleCursor = 0
			s.time = 0
			s.litTorches = 0
		}
	}
}

// SetSaturation only touches world materials. UI, health bars and warning
// overlays keep their original colors. No extra full-screen pass is needed.
func (r *Renderer) SetSaturation(percent int) {
	percent = min(config.MaxSaturation, max(config.MinSaturation, percent))
	if percent == r.saturation {
		return
	}
	r.saturation = percent
	r.applySaturation(r.geometry.shader)
	if r.stylized != nil {
		r.applySaturation(r.stylized.shader)
	}
}

func (r *Renderer) applySaturation(shader rl.Shader) {
	loc := rl.GetShaderLocation(shader, "saturationOffset")
	if loc >= 0 {
		rl.SetShaderValue(shader, loc, []float32{float32(r.saturation-100) / 100}, rl.ShaderUniformFloat)
	}
}

// SetShadows3D only changes the directional depth pass. A parked scene does
// not allocate while voxel is active; it applies the choice on return.
func (r *Renderer) SetShadows3D(enabled bool) {
	if r == nil || r.disableShadows == !enabled {
		return
	}
	r.disableShadows = !enabled
	if r.stylized != nil {
		r.stylized.setShadowsEnabled(enabled)
	}
}

func (r *Renderer) SetDebug(enabled bool) { r.debug = enabled }
func (r *Renderer) Ready() bool           { return r.interpolation.Ready() }
func (r *Renderer) Current(localID protocol.EntityID) protocol.Snapshot {
	return r.interpolation.Sample(localID, time.Now())
}
func (r *Renderer) Latest() protocol.Snapshot { return r.interpolation.Latest() }
func (r *Renderer) Camera() rl.Camera3D       { return r.camera }
func (r *Renderer) Mode() Mode                { return r.mode }

func (r *Renderer) ToggleMode(assetRoot string) Mode {
	if r.mode == ModeStylized {
		r.zoom3D = r.distance
		r.parked3D, r.stylized = r.stylized, nil
		rl.ActiveTextureSlot(shadowTextureSlot)
		rl.DisableTexture()
		rl.ActiveTextureSlot(0)
		r.mode = ModeVoxel
		r.distance = 19
		r.camera.Fovy = 48
		return r.mode
	}
	r.mode = ModeStylized
	r.distance = r.zoom3D
	if r.distance == 0 {
		r.distance = 15
	}
	r.camera.Fovy = 43
	if r.parked3D != nil && r.parked3D.root != resolveAssetRoot(assetRoot) {
		r.parked3D.Close()
		r.parked3D = nil
	}
	if r.parked3D == nil {
		r.stylized = newStylizedScene(r.dungeon, assetRoot, &r.gates, r.disableShadows)
	} else {
		r.stylized, r.parked3D = r.parked3D, nil
		r.stylized.setShadowsEnabled(!r.disableShadows)
		clear(r.stylized.actorPoses)

		clear(r.stylized.particles[:])
	}
	r.applySaturation(r.stylized.shader)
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
	r.updateCamera(snapshot, localID, dt, true)
}

// A modal training catalog can scroll between pages while the camera keeps
// following the player. The same wheel gesture must not also zoom the world.
func (r *Renderer) UpdateTrainingCamera(snapshot protocol.Snapshot, localID protocol.EntityID, dt float32) {
	r.updateCamera(snapshot, localID, dt, false)
}

func (r *Renderer) updateCamera(snapshot protocol.Snapshot, localID protocol.EntityID, dt float32, zoom bool) {
	local, ok := LocalPlayer(snapshot, localID)
	if !ok {
		return
	}
	local = spectator(snapshot, local)
	target := worldPosition(local.Position, 0)
	// Frame the upright gate from the spring, easing back to the hero at
	// the doorway and at the gate itself. Leave the user's zoom alone.
	if r.dungeon != nil {
		if hall := r.dungeon.Room(local.RoomID); hall != nil && hall.Portal != 0 {
			toGate := r.dungeon.PortalWall(hall).Sub(local.Position)
			nearSpring := animStep((11 - local.Position.Distance(hall.Bounds.Center())) / 5)
			pull := min(float32(3), max(0, (toGate.Length()-3)*.51)) * nearSpring
			target = rl.Vector3Add(target, worldPosition(toGate.Normalize().Mul(pull), 0))
		}
	}
	if !r.cameraInitialized || rl.Vector3Distance(r.cameraTarget, target) > 18 {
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
	if zoom {
		r.distance -= rl.GetMouseWheelMove() * 1.4
	}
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
	offset := r.mode.cameraOffset(r.distance)
	// Look over the foreground arcade in oblique passages. Keep compass
	// heading and zoom unchanged, blending back on the way into the hall.
	tilt := float32(0)
	if r.dungeon != nil {
		for _, c := range r.dungeon.Corridors {
			if (c.ShiftX != 0 || c.ShiftY != 0) && c.Contains(local.Position) {
				tilt = min(1, c.Shear().Length()*2)
				break
			}
		}
	}
	r.passageTilt += (tilt - r.passageTilt) * amount
	if r.passageTilt > .001 {
		length := rl.Vector3Length(offset)
		offset.X *= 1 - .47*r.passageTilt
		offset.Z *= 1 - .47*r.passageTilt
		offset.Y = float32(math.Sqrt(float64(length*length - offset.X*offset.X - offset.Z*offset.Z)))
	}
	r.camera.Target = r.cameraTarget
	r.camera.Position = rl.Vector3Add(r.cameraTarget, offset)
	r.frameAltar(snapshot, local, amount)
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
func (mode Mode) cameraOffset(distance float32) rl.Vector3 {
	if mode == ModeStylized {
		return rl.Vector3{X: distance * .34, Y: distance * .94, Z: distance * .72}
	}
	return rl.Vector3{X: distance * .48, Y: distance * .82, Z: distance * .67}
}

type floorAxes struct{ forward, right protocol.Vec2 }

// Camera translations move target and eye together. The unit offset gives
// the same heading even before the first frame or immediately after a mode switch.
func (r *Renderer) floorAxes() floorAxes {
	offset := r.mode.cameraOffset(1)
	forward := protocol.Vec2{X: -offset.X, Y: -offset.Z}.Normalize()
	return floorAxes{forward, forward.Perp()}
}

func (r *Renderer) Movement(f GameplayFrame) protocol.Vec2 {
	return r.movementActions(func(a config.BindAction) bool { return f.down[a] })
}

// Keep the injectable keyboard path used by deterministic camera tests;
// it resolves exactly the same active mapping as live controls.
func (r *Renderer) movement(down func(int32) bool) protocol.Vec2 {
	return r.movementActions(func(a config.BindAction) bool { return bindingActive(activeBindings, a, false, down, nil) })
}
func (r *Renderer) movementActions(down func(config.BindAction) bool) protocol.Vec2 {
	axes := r.floorAxes()
	move := protocol.Vec2{}
	if down(config.BindForward) {
		move = move.Add(axes.forward)
	}
	if down(config.BindBackward) {
		move = move.Sub(axes.forward)
	}
	if down(config.BindRight) {
		move = move.Add(axes.right)
	}
	if down(config.BindLeft) {
		move = move.Sub(axes.right)
	}
	return move.Normalize()
}

func (r *Renderer) updateRoomLighting(snapshot protocol.Snapshot) {
	for _, state := range snapshot.Rooms {
		if room := r.dungeon.Room(state.ID); room != nil && room.Visited != state.Visited {
			r.exploration = nil
			room.Visited = state.Visited
		}
	}
	for _, state := range snapshot.Doors {
		if door := r.dungeon.Doors[state.ID]; door != nil {
			door.Closed = state.Closed
		}
	}
	if r.exploration == nil {
		r.exploration = explored(r.dungeon)
	}
	if r.stylized != nil {
		r.stylized.exploration = r.exploration
	}
}
func rewardScene(snapshot protocol.Snapshot, localID protocol.EntityID) (protocol.Snapshot, protocol.PlayerState, bool) {
	local, ok := LocalPlayer(snapshot, localID)
	choosing := ok && snapshot.RewardOpen(local)
	if choosing {
		// Hide the fountain in both the shadow pass and the reward scene.
		snapshot.Fountains = nil
	}
	return snapshot, local, choosing
}

func (r *Renderer) Draw(snapshot protocol.Snapshot, localID protocol.EntityID, aim protocol.Vec2, messages []string, overlay func(), status string) {
	r.DrawWithCompletion(snapshot, localID, aim, messages, overlay, status, "")
}

// Completion is an already-confirmed local profile write status for this
// frame's run. Do not retain it in the renderer or infer it from Victory.
func (r *Renderer) DrawWithCompletion(snapshot protocol.Snapshot, localID protocol.EntityID, aim protocol.Vec2, messages []string, overlay func(), status, completion string) {
	snapshot = r.interpolation.DashPresentation(snapshot)
	snapshot = r.interpolation.PlayerStunPresentation(snapshot)
	snapshot = r.interpolation.KingWeaponPresentation(snapshot)
	snapshot = r.interpolation.LichHitPresentation(snapshot)
	snapshot, local, choosing := rewardScene(snapshot, localID)
	r.deal.observe(snapshot, local)
	cards := choosing && !r.HideRunDialogs && (r.reward.token != local.Offer.Token || r.reward.choice == 0)
	r.rewardFX.observe(snapshot, local, cards, r.dealVisible, &motion)
	r.hud.observe(snapshot, local, &motion)
	r.ambience.update(snapshot)
	scrape := kingScrapeFrame(snapshot)
	if r.melee.loaded || r.sound.sounds != nil {
		offset := rl.Vector3Subtract(r.camera.Position, r.camera.Target)
		right := protocol.Vec2{X: offset.Z, Y: -offset.X}.Normalize()
		r.playActions(snapshot, local.Position, right)
		r.sound.updateScrape(scrape, local.Position, right)
		audioFrame := snapshot
		if _, room, ok := view.KingArena(snapshot); ok && room == local.RoomID && snapshot.SwarmTick > 0 {
			audioFrame = morgraveClock(snapshot)
		}
		r.sound.updateKing(audioFrame, local, right)
		r.sound.updateLichIntro(snapshot, local, right)
		r.melee.timeline.observe(audioFrame, local.Position, right, r.melee.play)
	} else {
		// Enabling sound mid-run must not replay old casts or the entry strike.
		r.sound.enter(snapshot)
		r.sound.kingTick = morgraveClock(snapshot).Tick
		r.sound.events.join(snapshot)
	}
	snapshot = r.effects.prepareSwords(snapshot)
	r.effects.update(snapshot)
	r.effects.fire = &r.flames
	if r.stylized != nil {
		r.stylized.effects = &r.effects
	}
	r.updateRoomLighting(snapshot)
	r.prepareScenes(snapshot)
	r.updateGates(snapshot.Doors, rl.GetFrameTime())
	if r.stylized != nil {
		r.stylized.Update(snapshot, r.camera, r.cameraTarget, rl.GetFrameTime())
		r.stylized.RenderShadows(snapshot, r.cameraTarget, r.geometry)
	}
	rl.BeginDrawing()
	modal := choosing || r.dealVisible || r.LidRaised() || r.AwaitingChest()
	rl.ClearBackground(color.RGBA{R: 12, G: 15, B: 22, A: 255})
	rl.BeginMode3D(r.camera)
	r.prepareForegroundReveal(snapshot, local, modal, rl.GetFrameTime())
	if r.stylized == nil {
		var light [9]float32
		n := 0
		stormFlashes(snapshot, func(p protocol.Vec2, f, size float32, _ uint64) {
			if n < len(light) {
				light[n], light[n+1], light[n+2] = p.X, p.Y, 1.8*f*size
				n += 3
			}
		})
		shader := r.geometry.shader
		rl.SetShaderValueV(shader, rl.GetShaderLocation(shader, "thunderLight[0]"), light[:], rl.ShaderUniformVec3, 3)
	}
	r.lightScene(snapshot)
	r.drawDungeon(snapshot)
	r.drawAwakening(local.Position)
	r.drawRemains(snapshot, local.Position)
	r.drawRegions(snapshot, local)
	r.drawChests(snapshot, local)
	if l := snapshot.Lure; l != nil && l.Room == spectator(snapshot, local).RoomID && local.Position.Distance(l.Position) < 32 {
		r.drawMimic(protocol.EnemyState{Position: l.Position, State: protocol.MimicSleeping}, swarmTime(snapshot))
	}
	r.drawCryptKey(snapshot, local)
	accent := float32(0)
	if snapshot.Victory {
		for _, e := range snapshot.Enemies {
			if e.Kind == protocol.Morgrave && snapshot.Tick >= e.PhaseTick+11 && snapshot.Tick < e.PhaseTick+29 {
				accent = 1
			}
		}
	}
	if accent == 0 {
		r.rats[5].cursor = 0
	}
	r.rats[5].update(accent, .5)
	r.thunderSound(snapshot, local.Position)
	r.drawThresholds(snapshot, local.Position)
	r.drawTelegraphs(snapshot)
	r.drawDashEffects(snapshot)
	r.drawFountains(snapshot, localID)
	r.drawCurse(snapshot, localID)
	r.drawTraps(snapshot, localID)
	r.outline.reset(local.Position)
	r.skillLight.begin(r.camera)
	r.skillLight.combatants(snapshot, r.dungeon)
	r.drawViewedEntities(snapshot, focusTarget(snapshot, local))
	r.drawDarkMagic(snapshot)
	r.drawCurseMist(snapshot, local)
	r.drawSkills(snapshot)
	r.skillLight.draw(&r.flames)
	r.drawWards(snapshot, local.Position)
	r.fires(snapshot)
	r.drawKingEffects(snapshot)
	r.kingWake.drawScrape(scrape, r.camera)
	r.drawLichEffects(snapshot)
	r.drawHitEffects3D(snapshot)
	if r.stylized != nil {
		r.stylized.DrawHitAccents(snapshot)
		r.stylized.DrawParticles()
	}
	if !modal && r.chest.room == "" && !local.Dead && !snapshot.Victory && !snapshot.Defeat {
		r.drawAim(aim)
	}
	rl.EndMode3D()
	if !modal {
		r.outline.draw(r.camera)
	}
	if modal {
		r.worldPlates.reset()
		r.numberPlates.reset()
	}
	if choosing && !r.HideRunDialogs {
		r.drawUpgrade(local)
	} else if !modal {
		r.drawLightning(snapshot)
		reserved := r.drawHealthBars(snapshot, localID)
		if v := local.Relics; r.chest.room != "" && !r.chest.pending && v != nil {
			u := swingEase((r.chest.progress(r.chest.room, r.chest.time()) - .56) / .36)
			if u > 0 {
				for _, ch := range snapshot.Chests {
					if ch.Room == r.chest.room {
						point := rl.GetWorldToScreen(worldPosition(ch.Position, 1.4+u*.85), r.camera)
						relicIcon(v.Nearby.Kind, int32(point.X), int32(point.Y), .72*u)
					}
				}
			}
		}
		r.drawDamageNumbers(snapshot, localID, reserved)
		r.drawHUDWithCompletion(snapshot, localID, messages, status, completion)
		r.drawCryptKeyHUD(snapshot, local)
		if !r.HideRunDialogs && !local.Dead && !snapshot.Victory && !snapshot.Defeat && snapshot.WaitingHost == 0 {
			r.rewardFX.flight.draw(motion.now)
		}
		r.curseHUD(snapshot, local)
		// The F prompt occupies the same row as the departing choice buttons.
		if !r.HideInteraction && r.chest.room == "" && !UIBlocksAttack() {
			r.interactionHint(snapshot, local)
		}
		r.drawHitOverlay(snapshot, local)
		if snapshot.Training.Epoch != 0 && snapshot.WaitingHost == 0 {
			r.trainingHints(snapshot, local)
		}
	}
	if r.debug {
		r.drawDebug(snapshot)
	}
	if overlay != nil {
		overlay()
	}
	r.drawTransit(snapshot, local)
	finishFrame()
}
func (r *Renderer) drawDungeon(snapshot protocol.Snapshot) {
	defer drawGargArchitecture(r.geometry, r.stylized, r.dungeon, r.cameraTarget)
	if r.stylized != nil {
		r.stylized.DrawDungeon(snapshot, r.cameraTarget)
		return
	}
	r.drawVoxelProps()
	states := make(map[protocol.RoomID]string)
	for _, room := range snapshot.Rooms {
		states[room.ID] = room.State
	}
	for _, room := range r.exploration.rooms(r.dungeon) {
		tint := color.RGBA{R: 55, G: 58, B: 67, A: 255}
		if states[room.ID] == dungeon.RoomActive {
			tint = color.RGBA{R: 70, G: 50, B: 52, A: 255}
		}
		if room.Visited && room.Role == dungeon.RoleRest {
			tint = color.RGBA{R: 45, G: 65, B: 70, A: 255}
		}
		if !room.Visited {
			segments := r.exploration.thresholds[room.ID]
			if len(segments) == 0 {
				continue
			}
			r.geometry.mask.set(segments)
		}
		center := room.Bounds.Center()
		size := room.Bounds.Max.Sub(room.Bounds.Min)
		r.geometry.mask.stone(roomStone(room.Region))
		stainedFloor(r.geometry.shader, r.scenes[room.Bounds].stains, func() {
			r.geometry.Draw(ShapeCube, worldPosition(center, -.2), rl.Vector3{X: size.X, Y: .35, Z: size.Y}, 0, tint)
		})
		r.roomWalls(room)
		r.geometry.mask.stone(masonry{})
		if room.Visited {
			r.drawRoomDecor(room)
		} else {
			r.geometry.mask.set(nil)
		}
	}
	for i, corridor := range r.dungeon.Corridors {
		if !r.exploration.passages[i] {
			continue
		}
		center := corridor.Center()
		size := corridor.Max.Sub(corridor.Min)
		r.geometry.mask.stone(passageStone(r.dungeon, i))
		r.geometry.drawTransformed(ShapeCube, hallTransform(corridor, worldPosition(center, -.18), v3(size.X, .3, size.Y), 0), rgb(0x373a43))
		side := func(at protocol.Vec2, width, length float32) {
			r.geometry.drawTransformed(ShapeCube, hallTransform(corridor, worldPosition(at, 1), v3(width, 2.2, length), 0), rgb(0x524f53))
		}
		if r.dungeon.Horizontal(corridor) {
			for _, y := range []float32{corridor.Min.Y, corridor.Max.Y} {
				side(protocol.Vec2{X: center.X, Y: y}, size.X, .25)
			}
			continue
		}
		side(protocol.Vec2{X: corridor.Min.X, Y: center.Y}, .25, size.Y)
		side(protocol.Vec2{X: corridor.Max.X, Y: center.Y}, .25, size.Y)
	}
	r.geometry.mask.stone(masonry{})
	for _, door := range snapshot.Doors {
		if r.exploration.gates[door.ID] {
			r.drawVoxelDoor(door)
		}
	}
}
func (r *Renderer) wall(center protocol.Vec2, width, length float32) {
	r.geometry.Draw(ShapeCube, worldPosition(center, 1), rl.Vector3{X: width, Y: 2.2, Z: length}, 0, color.RGBA{R: 82, G: 79, B: 83, A: 255})
}

// Cut down only a column between the camera and its subject. Its base
// remains visible and the authoritative collision circle stays unchanged.
func columnHeight(pos protocol.Vec2, target point3, mode Mode) float32 {
	delta := pos.Sub(protocol.Vec2{X: target.X, Y: target.Z})
	eye := mode.cameraOffset(1)
	dir := protocol.Vec2{X: eye.X, Y: eye.Z}.Normalize()
	depth := delta.Dot(dir)
	across := abs32(delta.Dot(dir.Perp()))
	amount := max(0, min(1, (1.45-across)*2, (3.65-depth)*1.5, depth*2))
	return 1 - .72*amount*amount*(3-2*amount)
}

// Both backends cut openings at the exact corridor edges.
func horizontalWalls(d *dungeon.Dungeon, b dungeon.Rect, draw func(x, y, width float32)) {
	wallSegments(d, b, false, draw)
}
func wallSegments(d *dungeon.Dungeon, b dungeon.Rect, vertical bool, draw func(x, y, width float32)) {
	axis := func(p protocol.Vec2) protocol.Vec2 {
		if vertical {
			return protocol.Vec2{X: p.Y, Y: p.X}
		}
		return p
	}
	lo, hi := axis(b.Min), axis(b.Max)
	for _, y := range []float32{lo.Y, hi.Y} {
		var cuts [][2]float32
		for _, c := range d.Corridors {
			a, z := axis(c.Min), axis(c.Max)
			if y == lo.Y && z.Y == y || y == hi.Y && a.Y == y {
				start := axis(c.Project(axis(protocol.Vec2{X: a.X, Y: y})))
				end := axis(c.Project(axis(protocol.Vec2{X: z.X, Y: y})))
				if start.Y == y && end.Y == y && start.X >= lo.X && end.X <= hi.X {
					cuts = append(cuts, [2]float32{start.X, end.X})
				}
			}
		}
		slices.SortFunc(cuts, func(a, b [2]float32) int {
			if a[0] < b[0] {
				return -1
			}
			if a[0] > b[0] {
				return 1
			}
			return 0
		})
		left := lo.X
		for _, gap := range append(cuts, [2]float32{hi.X, hi.X}) {
			if gap[0] > left {
				p := axis(protocol.Vec2{X: (left + gap[0]) / 2, Y: y})
				draw(p.X, p.Y, gap[0]-left)
			}
			left = gap[1]
		}
	}
}
func (r *Renderer) roomWalls(room *dungeon.Room) {
	bounds := room.Bounds
	if room.Visited && r.foreground.wall(bounds, false, false) {
		enabled := r.geometry.foregroundUniforms.begin(r.foreground, false)
		defer r.geometry.foregroundUniforms.end(enabled)
	}
	wallSegments(r.dungeon, bounds, true, func(x, y, w float32) { r.wall(protocol.Vec2{X: x, Y: y}, .25, w) })
	horizontalWalls(r.dungeon, bounds, func(x, y, w float32) { r.wall(protocol.Vec2{X: x, Y: y}, w, .25) })
}
func (r *Renderer) drawTelegraphs(snapshot protocol.Snapshot) {
	for _, enemy := range snapshot.Enemies {
		// His pounce shares a state name with other enemies, but has no floor arrow.
		if enemy.Kind == protocol.Morgrave || enemy.Kind == protocol.Lich || enemy.Kind == protocol.LichCrystal || enemy.Kind == protocol.LichPrison || enemy.Kind == protocol.LichAnchor {
			continue
		}
		if enemy.Kind == protocol.Spirit {
			drawSpiritArea(enemy, swarmTime(snapshot))
		}
		if enemy.Dead {
			continue
		}
		if enemy.Trait != "" {
			r.drawTrait(enemy, snapshot, r.stylized == nil)
		}
		switch enemy.State {
		case "bite_ready", "leap":
			drawGhoulWarning(enemy, swarmTime(snapshot))
		case "devour":
			groundWake(enemy.Aim, .48, .55, swarmTime(snapshot), enemy.ID, 0x9eca65)
		case "track", "fuse", "dive":
			drawSkullWarning(enemy, swarmTime(snapshot))
		case "bite", "spring", "pounce":
			groundWake(enemy.Position, .34, .35, swarmTime(snapshot), enemy.ID, 0xaf9676)
		case "place_trap":
			r.drawSnareToss(enemy, swarmTime(snapshot))
		case "retreat":
			groundWake(enemy.Position, .50, .45, swarmTime(snapshot), enemy.ID, 0xb39b7c)
		// Sword lunges and shield blows read from the locked body/weapon
		// pose and the actual forward step, never a painted floor lane.
		case "heal":
			if lichWardHeal(snapshot, enemy) {
				continue
			}
			drawPriestChannel(enemy, swarmTime(snapshot))
		}
	}
}
func (r *Renderer) drawFountains(snapshot protocol.Snapshot, localID protocol.EntityID) {
	local, ok := LocalPlayer(snapshot, localID)
	for _, fountain := range snapshot.Fountains {
		if !r.dungeon.Lit(fountain.Position) {
			continue
		}
		if r.stylized != nil {
			r.stylized.DrawFountain(fountain)
		} else {
			for _, band := range voxelBasinBands() {
				r.drawVoxelBand(fountain.Position, band)
			}
		}
		// Active is the party checkpoint. Each player drains their own bowl.
		if ok && !local.Used[fountain.ID] {
			r.geometry.drawWater(worldPosition(fountain.Position, .75))
		}
	}
}
func (r *Renderer) drawAim(aim protocol.Vec2) {
	rl.DrawCircle3D(worldPosition(aim, .05), .3, rl.Vector3{X: 1}, 90, color.RGBA{R: 220, G: 230, B: 220, A: 190})
}
func (r *Renderer) drawEntities(snapshot protocol.Snapshot) { r.drawViewedEntities(snapshot, 0) }

func (r *Renderer) drawViewedEntities(snapshot protocol.Snapshot, viewed protocol.EntityID) {
	for _, projectile := range snapshot.Projectiles {
		if projectile.Kind == protocol.SilkWad || projectile.Kind == protocol.FloorWeb {
			drawSilk(projectile, swarmTime(snapshot), r.dungeon)
			continue
		}
		if projectile.Kind == protocol.SoulSickle {
			r.drawSickle(projectile, swarmTime(snapshot))
			continue
		}
		if !projectile.Hostile {
			direction := projectile.Velocity.Normalize()
			for _, e := range snapshot.Enemies {
				if e.Kind == protocol.BoneRat && !e.Dead {
					offset := e.Position.Sub(projectile.Position)
					distance := offset.Dot(direction)
					if distance >= 0 && distance < 3 && math.Abs(float64(offset.Dot(direction.Perp()))) <= float64(config.Monsters[e.Kind].Radius+projectile.Radius) {
						projectile.Height = min(projectile.Height, .32+max(0, distance-.5)*.35)
					}
				}
			}
		}
		r.drawProjectile(projectile)
		r.drawHostileArrowWake(projectile)
	}
	for _, enemy := range snapshot.Enemies {
		if enemy.State == protocol.Emerging && enemy.Kind != protocol.Lich {
			drawHordeDebris(enemy, swarmTime(snapshot))
		}
		if enemy.Kind == protocol.Morgrave || enemy.Kind == protocol.SummonAltar {
			drawKing(r.geometry, enemy, snapshot, r.stylized)
		} else if enemy.Kind == protocol.Lich || enemy.Kind == protocol.LichCrystal || enemy.Kind == protocol.LichPrison {
			drawLich(r.geometry, enemy, snapshot, r.stylized)
		} else if enemy.Kind == protocol.LichAnchor {
			if !enemy.Dead {
				drawLichAnchor(r.geometry, enemy, snapshot, r.stylized)
			}
		} else if enemy.Kind == protocol.BoneRat || enemy.Kind == protocol.ExplodingSkull {
			drawSwarm(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if enemy.Kind == protocol.CaveSpider {
			drawCaveSpider(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if enemy.Kind == protocol.Gargoyle {
			drawGargoyleInRoom(r.geometry, r.stylized, r.dungeon, enemy, swarmTime(snapshot))
		} else if enemy.Kind == protocol.BoneGolem {
			drawBoneGolem(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if enemy.Kind == protocol.Necromancer {
			drawNecromancer(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if enemy.Kind == protocol.Mimic {
			r.drawMimic(enemy, swarmTime(snapshot))
		} else if enemy.Kind == protocol.Spirit {
			drawSpirit(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if enemy.Kind == protocol.Shieldbearer {
			drawShieldbearer(r.geometry, enemy, snapshot, r.stylized)
		} else if enemy.Kind == protocol.PossessedKnight {
			drawPossessedKnight(r.geometry, enemy, snapshot, r.stylized)
		} else if enemy.Kind == protocol.Spearman {
			drawSpearman(r.geometry, enemy, snapshot, r.stylized)
		} else if enemy.Kind == protocol.Ghoul || enemy.Kind == protocol.Zombie {
			drawUndead(r.geometry, enemy, swarmTime(snapshot), r.stylized)
		} else if r.stylized != nil {
			r.stylized.DrawEnemy(enemy, snapshot)
		} else {
			r.drawSkeletonModel(enemy, snapshot.Tick)
		}
		if !enemy.Dead && (enemy.Trait == protocol.BurningTrail || enemy.BurnUntil > frameTime(snapshot)) {
			var roots [3]point3
			switch enemy.Kind {
			case protocol.SkeletonArcher, protocol.SkeletonWarrior, protocol.SkeletonCleric:
				if r.stylized != nil {
					roots = r.stylized.fireRoots
				} else {
					base := worldPosition(enemy.Position, modelBob(enemy.Velocity, enemy.ID)+summonHeight(enemy, snapshot.Tick))
					roots = bodyFireRoots(base, float32(math.Atan2(float64(enemy.Aim.X-enemy.Position.X), float64(enemy.Aim.Y-enemy.Position.Y))))
				}
			default:
				height := float32(.86)
				if enemy.Kind == protocol.BoneRat || enemy.Kind == protocol.ExplodingSkull {
					height = .26
				}
				for j := range roots {
					roots[j] = worldPosition(enemy.Position, height)
					roots[j].X += float32(j-1) * height * .27
				}
			}
			r.flames.enemyFire(enemy, frameTime(snapshot), roots)
		}
	}
	for _, player := range snapshot.Players {
		if player.Dead && transformed(snapshot, player.ID) {
			continue
		}
		player = withoutPrisonNet(snapshot, player)
		focused := viewed != 0 && player.ID == viewed && !player.Dead && !player.Decoy && r.dungeon.Lit(player.Position)
		uniform := &r.geometry.focusUniform
		if r.stylized != nil {
			uniform = &r.stylized.focusUniform
		}
		if focused {
			drawHeroClasp(player.Position, r.floorAxes())
			uniform.set(r.camera.Position, true)
		}
		var outline *wardOutline
		if r.effects.shields[player.ID] != nil && r.dungeon.Lit(player.Position) && r.dungeon.LineClear(r.outline.viewer, player.Position) {
			outline = &r.outline
		}
		if r.stylized != nil {
			r.stylized.outline = outline
			r.stylized.DrawPlayer(player, snapshot.Tick)
			r.stylized.outline = nil
		} else {
			r.geometry.outline = outline
			r.drawPlayerModel(player, snapshot.Tick)
			r.geometry.outline = nil
		}
		if focused {
			uniform.set(r.camera.Position, false)
		}
	}
}
func (r *Renderer) drawProjectile(projectile protocol.ProjectileState) {
	if projectile.Kind == protocol.LichBolt {
		return // drawn in the shared Lich spell batch
	}
	tint := color.RGBA{R: 235, G: 195, B: 95, A: 255}
	if projectile.Hostile {
		tint = color.RGBA{R: 245, G: 85, B: 55, A: 255}
	}
	if projectile.Kind == protocol.Bolt {
		tint = color.RGBA{R: 100, G: 190, B: 245, A: 255}
	}
	if projectile.Kind == protocol.FireBolt {
		pos := worldPosition(projectile.Position, projectile.Height)
		tail := projectile.Velocity.Normalize().Mul(-min(1.35, projectile.Velocity.Length()*.085))
		r.flames.add(flame{pos, worldPosition(tail, 0), .32, 1, float32(projectile.ID % 503), 1, boltFire})
		return
	}
	if projectile.Kind == protocol.SpiritOrb {
		drawSpiritOrb(projectile)
		return
	}
	if projectile.Kind == protocol.Net {
		drawNet(projectile)
		return
	}
	if projectile.Kind == protocol.PowerArrow {
		r.drawPowerArrow(projectile)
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
	tail, head := view.ProjectileEndpoints(projectile.Position, projectile.Velocity, appearance.HalfLength)
	tail3, head3 := worldPosition(tail, height), worldPosition(head, height)
	direction := rl.Vector3Normalize(rl.Vector3Subtract(head3, tail3))
	rl.DrawCylinderEx(tail3, head3, appearance.ShaftRadius, appearance.ShaftRadius, 6, tint)
	headTint := tint
	if projectile.Hostile && projectile.Kind == protocol.Arrow {
		headTint = rgb(0xffc28e)
	}
	rl.DrawCylinderEx(head3, rl.Vector3Add(head3, rl.Vector3Scale(direction, appearance.HeadLength)), appearance.HeadRadius, 0, 6, headTint)
}
func DebugText(value interface{}) string { return fmt.Sprint(value) }
