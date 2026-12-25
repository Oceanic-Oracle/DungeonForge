package render

import (
	"image/color"
	"math"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A run owns exactly one key. No presentation cache may retain a dropped
// instance after the authoritative snapshot reports it collected.
type cryptKeyArt struct{ mesh rl.Mesh }

func (a *cryptKeyArt) close() {
	if a.mesh.VertexCount != 0 {
		releaseSculpture(a.mesh)
		a.mesh = rl.Mesh{}
	}
}

// A recognizable, full 3D key, not a HUD icon floating in the room. The
// ring is hollow, the shaft is faceted and the bit has two separated teeth.
// Warm aged bronze, pale worn edges and a restrained amethyst collar match
// the crypt's dark metal without becoming another purple combat effect.
func makeCryptKey() rl.Mesh {
	var b sculpture
	const bronze, worn, dark, silver, amber, amethyst = uint32(0xc9a166), uint32(0xf1d49a), uint32(0x86603c), uint32(0xc7c8ce), uint32(0xeac88c), uint32(0xa486c2)
	const ringX, ringRadius = float32(-.52), float32(.295)
	ringPoint := func(i int, radius, height float32) point3 {
		q := radial(float64(i) * 2 * math.Pi / 16)
		return v3(ringX+q.X*radius, height, q.Z*radius)
	}
	for i := 0; i < 16; i++ {
		b.rod(bronze, ringPoint(i, ringRadius, 0), ringPoint(i+1, ringRadius, 0), .086, .086, 7)
		// Thin highlights trace the upward bevel, leaving an actual hole.
		b.rod(worn, ringPoint(i, ringRadius+.012, .059), ringPoint(i+1, ringRadius+.012, .059), .022, .022, 5)
	}
	// A subtle crown on the outer bow, with a solid attachment collar.
	b.rod(dark, v3(-.84, 0, -.10), v3(-.91, 0, 0), .062, .068, 5)
	b.rod(dark, v3(-.91, 0, 0), v3(-.84, 0, .10), .068, .062, 5)
	b.rod(bronze, v3(-.28, 0, 0), v3(.90, 0, 0), .080, .074, 8)
	b.rod(worn, v3(-.11, .069, 0), v3(.86, .062, 0), .025, .02, 5)
	b.box(dark, v3(-.19, 0, 0), .18, .19, .29)
	b.box(amethyst, v3(-.19, .096, 0), .075, .027, .25)
	for _, x := range []float32{-.27, -.10} {
		b.rod(silver, v3(x, -.1, 0), v3(x, .12, 0), .11, .11, 6)
	}
	// Two visibly separate teeth and the notched shoulder of the bit.
	b.box(dark, v3(.68, 0, .13), .38, .14, .26)
	b.box(bronze, v3(.68, .029, .13), .36, .12, .245)
	b.box(bronze, v3(.55, 0, .30), .13, .14, .22)
	b.box(amber, v3(.55, .077, .30), .105, .02, .22)
	b.box(bronze, v3(.81, 0, .27), .12, .14, .16)
	b.box(amber, v3(.81, .077, .27), .095, .02, .16)
	b.rod(silver, v3(.91, -.045, 0), v3(.91, .045, 0), .066, .066, 6)
	return b.upload()
}

func cryptKeyCollected(s p.Snapshot) bool {
	return s.Training.Epoch == 0 && s.CryptKey != nil && s.CryptKey.Collected
}

func droppedCryptKey(s p.Snapshot) (*p.CryptKeyState, bool) {
	if s.Training.Epoch != 0 || s.CryptKey == nil || s.CryptKey.Collected {
		return nil, false
	}
	for _, room := range s.Rooms {
		if room.ID == s.CryptKey.RoomID && room.Visited {
			return s.CryptKey, true
		}
	}
	return nil, false
}

// Only the actual dropped object uses the clock. It does not predict
// possession or invent a temporary copy for a pickup animation.
func cryptKeyPose(s p.Snapshot, key *p.CryptKeyState) (rl.Vector3, float32, float32) {
	age := max(0, float32(s.Tick-min(s.Tick, key.DropTick))/p.TickRate+s.FrameOffset)
	// Short fall, then a gentle suspended rest above the death location so
	// the ring remains visible above the fallen knight's geometry.
	height := .72 + .075*float32(math.Sin(float64(age)*2))
	if age < .42 {
		height += .58 * (1 - swingEase(age/.42))
	}
	yaw := -.55 + .35*age
	return worldPosition(key.Position, height), yaw, age
}

func (r *Renderer) drawCryptKey(s p.Snapshot, hero p.PlayerState) {
	key, ok := droppedCryptKey(s)
	if !ok || key.Position.Distance(hero.Position) > 24 {
		return
	}
	if room := r.dungeon.Room(key.RoomID); room == nil || !room.Bounds.Contains(key.Position) {
		return
	}
	if r.cryptKey.mesh.VertexCount == 0 {
		r.cryptKey.mesh = makeCryptKey()
	}
	pos, yaw, age := cryptKeyPose(s, key)
	transform := modelTransform(pos, v3(1, 1, 1), yaw)
	if r.stylized != nil {
		r.stylized.drawSculpture(r.cryptKey.mesh, transform, rl.White)
	} else {
		mat := r.geometry.material
		mat.GetMap(rl.MapDiffuse).Color = rl.White
		rl.DrawMesh(r.cryptKey.mesh, mat, transform)
	}
	// A small physical specular glint which follows the key, not a beam,
	// screen-wide shine, pickup radius, or ground marker. It disappears
	// immediately with the authoritative mesh.
	pulse := max(0, float32(math.Sin(float64(age)*2.8)))
	pulse *= pulse * pulse
	if pulse > .05 {
		glint := rl.Vector3Transform(v3(-.57, .14, .27), transform)
		radius := .025 + .07*pulse
		rl.DrawSphereEx(glint, radius, 6, 6, rl.Fade(rgb(0xffe6ad), .85*pulse))
	}
}

// A nearby locked gate may be relevant from the discovered corridor while
// the chamber behind it is still hidden. Inspect only actual gate state
// on explored segments, and require a clear approach on the hero's side.
func nearbyCryptGate(s p.Snapshot, hero p.PlayerState, layout *dungeon.Dungeon, explored *exploration) (p.DoorState, bool) {
	var nearest p.DoorState
	if layout == nil || explored == nil || hero.ID == 0 || hero.Dead || s.Training.Epoch != 0 || cryptKeyCollected(s) {
		return nearest, false
	}
	best := float32(4.3)
	for _, state := range s.Doors {
		door := layout.Doors[state.ID]
		if door == nil || !state.Closed || !state.KeyLocked || !explored.gates[state.ID] {
			continue
		}
		distance := state.Position.Distance(hero.Position)
		if distance > best {
			continue
		}
		side := float32(-1)
		if hero.Position.Sub(state.Position).Dot(door.Inward) > 0 {
			side = 1
		}
		approach := state.Position.Add(door.Inward.Mul(.48 * side))
		if !layout.LineClear(hero.Position, approach) {
			continue
		}
		nearest, best = state, distance
	}
	return nearest, nearest.ID != ""
}

func cryptKeyPickupNear(s p.Snapshot, hero p.PlayerState, layout *dungeon.Dungeon) bool {
	key, ok := droppedCryptKey(s)
	if !ok || hero.ID == 0 || hero.Dead || hero.RoomID != key.RoomID || layout == nil {
		return false
	}
	delta := key.Position.Sub(hero.Position)
	dist := delta.Length()
	return dist <= 5 && (dist <= .001 || layout.GroundReach(key.RoomID, hero.Position, delta, dist)+.015 >= dist)
}

func cryptKeyIcon(x, y int32, tint color.RGBA) {
	// Simple key silhouette consistent with the world model: hollow bow,
	// shaft and two teeth, not the archer net or cage status glyph.
	rl.DrawCircleLines(x-5, y, 6, tint)
	rl.DrawLineEx(rl.NewVector2(float32(x+1), float32(y)), rl.NewVector2(float32(x+11), float32(y)), 3, tint)
	rl.DrawLineEx(rl.NewVector2(float32(x+9), float32(y)), rl.NewVector2(float32(x+9), float32(y+5)), 3, tint)
	rl.DrawLineEx(rl.NewVector2(float32(x+4), float32(y)), rl.NewVector2(float32(x+4), float32(y+3)), 2, tint)
}

func (r *Renderer) drawCryptKeyHUD(s p.Snapshot, hero p.PlayerState) {
	if hero.ID == 0 || s.Victory || s.Defeat || s.WaitingHost != 0 || s.Training.Epoch != 0 {
		return
	}
	accent := rgb(0xdfb66f)
	if cryptKeyCollected(s) {
		// Fit below the existing party HUD rather than over boss casts,
		// conditions, map shortcut or combat notifications.
		y := int32(112)
		if runSeed(r.Run, s.WaitingHost != 0 && !r.WaitingWithoutCopy) != "" {
			y += 20
		}
		for _, member := range s.Players {
			if member.ID != hero.ID {
				y += 42
			}
		}
		const width = int32(292)
		panel(15, y, width, 31, uiBronze)
		cryptKeyIcon(35, y+15, accent)
		caption(altarText("Crypt key acquired", "Ключ от крипты получен"), 15+(width+39)/2, y+7, width-44, 17, accent)
		return
	}
	if hero.Dead || r.HideInteraction || r.chest.room != "" || UIBlocksAttack() {
		return
	}
	label, title, detail := "", "", ""
	if cryptKeyPickupNear(s, hero, r.dungeon) {
		title = altarText("Crypt key", "Ключ от крипты")
		detail = altarText("Walk up to collect", "Подойдите, чтобы подобрать")
		label = title + " · " + detail
	} else if gate, ok := nearbyCryptGate(s, hero, r.dungeon, r.exploration); ok {
		// Do not advertise a gate offscreen or behind the actual camera.
		world := worldPosition(gate.Position, 1.4)
		diff := rl.Vector3Subtract(world, r.camera.Position)
		dir := rl.Vector3Subtract(r.camera.Target, r.camera.Position)
		point := rl.GetWorldToScreen(world, r.camera)
		if rl.Vector3DotProduct(diff, dir) > 0 && point.X >= 8 && point.X < float32(rl.GetScreenWidth()-8) && point.Y >= 8 && point.Y < float32(rl.GetScreenHeight()-8) {
			title = altarText("Crypt key required", "Нужен ключ от крипты")
			detail = "(Morgrave)"
			if russian {
				detail = "(Моргрейв)"
			}
			label = title + " " + detail
		}
	}
	if label == "" {
		return
	}
	// A contextual read-only hint, no keybind. If an ordinary interaction
	// is available too (e.g. chest), reserve the separate row above it.
	// Leave room for three status badges on the right and the notice
	// column on the left at the 800px minimum, using two lines only when
	// the localized phrase needs them.
	w := int32(rl.GetScreenWidth())
	reserved := max(int32(260), min(int32(436), w/2-165)+18)
	width := min(int32(440), max(int32(250), w-2*reserved))
	content := width - 51
	twoLines := textWidth(label, 17) > content
	height := int32(36)
	if twoLines {
		height = 48
	}
	x, y := w/2, int32(abilityPanel().Y)-height-13
	if r.Interaction(s, hero) != "" {
		y -= 42
	}
	panel(x-width/2, y, width, height, accent)
	cryptKeyIcon(x-width/2+20, y+height/2, accent)
	if twoLines {
		caption(title, x+15, y+5, content, 17, bone)
		caption(detail, x+15, y+24, content, 15, mist)
	} else {
		caption(label, x+15, y+9, content, 17, bone)
	}
}
