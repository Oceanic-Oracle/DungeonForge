package render

import (
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
	"slices"
)

type chestArt struct {
	base, lid        rl.Mesh
	room             p.RoomID
	token            uint64
	revision         uint32
	slot             int
	opened           float64
	pending, refused bool
	salvaging        bool
	closing          p.RoomID
	closed           float64
	from             float32
	seen             map[p.RoomID]float64
	permanent        map[p.RoomID]chestLid
	clock            func() float64
	impact, click    float64
	struck, clicked  bool
}

// Shared lid opening is monotonically animated from the last preview pose.
// A reconnect/late discovery begins at from=1 instead of replaying the opening.
type chestLid struct {
	from float32
	at   float64
}

func makeChest() chestArt {
	var box, lid sculpture
	const iron = 0x47454a
	const brass = 0xd29947
	const oak = 0x84401e
	// Four actual side walls and a recessed floor instead of a solid block.
	// The unchanged exterior footprint fits all existing chest sites.
	box.box(0x331e18, v3(0, .085, 0), 1.52, .17, .89)
	for i := 0; i < 4; i++ {
		y := .12 + .162*float32(i)
		c := oak + uint32(i%3)*0x100b06
		for _, k := range []float32{-1, 1} {
			box.box(0x3e241a, v3(k*.715, y, 0), .13, .162, .93)
			box.box(c, v3(k*.777, y, 0), .033, .151, .93)
			box.box(0x3e241a, v3(0, y, k*.4), 1.31, .162, .13)
			box.box(c, v3(0, y, k*.462), 1.56, .151, .033)
		}
	}
	box.box(0x291913, v3(0, .18, 0), 1.26, .028, .65)
	for _, k := range []float32{-1, 1} {
		box.box(0x66412a, v3(k*.623, .195, 0), .036, .035, .66)
		box.box(0x66412a, v3(0, .195, k*.314), 1.25, .035, .036)
	}
	// Local origin is the rear hinge axis.
	for i := 0; i < 6; i++ {
		z := .08 + .16*float32(i)
		h := .28 - .8*(z-.48)*(z-.48)
		lid.box(oak+uint32(i%3)*0x100c06, v3(0, h/2, z), 1.58, h, .157)
		for _, x := range []float32{-.58, .58} {
			lid.box(iron, v3(x, h/2, z), .14, h+.04, .16)
			lid.box(brass, v3(x, h+.027, z), .05, .021, .05)
		}
	}
	for _, k := range []float32{-1, 1} {
		// Open rectangular iron rims, not horizontal plates over the cavity.
		for _, y := range []float32{.074, .646} {
			box.box(iron, v3(0, y, k*.443), 1.62, .105, .104)
			box.box(iron, v3(k*.757, y, 0), .104, .105, .79)
		}
		for _, j := range []float32{-1, 1} {
			box.box(iron, v3(k*.58, .35, j*.494), .14, .68, .046)
			box.box(iron, v3(j*.796, .35, k*.31), .044, .68, .10)
		}
		// Fixed pin and rotating hinge leaf share the exact lid axis.
		box.rod(brass, v3(k*.58-.13, .7, -.48), v3(k*.58+.13, .7, -.48), .066, .066, 10)
		lid.box(iron, v3(k*.58, .045, .113), .18, .065, .23)
		lid.box(0x4a2d20, v3(k*.58, -.014, .48), .11, .028, .83)
		for _, y := range []float32{.18, .53} {
			box.box(brass, v3(k*.58, y, .523), .052, .052, .028)
		}
	}
	// Keyhole plate is fixed to the front wall; keeper rotates with the lid.
	box.box(brass, v3(0, .56, .515), .275, .25, .068)
	box.box(0x241914, v3(0, .54, .556), .058, .103, .013)
	lid.box(brass, v3(0, .067, .961), .275, .125, .065)

	return chestArt{base: box.upload(), lid: lid.upload()}
}
func (c *chestArt) close() { releaseSculpture(c.base); releaseSculpture(c.lid) }
func (r *Renderer) drawChests(s p.Snapshot, hero p.PlayerState) {
	c := &r.chest
	c.observe(s, hero, &r.rats)
	for _, ch := range s.Chests {
		if ch.Position.Distance(hero.Position) > 23 {
			continue
		}
		pos := worldPosition(ch.Position, 0)
		now := c.time()
		age, appearing := c.age(ch.Room, now)
		lift := float32(0)
		if appearing {
			lift = .62*(1-swingEase(age/.18)) + .05*float32(math.Sin(math.Pi*float64(swingEase((age-.18)/.12))))
			u := swingEase((age - .17) / .32)
			if u > 0 && u < 1 {
				for i := 0; i < 14; i++ {
					d := radial(float64(i) * 2.4)
					q := rl.Vector3Add(pos, v3(d.X*(.78+u*.48), .06+.18*u, d.Z*(.46+u*.5)))
					rl.DrawSphereEx(q, .13*(1-u), 3, 5, rl.Fade(rgb(0xc6ab88), .65*(1-u)))
				}
			}
		}
		open := c.progress(ch.Room, now)
		_, sharedOpen := c.permanent[ch.Room]
		draw := func(mesh rl.Mesh, m rl.Matrix) {
			if r.stylized != nil {
				r.stylized.drawSculpture(mesh, m, rl.White)
			} else {
				mat := r.geometry.material
				mat.GetMap(rl.MapDiffuse).Color = rl.White
				rl.DrawMesh(mesh, mat, m)
			}
		}
		if r.stylized != nil {
			r.stylized.contact(pos, 1.35, .93, 0, 240)
		} else {
			r.geometry.Draw(ShapeCube, pos, v3(1.75, .012, 1.1), 0, rgb(0x181414))
		}
		// Grow the whole assembly about its foot during the short descent.
		scale := float32(1)
		if appearing {
			scale = .12 + .88*swingEase(age/.14)
		}
		body := rl.MatrixMultiply(rl.MatrixScale(scale, scale, scale), rl.MatrixTranslate(pos.X, lift, pos.Z))
		draw(c.base, body)
		bolt := rl.Vector3Transform(v3(0, .691-.122*swingEase(open/.16), .56), body)
		r.geometry.Draw(ShapeCube, bolt, rl.Vector3Scale(v3(.104, .17, .06), scale), 0, rgb(0xe4ac4f))
		// An empty shared chest stays open and unlit. Another player's personal
		// remaining reward can still glow while their own claim UI is open.
		if open > 0 && (!sharedOpen || ch.Room == c.room) && !c.pending {
			glow := rl.Vector3Transform(v3(0, .205, 0), body)
			r.geometry.Draw(ShapeCube, glow, rl.Vector3Scale(v3(1.12, .02, .53), scale), 0, rl.Fade(rgb(0xff982f), .48*swingEase(open/.35)))
			if ch.Room == c.room {
				u := swingEase((open - .49) / .5)
				glow.Y += (1.42 * u) * scale
				rl.DrawSphereEx(glow, .29*u*scale, 6, 9, rl.Fade(gold, .28))
				rl.DrawSphereEx(glow, .16*u*scale, 4, 5, rgb(0xffedac))
			}
		}
		draw(c.lid, chestLidMatrix(body, open))
	}
}

// The lid mesh starts at its rear hinge and extends towards positive Z.
// raylib-go's Go MatrixRotateX maps local +Z towards +Y for POSITIVE
// angles (M9=sin, M6=-sin). A negative angle folds the lid into the box.
// Keep the hinge at body(0,.7,-.48) throughout the rotation: release the
// front edge upwards and past vertical, to 103 degrees behind the hinge.
func chestLidMatrix(body rl.Matrix, open float32) rl.Matrix {
	angle := float32(1.80) * swingEase((open-.16)/.68)
	return rl.MatrixMultiply(rl.MatrixMultiply(rl.MatrixRotateX(angle), rl.MatrixTranslate(0, .7, -.48)), body)
}

func (r *Renderer) OpenChest(hero p.PlayerState) bool {
	v := hero.Relics
	if hero.Dead || v == nil || v.Locked || v.OfferToken == 0 || r.chest.pending {
		return false
	}
	c := &r.chest
	now := c.time()
	start := now - float64(c.progress(v.Nearby.Room, now))*.52
	if born, ok := c.seen[v.Nearby.Room]; ok && born >= 0 {
		start = max(start, born+.18)
	}
	c.room, c.token, c.revision, c.slot, c.opened = v.Nearby.Room, v.OfferToken, v.Revision, -1, start
	c.refused, c.salvaging = false, false
	c.clicked = false
	c.click = start + .055
	if _, shared := c.permanent[c.room]; shared {
		// Opening the personal offer doesn't move a shared, opened latch.
		c.clicked, c.click = true, 0
	}
	return true
}
func (r *Renderer) LidRaised() bool {
	return r.chest.room != "" && !r.chest.pending && r.chest.time()-r.chest.opened >= .52
}
func (r *Renderer) CloseChest() {
	c := &r.chest
	if c.room == "" {
		return
	}
	now := c.time()
	c.closing, c.closed, c.from = c.room, now, c.progress(c.room, now)
	c.room = ""
	c.pending = false
}
func (r *Renderer) AwaitingChest() bool { return r.chest.pending }
func (r *Renderer) RefreshChest() {
	if r.chest.pending {
		r.chest.pending, r.chest.salvaging = false, false
		r.chest.slot = -1
		r.chest.refused = true
	}
}
func (r *Renderer) RejectChest() {
	if r.chest.pending {
		r.CloseChest()
	}
}
func (r *Renderer) ChestOpen(s p.Snapshot, h p.PlayerState) bool {
	c, v := &r.chest, h.Relics
	if s.RunID == r.runID {
		// Process a receipt before clearing the local preview. The lid must
		// never dip into the cancel animation between the two operations.
		c.observeLids(s, h)
	}
	if c.room != "" && (c.refused || c.pending) && v != nil && c.token == v.OfferToken && c.revision != v.Revision {
		c.refused, c.salvaging = true, false
		c.slot = -1
		c.pending = false
		c.revision = v.Revision
	}
	if c.room == "" || s.RunID != r.runID || v == nil || v.Locked || h.Dead || h.StunnedUntil > frameTime(s) || h.Conditions.Until(p.Fear) > frameTime(s) || s.Defeat || s.Victory || s.RewardOpen(h) || v.Nearby.Room != c.room || v.Revision != c.revision || v.OfferToken != c.token {
		r.CloseChest()
		return false
	}
	return true
}

const (
	chainsIcon = p.RelicCount
	shardIcon  = p.RelicCount + 1
)

func relicIcon(k p.Relic, x, y int32, scale float32) {
	at := func(a, b float32) rl.Vector2 { return rl.Vector2{X: float32(x) + a*scale, Y: float32(y) + b*scale} }
	metal := rgb([...]uint32{0, 0xb4dcf0, 0xd36555, 0xf5c867, 0xffedc1, 0x98aaba, 0xed8731, 0x6dd9ce, 0x86b9ed, 0xcf99eb, 0x9fe5ff}[k])
	line := func(a, b, c, d, w float32) { rl.DrawLineEx(at(a, b), at(c, d), scale*w, metal) }
	rl.DrawCircle(x, y, 22*scale, rgb(0x302b2a))
	rl.DrawCircleLines(x, y, 22*scale, uiBronze)
	switch k {
	case p.Feather:
		for i := float32(-8); i <= 8; i += 4 {
			line(i, -i, i-9, -i-1, 3)
			line(i, -i, i+2, -i+9, 3)
		}
		metal = white
		line(-13, 15, 12, -13, 2)
	case p.Cloak:
		for i := float32(-12); i <= 12; i += 3 {
			line(i*.35, -9, i, 12, 3)
		}
		metal = rgb(0x87343b)
		line(-2, -6, -6, 12, 3)
		line(2, -6, 6, 12, 3)
		rl.DrawCircle(x, y-int32(9*scale), 6*scale, metal)
		rl.DrawCircle(x, y-int32(4*scale), 2.5*scale, gold)
	case p.Sundial:
		rl.DrawCircleLines(x, y, 15*scale, gold)
		for i := 0; i < 12; i++ {
			u := radial(float64(i) * math.Pi / 6)
			line(u.X*11, u.Z*11, u.X*14, u.Z*14, 2)
		}
		line(0, 0, 0, -10, 3)
		line(0, 0, 8, 3, 2)
	case p.StoneSeal:
		for _, s := range []float32{-1, 1} {
			line(0, -14, 12*s, -9, 3)
			line(12*s, -9, 9*s, 6, 3)
			line(9*s, 6, 0, 15, 3)
		}
		metal = gold
		line(0, -8, 0, 8, 3)
		line(-5, -3, 5, -3, 2)
	case p.AmberVessel:
		rl.DrawCircle(x, y+int32(4*scale), 10*scale, metal)
		line(-5, -12, 5, -12, 4)
		line(0, -11, 0, 0, 6)
		metal = gold
		line(-5, -12, 5, -12, 3)
		rl.DrawCircle(x-int32(3*scale), y+int32(2*scale), 3*scale, rgb(0xffde87))
	case chainsIcon:
		for i := -1; i <= 1; i++ {
			u := float32(i) * 9
			line(u-6, u-2, u+2, u+6, 3)
			line(u-2, u-6, u+6, u+2, 3)
			line(u-6, u-2, u-2, u-6, 3)
			line(u+6, u+2, u+2, u+6, 3)
		}
	case shardIcon:
		rl.DrawTriangle(at(4, -17), at(-10, -3), at(-3, 16), metal)
		rl.DrawTriangle(at(4, -17), at(-3, 16), at(10, 1), rgb(0x488dc9))
		line(4, -15, -3, 14, 1.5)
	case p.WindSpurs:
		for i := float32(0); i < 3; i++ {
			line(-15+i*3, -7+i*6, 5, -12+i*7, 3)
		}
		line(1, -9, 7, 5, 4)
		for i := 0; i < 8; i++ {
			u := radial(float64(i) * math.Pi / 4)
			line(7, 6, 7+u.X*9, 6+u.Z*9, 2.5)
		}
		rl.DrawCircle(x+int32(7*scale), y+int32(6*scale), 4*scale, gold)
	case p.HunterTip:
		rl.DrawTriangle(at(11, -11), at(-5, -9), at(9, 5), rgb(0x4d83bb))
		line(-11, 11, 11, -11, 3)
		line(11, -11, -5, -9, 4)
		line(11, -11, 9, 5, 4)
	case p.Fang:

		for i := float32(-8); i <= 8; i += 2 {
			line(i, -11, i*.5, 4, 2)
			line(i*.5, 4, -9, 15, 2)
		}
		rl.DrawTriangle(at(1, -10), at(-9, 15), at(9, -10), rgb(0xd4ae78))
		metal = gold
		line(-9, -12, 9, -12, 4)
		metal = rgb(0x96462d)
		line(-9, -9, 9, -9, 2)
	}
}

func chestSlotAt(cx, y int32, mouse rl.Vector2) int {
	for i := 0; i < 3; i++ {
		x := float32(cx - 321 + int32(i)*216)
		dx, dy := mouse.X-x, mouse.Y-float32(y)
		if dx >= 0 && dx < 210 && dy >= 128 && dy < 277 || dx >= 86 && dx < 124 && dy >= 122 && dy < 128 {
			return i
		}
	}
	return -1
}

func (r *Renderer) DrawChest(h p.PlayerState, send func(p.Action)) {
	uiWindow("chest", func() { r.dimWorld(); r.chestContents(h, send) })
}
func (r *Renderer) chestContents(h p.PlayerState, send func(p.Action)) {
	c, v := &r.chest, h.Relics
	if v == nil || c.room == "" {
		return
	}
	drop := v.Nearby
	k := drop.Kind
	old := v.Best[k]
	w, height := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	boxH := int32(458)
	empty := v.Slots == [3]p.Relic{}
	if empty {
		boxH = 358
	}
	if old >= drop.Rank {
		boxH = 390
	} else if old > 0 {
		boxH = 424
	}
	cx, y := w/2, (height-boxH)/2
	choicePanel(cx-337, y, 674, boxH, uiBronze)
	relicIcon(k, cx-258, y+49, 1.4)
	rewardLine(relicName(k, drop.Rank), cx, y+21, 440, 24, gold)
	rewardLine(relicEffect(k, drop.Rank), cx, y+57, 455, 18, white)
	if c.salvaging {
		rewardLine(altarText("Dismantle this find?", "Разобрать находку?"), cx, y+122, 590, 25, gold)
		rewardLine(fmt.Sprintf(altarText("Shards   %d → %d", "Осколки   %d → %d"), v.Shards, v.Shards+1), cx, y+177, 550, 22, white)
		rewardLine(altarText("The find is lost. Your equipped and reserve items stay.", "Находка исчезнет. Надетые вещи и запас сохранятся."), cx, y+225, 610, 18, mist)
		by := y + boxH - 66
		if c.pending {
			rewardLine(waitRelic(), cx, by+10, 600, 18, gold)
			return
		}
		// Neither confirmation button overlaps the original middle action. A
		// double-click on Dismantle can never commit the trade by accident.
		if choiceButton("chest.cancelShard", cx+112, by, 200, 44, Text("Cancel"), false, true) {
			c.salvaging = false
		} else if choiceButton("chest.confirmShard", cx-312, by, 200, 44, altarText("Dismantle for 1 shard", "Разобрать за 1 осколок"), false, true) {
			c.pending = true
			send(p.Action{Kind: p.ActionClaim, Chest: c.room, OfferToken: c.token, RelicRevision: c.revision, Choice: p.DismantleChestChoice})
		}
		return
	}
	hasFree := slices.Contains(v.Slots[:], 0)
	hint := Text("Select slot 1, 2 or 3")
	if hasFree {
		hint = altarText("Choose an empty slot · 1–3", "Выберите свободное место · 1–3")
	}
	confirm := Text("Equip")
	if old == 0 && c.slot >= 0 {
		previous := Text("Empty")
		if item := v.Slots[c.slot]; item != 0 {
			previous = relicName(item, v.Best[item])
		}
		hint = fmt.Sprintf("%d   ·   %s  →  %s", c.slot+1, previous, relicName(k, drop.Rank))
	}
	if old > 0 {
		location := Text("In reserve")
		if slices.Contains(v.Slots[:], k) {
			location = Text("Equipped")
		}
		hint = fmt.Sprintf(altarText("Duplicate. You own %s · %s", "Повтор. У тебя уже есть %s · %s"), relicName(k, old), location)
		confirm = Text("Confirm")
		if old < drop.Rank {
			hint = location + " · " + relicName(k, old) + " → " + relicName(k, drop.Rank)
			confirm = Text("Improve")
		} else {
			msg := altarText("No more upgrades. No shard awarded.", "Все улучшения куплены. Осколок не начисляется.")
			if !v.Complete() {
				msg = fmt.Sprintf(altarText("You get 1 shard   ·   %d → %d", "Получишь 1 осколок   ·   %d → %d"), v.Shards, v.Shards+1)
				confirm = Text("Take +1 shard")
			}
			relicIcon(shardIcon, cx-245, y+301, .7)
			rewardLine(msg, cx, y+292, 450, 17, gold)
		}
	}
	if c.refused {
		rewardLine(altarText("Offer changed. Check your selection.", "Предложение изменилось. Проверьте выбор."), cx, y+77, 560, 15, mist)
	}
	rewardLine(hint, cx, y+96, 620, 18, gold)
	hovered := chestSlotAt(cx, y, rl.GetMousePosition())
	for i, item := range v.Slots {
		x := cx - 321 + int32(i)*216
		eligible := old == 0 && !c.pending && (item == 0 || !hasFree)
		hot := !motion.unfocused && eligible && hovered == i
		style := buttonStyle(fmt.Sprint("chest.", c.token, ".", i), hot, false)
		if eligible && (uiKeyPressed(rl.KeyOne+int32(i)) || hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)) {
			c.slot = i
			c.refused = false
		}
		edge := uiBronze
		if eligible && hasFree {
			edge = rgb(0x82c9bf)
		}
		edge = uiMix(edge, gold, style.hover)
		if c.slot == i || item == k {
			edge = gold
		}
		panel(x, y+128, 210, 149, edge)
		style.gleam(x, y+128, 210, 149)
		choiceKey(x+105, y+136, fmt.Sprint(i+1), edge)
		relicIcon(item, x+105, y+176, .84)
		name := Text("Empty")
		if item != 0 {
			name = relicName(item, v.Best[item])
		}
		rewardLine(name, x+105, y+200, 202, 17, white)
		rewardLine(relicEffect(item, v.Best[item]), x+105, y+227, 204, 15, mist)
	}
	ready := old > 0 || c.slot >= 0
	current := k
	if old == 0 && ready {
		current = v.Slots[c.slot]
		if current != 0 {
			confirm = Text("Replace")
		}
	}
	if ready && current != 0 && old < drop.Rank {
		for i, item := range []p.Relic{current, k} {
			x := cx - 160 + int32(i)*320
			rank := v.Best[item]
			label := Text("Now")
			if i == 1 {
				rank = drop.Rank
				label = Text("After replacement")
			}
			rewardLine(label, x, y+290, 300, 17, gold)
			rewardLine(relicEffect(item, rank), x, y+317, 303, 16, white)
		}
		if old == 0 {
			rewardLine(Text("Removed item goes to reserve"), cx, y+350, 600, 16, mist)
		}
	}
	if old == 0 && ready && current == 0 && !empty {
		rewardLine(Text("Empty")+"  →  "+relicName(k, drop.Rank), cx, y+320, 600, 18, gold)
	} else if old == 0 && !ready && !empty && !hasFree {
		rewardLine(Text("Select a slot to compare"), cx, y+307, 600, 18, mist)
		rewardLine(Text("Removed item goes to reserve"), cx, y+345, 600, 16, mist)
	}
	by := y + boxH - 66
	if c.pending {
		rewardLine(waitRelic(), cx, by+10, 600, 18, gold)
		return
	}
	bw := int32(307)
	if old < drop.Rank {
		bw = 200
		if choiceButton("chest.shard", cx-bw/2, by, bw, 44, altarText("Dismantle +1", "Разобрать +1"), false, true) {
			c.salvaging, c.refused = true, false
			return
		}
	}
	leave := choiceButton("chest.leave", cx+312-bw, by, bw, 44, "[Esc] "+Text("Leave in chest"), false, true)
	take := choiceButton("chest.take", cx-312, by, bw, 44, "[Enter] "+confirm, true, ready)
	if leave {
		r.CloseChest()
	} else if take || ready && uiKeyPressed(rl.KeyEnter) {
		c.refused = false
		c.pending = true
		send(p.Action{Kind: p.ActionClaim, Chest: c.room, OfferToken: c.token, RelicRevision: c.revision, Choice: c.slot})
	}
}

func (c *chestArt) time() float64 {
	if c.clock != nil {
		return c.clock()
	}
	return rl.GetTime()
}
func (c *chestArt) progress(room p.RoomID, now float64) float32 {
	if lid, ok := c.permanent[room]; ok {
		return min(1, lid.from+max(0, float32((now-lid.at)/.52)))
	}
	if room == c.room {
		return min(1, max(0, float32((now-c.opened)/.52)))
	}
	if room == c.closing {
		return max(0, c.from-float32((now-c.closed)/.32))
	}
	return 0
}
func (c *chestArt) age(room p.RoomID, now float64) (float32, bool) {
	born, ok := c.seen[room]
	return float32(now - born), ok && born >= 0 && now-born < .5
}

// The authoritative Opened flag is monotonic for this run/training epoch.
// Old normal-maze servers omit it; their original local history fallback
// remains useful because a room has only one chest per run. Training can
// reuse room IDs while keeping inventory history, so never use that fallback
// there (the normal ResetRunWindows already clears the rig on epoch change).
func (c *chestArt) observeLids(s p.Snapshot, h p.PlayerState) {
	now := c.time()
	for _, ch := range s.Chests {
		if _, ok := c.permanent[ch.Room]; ok {
			continue
		}
		confirmed := ch.Opened
		if !confirmed && s.Training.Epoch == 0 && h.Relics != nil {
			confirmed = slices.ContainsFunc(h.Relics.History, func(item p.RelicDrop) bool { return item.Room == ch.Room })
		}
		if !confirmed {
			continue
		}
		from := c.progress(ch.Room, now)
		if _, seen := c.seen[ch.Room]; !seen || h.Position.Distance(ch.Position) > 23 {
			from = 1 // Reconnect/first discovery of an opened chest, no replay.
		}
		if c.permanent == nil {
			c.permanent = make(map[p.RoomID]chestLid)
		}
		c.permanent[ch.Room] = chestLid{from: from, at: now}
	}
}

// Seed the first snapshot silently, including on reconnect. Observe even
// distant rooms so a camera move cannot replay the landing.
func (c *chestArt) observe(s p.Snapshot, h p.PlayerState, voices *ratChorus) {
	c.observeLids(s, h)
	now := c.time()
	first := c.seen == nil
	if first {
		c.seen = make(map[p.RoomID]float64)
		c.struck = true
	}
	// The lure and the real reward share a room ID.
	for _, e := range s.Enemies {
		if e.Kind == p.Mimic && !e.Dead {
			delete(c.seen, e.RoomID)
		}
	}
	for _, ch := range s.Chests {
		if _, ok := c.seen[ch.Room]; ok {
			continue
		}
		c.seen[ch.Room] = -1
		if first || ch.Opened || ch.Position.Distance(h.Position) > 23 {
			continue
		}
		c.seen[ch.Room] = now
		c.impact = now + .18
		c.struck = false
		if c.room == ch.Room && c.opened < c.impact {
			c.opened = c.impact
			c.click = c.opened + .055
		}
	}
	play := func(v *ratVoice, at float64, played *bool, enabled bool) {
		if !enabled || now-at > .32 {
			v.stop()
			return
		}
		if now >= at {
			if !*played {
				v.stop()
				v.cursor = 0
				*played = true
			}
			v.update(1, .5)
		}
	}
	play(&voices[6], c.impact, &c.struck, c.impact > 0)
	play(&voices[4], c.click, &c.clicked, c.room != "" && c.click > 0)
}
